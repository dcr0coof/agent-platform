package builtin

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestHangzhouEvidence(t *testing.T) {
	// Use the production freshness rule with a frozen clock, independent of CI date.
	at := time.Date(2027, 3, 5, 9, 0, 0, 0, time.FixedZone("CST", 8*3600))
	today := destinationDate("Asia/Shanghai", at)
	const day = "2027-03-07"
	const update = "2027-03-05T08:30:00+08:00"
	path := filepath.Join("..", "..", "..", "eval", "hangzhou", "guide.md")
	guide, err := NewTravelGuide(path)
	if err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	digest := fmt.Sprintf("%x", sha256.Sum256(data))

	// The planner's query and exclusion term are fixed inputs. Check actual passages,
	// including provenance, so a plausible recommendation cannot mask a wrong source.
	check := func(t *testing.T, exclude string, want ...int) {
		t.Helper()
		args := map[string]any{"query": "杭州 室内"}
		if exclude != "" {
			args["exclude"] = exclude
		}
		raw, err := guide.Execute(context.Background(), args)
		if err != nil {
			t.Fatal(err)
		}
		var result struct {
			Source, SHA256 string
			Matches        []guidePassage
			Excluded       int `json:"excluded_matches"`
		}
		if err := json.Unmarshal([]byte(raw), &result); err != nil {
			t.Fatal(err)
		}
		if result.Source != "guide.md" || result.SHA256 != digest || len(result.Matches) != len(want) || result.Excluded != 2-len(want) {
			t.Fatal(raw)
		}
		lines := strings.Split(string(data), "\n")
		for i, m := range result.Matches {
			line := want[i]
			if m.StartLine != line || m.EndLine != line || line > len(lines) || m.Text != strings.TrimSpace(lines[line-1]) {
				t.Fatal(raw)
			}
		}
	}
	t.Run("HZ03_rain_indoor_candidates", func(t *testing.T) {
		note := precipitationAlternative("8", update, at, day, today)
		if !strings.Contains(note, "室内") || !strings.Contains(note, "8 mm") {
			t.Fatal(note)
		}
		check(t, "", 1, 3)
		stale := precipitationAlternative("8", update, at.Add(7*time.Hour), day, today)
		if !strings.Contains(stale, "已超过") || strings.Contains(stale, "室内") {
			t.Fatal(stale)
		}
	})
	t.Run("HZ04_exclude_museum", func(t *testing.T) {
		check(t, "博物馆", 3)
		check(t, "博物馆 阅读室")
	})
	t.Run("HZ05_missing_forecast_day", func(t *testing.T) {
		// Only assert date coverage. Wall-clock fetch metadata is deliberately ignored.
		s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path != "/v7/weather/3d" || r.URL.Query().Get("location") != "101210101" {
				t.Errorf("unexpected request %s", r.URL)
				http.Error(w, "unexpected", 400)
				return
			}
			fmt.Fprint(w, `{"code":"200","updateTime":"2027-03-05T08:30:00+08:00","daily":[
    {"fxDate":"2027-03-06","tempMin":"8","tempMax":"15","textDay":"晴","precip":"0"},
    {"fxDate":"2027-03-08","tempMin":"6","tempMax":"10","textDay":"小雨","precip":"8"}]}`)
		}))
		defer s.Close()
		result, err := NewWeather("fixture", s.URL).forecast(context.Background(), weatherLocation{ID: "101210101", Timezone: "Asia/Shanghai"}, "杭州", day)
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(result, "请求日期："+day) || !strings.Contains(result, "天气未知") {
			t.Fatal(result)
		}
		for _, term := range []string{"晴", "小雨", "°C", "活动备选"} {
			if strings.Contains(result, term) {
				t.Fatal(result)
			}
		}
	})
}
