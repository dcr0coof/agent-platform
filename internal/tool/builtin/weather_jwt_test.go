package builtin

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/dcr0coof/agent-platform/internal/config"
)

type jwtTransport func(*http.Request) (*http.Response, error)

func (f jwtTransport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestWeatherJWT(t *testing.T) {
	public, key, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	der, err := x509.MarshalPKCS8PrivateKey(key)
	if err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(t.TempDir(), "private.pem")
	data := pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: der})
	if err = os.WriteFile(file, data, 0600); err != nil {
		t.Fatal(err)
	}
	cfg := config.WeatherConfig{DeveloperID: "Q12345ABCD", ProjectID: "project", KeyID: "credential", PrivateKeyFile: file, BaseURL: "https://example.qweatherapi.com"}
	weather, err := NewConfiguredWeather(cfg)
	if err != nil {
		t.Fatal(err)
	}
	verify := func(token string, earliest, latest int64) {
		t.Helper()
		parts := strings.Split(token, ".")
		if len(parts) != 3 {
			t.Fatal("expected a compact JWT")
		}
		decode := func(part string) []byte {
			b, err := base64.RawURLEncoding.DecodeString(part)
			if err != nil {
				t.Fatal("invalid base64url")
			}
			return b
		}
		if !ed25519.Verify(public, []byte(parts[0]+"."+parts[1]), decode(parts[2])) {
			t.Fatal("invalid signature")
		}
		var header map[string]string
		if json.Unmarshal(decode(parts[0]), &header) != nil || header["alg"] != "EdDSA" || header["kid"] != "credential" {
			t.Fatal("invalid header")
		}
		var claims struct {
			Iss, Sub string
			Iat, Exp int64
		}
		if json.Unmarshal(decode(parts[1]), &claims) != nil || claims.Iss != "Q12345ABCD" || claims.Sub != "project" || claims.Iat < earliest-30 || claims.Iat > latest-30 || claims.Exp-claims.Iat != 330 {
			t.Fatal("invalid subject or validity window")
		}
	}
	for _, now := range []int64{1700000000, 1700003600} {
		token, err := weather.jwt.sign(time.Unix(now, 0))
		if err != nil {
			t.Fatal(err)
		}
		verify(token, now, now)
	}
	start := time.Now().Unix()
	hits := map[string]int{}
	weather.client.Transport = jwtTransport(func(r *http.Request) (*http.Response, error) {
		bearer, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
		if !ok || r.Header.Get("X-QW-Api-Key") != "" || r.URL.Scheme != "https" || r.URL.Host != "example.qweatherapi.com" || len(r.URL.Query()) != 1 || r.URL.Query().Get("location") == "" {
			t.Fatal("wrong auth or request target")
		}
		verify(bearer, start, time.Now().Unix())
		hits[r.URL.Path]++
		var response string
		switch r.URL.Path {
		case "/geo/v2/city/lookup":
			response = `{"code":"200","location":[{"id":"101210101","name":"杭州","tz":"Asia/Shanghai"}]}`
		case "/v7/weather/now":
			response = `{"code":"200","now":{"temp":"26","text":"晴"}}`
		case "/v7/weather/3d":
			response = `{"code":"200","daily":[{"fxDate":"2027-03-05","tempMin":"20","tempMax":"26","textDay":"晴"}]}`
		default:
			t.Fatal("unexpected path")
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(response))}, nil
	})
	for _, kind := range []string{"now", "forecast"} {
		if _, err := weather.Execute(context.Background(), map[string]any{"city": "杭州", "type": kind}); err != nil {
			t.Fatal(err)
		}
	}
	if hits["/geo/v2/city/lookup"] != 2 || hits["/v7/weather/now"] != 1 || hits["/v7/weather/3d"] != 1 {
		t.Fatal("missing weather calls")
	}
	calls := 0
	weather.client.Transport = jwtTransport(func(r *http.Request) (*http.Response, error) {
		calls++
		if calls > 1 {
			t.Fatal("followed redirect with JWT")
		}
		return &http.Response{StatusCode: 302, Header: http.Header{"Location": {"https://other.example/"}}, Body: http.NoBody}, nil
	})
	if _, err := weather.Execute(context.Background(), map[string]any{"city": "杭州"}); err == nil || calls != 1 {
		t.Fatal("redirect not rejected")
	}
	if err := os.Remove(file); err != nil {
		t.Fatal(err)
	}
	if _, err := NewConfiguredWeather(cfg); err == nil {
		t.Fatal("missing key accepted")
	}
	for _, bad := range [][]byte{[]byte("do-not-log"), pem.EncodeToMemory(&pem.Block{Type: "PUBLIC KEY", Bytes: public}), append(data, data...), append(data, []byte("trailing")...)} {
		if err := os.WriteFile(file, bad, 0600); err != nil {
			t.Fatal(err)
		}
		if _, err := NewConfiguredWeather(cfg); err == nil || strings.Contains(err.Error(), "do-not-log") {
			t.Fatal("expected redacted key error")
		}
	}
}

func TestWeatherAuthModes(t *testing.T) {
	if w, err := NewConfiguredWeather(config.WeatherConfig{}); err != nil || w != nil {
		t.Fatal("weather should be disabled")
	}
	w, err := NewConfiguredWeather(config.WeatherConfig{APIKey: "legacy", BaseURL: "https://example.qweatherapi.com"})
	if err != nil || w == nil || w.jwt != nil || w.apiKey != "legacy" {
		t.Fatal("legacy configuration not preserved")
	}
}
