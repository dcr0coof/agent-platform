package config

import "testing"

func TestWeatherJWTConfig(t *testing.T) {
	t.Setenv("AGENT_WEATHER_API_KEY", "")
	t.Setenv("AGENT_WEATHER_BASE_URL", "https://demo.xy.qweatherapi.com/")
	t.Setenv("AGENT_WEATHER_DEVELOPER_ID", "Q12345ABCD")
	t.Setenv("AGENT_WEATHER_PROJECT_ID", "project")
	t.Setenv("AGENT_WEATHER_KEY_ID", "credential")
	t.Setenv("AGENT_WEATHER_PRIVATE_KEY_FILE", "example.pem")
	cfg, err := Load("")
	if err != nil {
		t.Fatal(err)
	}
	w := cfg.Weather
	if w.DeveloperID != "Q12345ABCD" || w.ProjectID != "project" || w.KeyID != "credential" || w.PrivateKeyFile != "example.pem" || w.BaseURL != "https://demo.xy.qweatherapi.com" {
		t.Fatal("JWT environment not applied")
	}
	for _, raw := range []string{"", "http://demo.qweatherapi.com", "https://demo.qweatherapi.com/geo", "https://demo.qweatherapi.com?key=x", "https://x@demo.qweatherapi.com", "https://demo.qweatherapi.com.invalid", "https://demo.qweatherapi.com#part"} {
		bad := w
		bad.BaseURL = raw
		if bad.Validate() == nil {
			t.Error("unexpected JWT host accepted", raw)
		}
	}
	for _, field := range []string{"DEVELOPER_ID", "PROJECT_ID", "KEY_ID", "PRIVATE_KEY_FILE"} {
		t.Run(field, func(t *testing.T) {
			t.Setenv("AGENT_WEATHER_"+field, "")
			if _, err := Load(""); err == nil {
				t.Error("incomplete JWT configuration accepted")
			}
		})
	}
	t.Setenv("AGENT_WEATHER_API_KEY", "legacy")
	if _, err := Load(""); err == nil {
		t.Fatal("multiple authentication methods accepted")
	}
}
