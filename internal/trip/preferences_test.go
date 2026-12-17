package trip

import (
	"net/http/cookiejar"
	"strings"
	"testing"
)

func TestPreferenceTemplateIsolation(t *testing.T) {
	h := setup(t, DemoRunner{})
	const path = "/api/preferences"
	saved := preferenceTemplate{}
	h.request("PUT", path, map[string]string{"version": ""}, 400, nil)
	h.request("PUT", path, preferenceTemplate{Preferences: strings.Repeat("多", 1400)}, 400, nil)
	h.request("PUT", path, preferenceTemplate{Preferences: " 少走路 "}, 200, &saved)
	if saved.Version == "" || saved.Preferences != "少走路" {
		t.Fatal(saved)
	}
	h.request("PUT", path, preferenceTemplate{Preferences: "覆盖"}, 409, nil)
	first := h.client.Jar
	h.client.Jar, _ = cookiejar.New(nil)
	h.request("GET", path, nil, 401, nil)
	h.request("GET", "/api/bootstrap", nil, 200, nil)
	var other preferenceTemplate
	h.request("GET", path, nil, 200, &other)
	if other != (preferenceTemplate{}) {
		t.Fatal("preferences leaked")
	}
	h.request("PUT", path, preferenceTemplate{Version: saved.Version}, 409, nil)
	h.client.Jar = first
	h.request("GET", path, nil, 200, &other)
	if other != saved {
		t.Fatal(other)
	}
	if h.newSession().Constraints.Preferences != "" {
		t.Fatal("template applied without confirmation")
	}
	h.request("PUT", path, preferenceTemplate{Version: saved.Version, Preferences: "自然景观"}, 200, &other)
	h.request("PUT", path, preferenceTemplate{Version: saved.Version}, 409, nil)
	h.request("PUT", path, preferenceTemplate{Version: other.Version}, 200, nil)
	h.request("GET", path, nil, 200, &other)
	if other != (preferenceTemplate{}) {
		t.Fatal("clear failed")
	}
}
