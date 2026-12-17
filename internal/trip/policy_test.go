package trip

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/dcr0coof/agent-platform/internal/llm"
	"github.com/dcr0coof/agent-platform/internal/tool"
)

type policyProbe struct {
	oversizedEvidence
	name  string
	calls int
	fail  bool
}

func (p *policyProbe) Name() string { return p.name }
func (p *policyProbe) Execute(context.Context, map[string]any) (string, error) {
	p.calls++
	if p.fail {
		return "", errors.New("unavailable")
	}
	return "ok", nil
}

const sampleSheet = `{"scope":"all","travelers":2,"transport":900,"lodging":500,"local":400,"total":1700}`

func TestPlanPolicyAndReview(t *testing.T) {
	reg := tool.NewRegistry()
	weather := &policyProbe{name: "weather"}
	calc := &policyProbe{name: "calculator"}
	reg.Register(weather)
	reg.Register(calc)
	rounds := 0
	model := modelFunc(func(_ context.Context, m []llm.Message, defs []llm.ToolDef) (*llm.Response, error) {
		rounds++
		if len(defs) != 1 || defs[0].Function.Name != "calculator" {
			t.Fatal("wrong tools", defs)
		}
		if rounds == 1 {
			var calls []llm.ToolCall
			for _, id := range []string{"a", "b", "c"} {
				tc := llm.ToolCall{ID: id, Type: "function"}
				tc.Function.Name = "calculator"
				tc.Function.Arguments = `{"expression":"900+500+400"}`
				if id == "c" {
					tc.Function.Name = "weather"
				}
				calls = append(calls, tc)
			}
			return &llm.Response{ToolCalls: calls}, nil
		}
		return &llm.Response{Content: "方案\n" + costMark + sampleSheet}, nil
	})
	runner := AgentRunner{Client: model, Tools: reg, MaxMessages: 20, MaxIterations: 3}
	var events []string
	emit := func(k, d string) error { events = append(events, k); return nil }
	ss := Session{Constraints: Constraints{Travelers: 2, Budget: 1750.5, BudgetScope: "all"}}
	msgs, err := runner.Execute(context.Background(), ss, "只算预算", emit)
	if err != nil || len(msgs) != 6 || weather.calls != 0 || calc.calls != 1 {
		t.Fatal(msgs, err, weather.calls, calc.calls)
	}
	for i, id := range []string{"a", "b", "c"} {
		if msgs[i+2].ToolCallID != id {
			t.Fatal("tool pairing lost")
		}
	}
	answer := msgs[5].Content
	if !strings.Contains(answer, "超出已存预算 49.50") || !strings.Contains(answer, "1700 元与分项之和不符") || strings.Contains(answer, costMark) {
		t.Fatal(answer)
	}
	if !strings.Contains(strings.Join(events, " "), "tool.reused plan.checked") {
		t.Fatal(events)
	}
	ss.Constraints.StartDate = "2026-02-31"
	if _, err = runner.Execute(context.Background(), ss, "继续", emit); err == nil || rounds != 2 {
		t.Fatal("invalid dates passed")
	}
}

func TestLookupScopeAndRetry(t *testing.T) {
	reg := tool.NewRegistry()
	p := &policyProbe{name: "weather", fail: true}
	reg.Register(p)
	for _, input := range []string{"不使用工具", "不要查天气", "禁止联网"} {
		r, _, _ := planTools(reg, input, Constraints{})
		if len(r.List()) != 0 {
			t.Fatal(input)
		}
	}
	for i := 0; i < 2; i++ {
		r, _, _ := planTools(reg, "明天天气", Constraints{})
		w, _ := r.Get("weather")
		for _, city := range []string{"杭州", "杭州", "北京"} {
			_, _ = w.Execute(context.Background(), map[string]any{"city": city})
			p.fail = false
		}
	}
	if p.calls != 5 {
		t.Fatal("wrong cache scope", p.calls)
	}
}

func TestCostReviewBoundaries(t *testing.T) {
	c := Constraints{Travelers: 2, Budget: 1800, BudgetScope: "all"}
	for _, tc := range []struct{ raw, want string }{
		{sampleSheet, "余 0.00"},
		{strings.Replace(sampleSheet, "all", "local", 1), "不一致"},
		{strings.Replace(sampleSheet, ":2,", ":1,", 1), "不一致"},
		{strings.Replace(sampleSheet, "900", "null", 1), "无法核算"},
		{strings.Replace(sampleSheet, "900", "-1", 1), "无法核算"},
		{strings.Replace(sampleSheet, "900", `900,"transport":1`, 1), "无法核算"},
		{sampleSheet + " {}", "无法核算"},
	} {
		if got := checkSheet(tc.raw, c); !strings.Contains(got, tc.want) {
			t.Fatal(got, tc)
		}
	}
	if _, note := reviewCosts("人均 500 元", c); !strings.Contains(note, "无法判断") {
		t.Fatal(note)
	}
	c.BudgetScope = "local"
	if got := checkSheet(strings.Replace(sampleSheet, "all", "local", 1), c); !strings.Contains(got, "不一致") {
		t.Fatal(got)
	}
}
