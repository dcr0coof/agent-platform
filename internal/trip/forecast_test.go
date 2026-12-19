package trip

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/dcr0coof/agent-platform/internal/config"
	"github.com/dcr0coof/agent-platform/internal/llm"
	"github.com/dcr0coof/agent-platform/internal/tool"
	"github.com/dcr0coof/agent-platform/internal/tool/builtin"
)

func TestForecastCalendar(t *testing.T) {
	f := &forecastCheck{destination: "杭州", start: "2028-02-28", end: "2028-03-01", dates: make(map[string]bool)}
	f.record("北京", "1", []string{"2028-02-29"})
	if f.summary() != "" {
		t.Fatal("another city counted")
	}
	f.record("杭州", "2", []string{"2028-03-02", "2028-02-28"})
	f.record("杭州", "2", []string{"2028-02-28", "2028-03-01"})
	if note := f.summary(); !strings.Contains(note, "2/3 天") || !strings.Contains(note, "2028-02-29 天气未知") {
		t.Fatal(note)
	}
	f.record("杭州", "2", []string{"2028-02-29"})
	if note := f.summary(); !strings.Contains(note, "3/3 天") || strings.Contains(note, "未知") {
		t.Fatal(note)
	}
	f.record("杭州", "3", nil)
	if note := f.summary(); !strings.Contains(note, "无法合并") {
		t.Fatal(note)
	}

	long := &forecastCheck{destination: "101210101", start: "0001-01-01", end: "9999-12-31", dates: make(map[string]bool)}
	long.record("杭州", "101210101", nil)
	if note := long.summary(); !strings.Contains(note, "0/3652059 天") || !strings.Contains(note, "0001-01-01 至 9999-12-31 天气未知") {
		t.Fatal(note)
	}
}

// Script only the model's choice of calls. Use the actual registry, cache,
// provider validation and run post-processing.
func forecastRunner(weather *builtin.Weather, args ...string) AgentRunner {
	reg := tool.NewRegistry()
	reg.Register(weather)
	model := modelFunc(func(_ context.Context, msgs []llm.Message, _ []llm.ToolDef) (*llm.Response, error) {
		last := msgs[len(msgs)-1]
		if last.Role == llm.RoleTool || last.Content == "继续" {
			return &llm.Response{Content: "建议备好雨具。\n" + costMark + sampleSheet}, nil
		}
		var calls []llm.ToolCall
		for i, arg := range args {
			call := llm.ToolCall{ID: fmt.Sprintf("query-%d", i), Type: "function"}
			call.Function.Name = "weather"
			call.Function.Arguments = arg
			calls = append(calls, call)
		}
		return &llm.Response{ToolCalls: calls}, nil
	})
	return AgentRunner{Client: model, Tools: reg, MaxMessages: 20, MaxIterations: 3}
}

// Explicit opt-in only. No model credentials or conversation database needed.
func TestForecastLiveHangzhou(t *testing.T) {
	if os.Getenv("TRIP_LIVE_QWEATHER") != "1" {
		t.Skip("requires opt-in and configured QWeather JWT")
	}
	cfg, err := config.Load("")
	if err != nil || cfg.Weather.PrivateKeyFile == "" {
		t.Fatal("missing QWeather JWT configuration")
	}
	weather, err := builtin.NewConfiguredWeather(cfg.Weather)
	if err != nil {
		t.Fatal("cannot initialize QWeather JWT")
	}
	today := time.Now().In(time.FixedZone("Hangzhou", 8*3600))
	c := Constraints{Destination: "101210101", StartDate: today.Format(time.DateOnly), EndDate: today.AddDate(0, 0, 4).Format(time.DateOnly)}
	ctx, cancel := context.WithTimeout(context.Background(), 35*time.Second)
	defer cancel()
	msgs, err := forecastRunner(weather, `{"city":"101210101","type":"forecast"}`).Execute(ctx, Session{Constraints: c}, "查杭州逐日预报", func(string, string) error { return nil })
	if err != nil || len(msgs) != 4 || !strings.HasPrefix(msgs[2].Content, "【3天天气预报】") {
		t.Fatal("no validated Hangzhou forecast")
	}
	reply := msgs[3].Content
	if !strings.Contains(reply, "3/5 天") || !strings.Contains(reply, "天气未知") {
		t.Fatal("expected three forecast days and two uncovered days")
	}
}

