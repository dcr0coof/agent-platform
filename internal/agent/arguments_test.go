package agent

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"testing"

	"github.com/dcr0coof/agent-platform/internal/llm"
	"github.com/dcr0coof/agent-platform/internal/memory"
	"github.com/dcr0coof/agent-platform/internal/tool"
	"github.com/dcr0coof/agent-platform/internal/tool/builtin"
)

// Keep the production schema but count every dispatch, including cache hits.
type dispatchSpy struct {
	tool.Tool
	seen []map[string]any
}

func TestToolArgumentContracts(t *testing.T) {
	weather := &builtin.Weather{}
	guide := &builtin.TravelGuide{}
	calc := &builtin.Calculator{}
	clock := &builtin.DateTime{}
	for _, tc := range []struct {
		name      string
		target    tool.Tool
		raw       string
		wantError string
	}{
		{"escaped duplicate", guide, `{"query":"杭州","exclude":"博物馆","\u0065xclude":""}`, "重复"},
		{"duplicate city", weather, `{"city":"甲","city":"乙"}`, "重复"},
		{"unknown date", weather, `{"city":"杭州","Date":"2027-01-01"}`, "未声明"},
		{"missing", weather, `{}`, "city"},
		{"blank", weather, `{"city":"  "}`, "city"},
		{"bad enum", weather, `{"city":"杭州","type":"daily"}`, "now、forecast"},
		{"null date", weather, `{"city":"杭州","date":null}`, "date"},
		{"bad exclusion", guide, `{"query":"杭州","exclude":["博物馆"]}`, "exclude"},
		{"unknown expression field", calc, `{"expression":"2+3","unit":"元"}`, "未声明"},
		{"number expression", calc, `{"expression":123}`, "expression"},
		{"timezone ignored before", clock, `{"timezone":"UTC"}`, "未声明"},
		{"null", clock, "null", "JSON"},
		{"list", clock, "[]", "JSON"},
		{"trailing", clock, "{}{}", "JSON"},
		{"trailing junk", clock, "{} xxx", "JSON"},
		{"incomplete", clock, "{", "JSON"},
		{"invalid utf8", calc, "{\"expression\":\"\xff\"}", "JSON"},
		{"omitted", clock, "", ""},
		{"empty object", clock, " {} ", ""},
		{"valid forecast", weather, `{"city":"北京","date":"2027-01-01","type":"forecast"}`, ""},
		{"valid expression", calc, `{"expression":"2+3"}`, ""},
		{"empty exclusion", guide, `{"query":"杭州","exclude":""}`, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			schema := tc.target.Parameters()
			if schema["additionalProperties"] != false {
				t.Fatal("schema must disallow extra keys")
			}
			_, err := toolArguments(tc.raw, schema)
			if (tc.wantError == "" && err != nil) || (tc.wantError != "" && (err == nil || !strings.Contains(err.Error(), tc.wantError))) {
				t.Fatalf("want %q, got %v", tc.wantError, err)
			}
		})
	}
}

func TestOpenToolArgumentsRemainCaseSensitive(t *testing.T) {
	params, err := toolArguments(`{"A":1,"a":2,"nested":{"ok":true}}`, nil)
	if err != nil || params["A"] != float64(1) || params["a"] != float64(2) {
		t.Fatal(params, err)
	}
}

func (s *dispatchSpy) Execute(_ context.Context, p map[string]any) (string, error) {
	s.seen = append(s.seen, p)
	return "ok", nil
}

func TestRejectedWeatherArgumentsCanBeCorrected(t *testing.T) {
	reg := tool.NewRegistry()
	spy := &dispatchSpy{Tool: &builtin.Weather{}}
	reg.Register(spy)
	mem := memory.NewBuffer(12)
	calls := 0
	model := chatFunc(func(_ context.Context, m []llm.Message, defs []llm.ToolDef) (*llm.Response, error) {
		calls++
		last := m[len(m)-1]
		switch calls {
		case 1:
			return &llm.Response{ToolCalls: []llm.ToolCall{call("bad", "weather", `{"city":"杭州","Date":"private-value"}`)}}, nil
		case 2:
			if last.ToolCallID != "bad" || last.Role != llm.RoleTool || !strings.Contains(last.Content, "未声明") || strings.Contains(last.Content, "private-value") {
				t.Fatalf("wrong rejection: %+v", last)
			}
			return &llm.Response{ToolCalls: []llm.ToolCall{call("fixed", "weather", `{"city":"杭州","date":"2027-01-02"}`)}}, nil
		default:
			if last.ToolCallID != "fixed" || last.Content != "ok" {
				t.Fatal(last)
			}
			return &llm.Response{Content: "完成"}, nil
		}
	})
	var events []string
	a := New("test", model, mem, reg, 3)
	_, err := a.RunObserved(context.Background(), "杭州预报", func(kind, detail string) error {
		if strings.Contains(detail, "private-value") {
			t.Fatal("argument leaked in event")
		}
		if strings.HasPrefix(kind, "tool.") {
			events = append(events, kind)
		}
		return nil
	})
	if err != nil || len(spy.seen) != 1 || spy.seen[0]["date"] != "2027-01-02" || mem.Len() != 6 || !reflect.DeepEqual(events, []string{"tool.rejected", "tool.started", "tool.completed"}) {
		t.Fatal(err, spy.seen, mem.All(), events)
	}
}

func TestRejectedEventFailureAbortsTurn(t *testing.T) {
	reg := tool.NewRegistry()
	spy := &dispatchSpy{Tool: &builtin.TravelGuide{}}
	reg.Register(spy)
	mem := memory.NewBuffer(6)
	model := chatFunc(func(context.Context, []llm.Message, []llm.ToolDef) (*llm.Response, error) {
		return &llm.Response{ToolCalls: []llm.ToolCall{call("guide", "search_travel_guide", `{"query":"杭州","exclude":"博物馆","\u0065xclude":""}`)}}, nil
	})
	want := errors.New("event unavailable")
	_, err := New("test", model, mem, reg, 2).RunObserved(context.Background(), "查攻略", func(kind, detail string) error {
		if kind == "tool.rejected" {
			return want
		}
		return nil
	})
	if !errors.Is(err, want) || mem.Len() != 0 || len(spy.seen) != 0 {
		t.Fatal(err, mem.All(), spy.seen)
	}
}
