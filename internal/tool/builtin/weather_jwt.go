package builtin

import (
	"bytes"
	"crypto/ed25519"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"errors"
	"io"
	"os"
	"time"

	"github.com/dcr0coof/agent-platform/internal/config"
)

// NewConfiguredWeather returns nil when weather is disabled. Read the key once,
// at startup, and keep signing material out of model-visible tool arguments.
func NewConfiguredWeather(c config.WeatherConfig) (*Weather, error) {
	if err := c.Validate(); err != nil {
		return nil, err
	}
	if c.PrivateKeyFile == "" {
		if c.APIKey == "" {
			return nil, nil
		}
		return NewWeather(c.APIKey, c.BaseURL), nil
	}
	key, err := loadWeatherKey(c.PrivateKeyFile)
	if err != nil {
		return nil, err
	}
	header, err := json.Marshal(map[string]string{"alg": "EdDSA", "kid": c.KeyID})
	if err != nil {
		return nil, err
	}
	w := NewWeather("", c.BaseURL)
	w.jwt = &weatherSigner{
		header: base64.RawURLEncoding.EncodeToString(header),
		issuer: c.DeveloperID, project: c.ProjectID, key: key,
	}
	return w, nil
}

func loadWeatherKey(path string) (ed25519.PrivateKey, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, errors.New("无法打开和风天气 JWT 私钥文件，请检查路径和权限")
	}
	defer f.Close()
	const limit = 4096
	invalid := errors.New("和风天气 JWT 需要单个未加密的 PKCS#8 Ed25519 私钥 PEM 文件")
	info, err := f.Stat()
	if err != nil || !info.Mode().IsRegular() || info.Size() > limit {
		return nil, invalid
	}
	raw, err := io.ReadAll(io.LimitReader(f, limit+1))
	if err != nil || len(raw) > limit {
		return nil, invalid
	}
	text := bytes.TrimSpace(raw)
	if !bytes.HasPrefix(text, []byte("-----BEGIN PRIVATE KEY-----")) || bytes.Count(text, []byte("-----BEGIN ")) != 1 {
		return nil, invalid
	}
	block, rest := pem.Decode(text)
	if block == nil || block.Type != "PRIVATE KEY" || len(rest) != 0 || len(block.Headers) != 0 {
		return nil, invalid
	}
	parsed, err := x509.ParsePKCS8PrivateKey(block.Bytes)
	if err != nil {
		return nil, invalid
	}
	key, ok := parsed.(ed25519.PrivateKey)
	if !ok {
		return nil, invalid
	}
	return key, nil
}

// Immutable after startup. Sign just before each outbound request, including
// city lookup. No token cache or refresh goroutine is needed at this volume.
type weatherSigner struct {
	header, issuer, project string
	key                     ed25519.PrivateKey
}

func (s *weatherSigner) sign(now time.Time) (string, error) {
	claims, err := json.Marshal(map[string]any{
		"iss": s.issuer,
		"sub": s.project,
		"iat": now.Add(-30 * time.Second).Unix(),
		"exp": now.Add(5 * time.Minute).Unix(),
	})
	if err != nil {
		return "", err
	}
	encode := base64.RawURLEncoding.EncodeToString
	input := s.header + "." + encode(claims)
	return input + "." + encode(ed25519.Sign(s.key, []byte(input))), nil
}
