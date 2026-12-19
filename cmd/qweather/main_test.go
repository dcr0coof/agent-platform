package main

import (
	"bytes"
	"crypto/ed25519"
	"crypto/x509"
	"encoding/pem"
	"os"
	"path/filepath"
	"testing"

	"github.com/dcr0coof/agent-platform/internal/config"
	"github.com/dcr0coof/agent-platform/internal/tool/builtin"
)

func TestKeygen(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "和风")
	if err := run([]string{"keygen", dir}); err != nil {
		t.Fatal(err)
	}
	read := func(name string) []byte {
		t.Helper()
		data, err := os.ReadFile(filepath.Join(dir, "ed25519-"+name+".pem"))
		if err != nil {
			t.Fatal(err)
		}
		b, rest := pem.Decode(data)
		if b == nil || len(rest) != 0 {
			t.Fatal("expected one PEM block")
		}
		return b.Bytes
	}
	secret := read("private")
	public := read("public")
	key, err := x509.ParsePKCS8PrivateKey(secret)
	if err != nil {
		t.Fatal(err)
	}
	pub, err := x509.ParsePKIXPublicKey(public)
	if err != nil || !key.(ed25519.PrivateKey).Public().(ed25519.PublicKey).Equal(pub) {
		t.Fatal("key mismatch")
	}
	_, err = builtin.NewConfiguredWeather(config.WeatherConfig{
		DeveloperID: "Q12345ABCD", ProjectID: "project", KeyID: "credential", BaseURL: "https://example.qweatherapi.com",
		PrivateKeyFile: filepath.Join(dir, "ed25519-private.pem"),
	})
	if err != nil {
		t.Fatal(err)
	}
	if generate(dir) == nil || !bytes.Equal(secret, read("private")) || !bytes.Equal(public, read("public")) {
		t.Fatal("existing keypair was not protected")
	}
	if generate("relative") == nil {
		t.Fatal("relative path accepted")
	}
}
