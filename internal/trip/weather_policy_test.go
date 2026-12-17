package trip

import (
	"net/http/httptest"
	"strings"
	"testing"
)

func TestForecastBrowserOrigins(t *testing.T) {
	w := httptest.NewRecorder()
	(&HTTP{}).Handler().ServeHTTP(w, httptest.NewRequest("GET", "http://127.0.0.1/api/bootstrap", nil))
	policy := w.Header().Get("Content-Security-Policy")
	for _, directive := range []string{
		"script-src 'self';", "style-src 'self';", "frame-src 'none';",
		"img-src 'self' data: https://tile.openstreetmap.org;",
		"connect-src 'self' https://geocoding-api.open-meteo.com https://api.open-meteo.com;",
	} {
		if !strings.Contains(policy, directive) {
			t.Errorf("missing %q in %q", directive, policy)
		}
	}
}