func TestForecastTripEvidence(t *testing.T) {
	var requests atomic.Int32
	var invalid atomic.Bool
	provider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		switch r.URL.Path {
		case "/geo/v2/city/lookup":
			fmt.Fprint(w, `{"code":"200","location":[{"id":"101210101"}]}`)
		case "/v7/weather/3d":
			if invalid.Load() {
				fmt.Fprint(w, `{"code":"200","daily":[{"fxDate":"2027-03-06","tempMax":"5","tempMin":"10","textDay":"晴"}]}`)
				return
			}
			fmt.Fprint(w, `{"code":"200","daily":[{"fxDate":"2027-03-06","tempMax":"20","tempMin":"10","textDay":"晴"},{"fxDate":"2027-03-07","tempMax":"21","tempMin":"11","textDay":"阴"}]}`)
		case "/v7/weather/now":
			fmt.Fprint(w, `{"code":"200","now":{"temp":"18","text":"晴"}}`)
		default:
			t.Errorf("unexpected path %s", r.URL.Path)
		}
	}))
	defer provider.Close()
	weather := builtin.NewWeather("fixture", provider.URL)
	const single = `{"city":"杭州","date":"2027-03-06"}`
	const all = `{"city":"杭州","type":"forecast"}`
	c := Constraints{Destination: "杭州", StartDate: "2027-03-05", EndDate: "2027-03-08", Travelers: 2, Budget: 2000, BudgetScope: "all"}
	h := setup(t, forecastRunner(weather, single, single))
	var s Session
	h.request("POST", "/api/sessions", sessionInput{Title: "杭州", Constraints: c}, 201, &s)
	runTurn := func(input, key string) Run {
		t.Helper()
		var run Run
		h.request("POST", "/api/sessions/"+s.ID+"/runs", startBody(input, "forecast-"+key, s.Revision), 202, &run)
		run = h.wait(run.ID)
		if run.Status != "completed" {
			t.Fatal(run.Status)
		}
		h.request("GET", "/api/sessions/"+s.ID, nil, 200, &s)
		return run
	}
	run := runTurn("核对天气和预算", "check")
	if len(s.Messages) != 5 || requests.Load() != 2 {
		t.Fatal(len(s.Messages), requests.Load())
	}
	first, second, reply := s.Messages[2], s.Messages[3], s.Messages[4].Content
	if first.ToolCallID != "query-0" || second.ToolCallID != "query-1" || first.Content != second.Content || strings.Contains(first.Content, "行程天气核对") {
		t.Fatal("raw evidence or pairing changed")
	}
	if !strings.Contains(reply, "预算复核") || !strings.Contains(reply, "1/4 天") || !strings.Contains(reply, "2027-03-05、2027-03-07 至 2027-03-08 天气未知") {
		t.Fatal(reply)
	}
	var checked int
	for _, e := range run.Events {
		if e.Type == "plan.checked" && strings.Contains(e.Detail, "1/4 天") && strings.Contains(reply, e.Detail) {
			checked++
		}
	}
	if checked != 1 {
		t.Fatal("missing or duplicate check", checked)
	}
	runTurn("继续", "next")
	if strings.Contains(s.Messages[len(s.Messages)-1].Content, "行程天气核对") {
		t.Fatal("history leaked into new run")
	}

	for _, tc := range []struct{ arg, want string }{
		{all, "2/4 天"},
		{`{"city":"杭州","date":"2027-03-08"}`, "0/4 天"},
		{`{"city":"杭州","type":"now"}`, ""},
		{`{"city":"北京","type":"forecast"}`, ""},
	} {
		msgs, err := forecastRunner(weather, tc.arg).Execute(context.Background(), Session{Constraints: c}, "天气", func(string, string) error { return nil })
		if err != nil {
			t.Fatal(err)
		}
		got := msgs[len(msgs)-1].Content
		if !strings.Contains(got, tc.want) || strings.Contains(got, "行程天气核对") != (tc.want != "") {
			t.Fatal(tc.arg, got)
		}
	}
	invalid.Store(true)
	runTurn("再查天气", "invalid")
	if !strings.Contains(s.Messages[len(s.Messages)-2].Content, "工具执行失败") || strings.Contains(s.Messages[len(s.Messages)-1].Content, "行程天气核对") {
		t.Fatal("failed query counted as validated evidence")
	}
}

func TestForecastSessionIsolation(t *testing.T) {
	reg := tool.NewRegistry()
	weather := builtin.NewWeather("fixture", "")
	reg.Register(weather)
	makeCheck := func(dest string) (*forecastCheck, tool.Tool) {
		_, lookups, _ := planTools(reg, "天气", Constraints{})
		check := trackForecast(lookups, Constraints{Destination: dest, StartDate: "2027-03-06", EndDate: "2027-03-06"})
		return check, lookups[0].Tool
	}
	first, a := makeCheck("杭州")
	second, b := makeCheck("北京")
	empty, original := makeCheck(" ")
	if first == nil || second == nil || first == second || a == b || original != weather || empty != nil {
		t.Fatal("forecast state must be scoped to the selected run")
	}
}
