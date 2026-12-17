package trip

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"strings"

	"github.com/dcr0coof/agent-platform/internal/jsoncheck"
	"github.com/dcr0coof/agent-platform/internal/tool"
)

// Only deterministic or read-only lookups are eligible, within a single
// sequential model run. The original tool call IDs stay in the transcript.
type lookup struct {
	tool.Tool
	results map[string]string
	hits    int
}

func (l *lookup) Execute(ctx context.Context, params map[string]any) (string, error) {
	if err := ctx.Err(); err != nil {
		return "", err
	}
	key, err := json.Marshal(params)
	if err != nil {
		return "", err
	}
	if result, ok := l.results[string(key)]; ok {
		l.hits++
		return result, nil
	}
	result, err := l.Tool.Execute(ctx, params)
	if err == nil && result != "" {
		l.results[string(key)] = result
	}
	return result, err
}

func mentions(input string, terms ...string) bool {
	for _, term := range terms {
		if strings.Contains(input, term) {
			return true
		}
	}
	return false
}

func planTools(reg *tool.Registry, input string, c Constraints) (*tool.Registry, []*lookup, string) {
	selected := tool.NewRegistry()
	var lookups []*lookup
	detail := "已检查出行约束。"
	if missing := c.Missing(); len(missing) > 0 {
		detail += "待确认" + strings.Join(missing, "、") + "。"
	}
	if mentions(input, "不要调用工具", "不使用工具", "禁用工具", "不用工具", "不要用工具") {
		return selected, nil, detail + "按本轮要求停用全部工具，仍由模型回答。"
	}
	arithmetic := mentions(input, "只算预算", "仅计算预算", "只算费用", "只做计算")
	skipWeather := mentions(input, "不要查天气", "不查天气", "不要联网", "禁止联网", "无需联网", "不要查询天气")
	var names []string
	for _, t := range reg.List() {
		name := t.Name()
		if (arithmetic && name != "calculator") || (skipWeather && name == "weather") {
			continue
		}
		names = append(names, name)
		switch name {
		case "weather", "search_travel_guide", "calculator":
			l := &lookup{Tool: t, results: make(map[string]string)}
			lookups = append(lookups, l)
			selected.Register(l)
		default:
			selected.Register(t)
		}
	}
	if arithmetic {
		detail += "本轮仅计算费用。"
	} else if skipWeather {
		detail += "本轮关闭天气查询。"
	}
	if len(names) == 0 {
		detail += "本轮无可用工具。"
	} else {
		detail += "可用工具 " + strings.Join(names, "、") + "。"
	}
	if _, err := selected.Get("weather"); err != nil && !skipWeather && !arithmetic {
		detail += "对话天气工具未配置，侧栏地图独立查询。"
	}
	return selected, lookups, detail
}

const costMark = "【费用核对】"
const costPrompt = "\n本轮如能估算费用，正文写出费用分项，在最后独立一行输出【费用核对】紧接 JSON 对象，禁止代码围栏。对象格式为 {\"scope\":\"all\",\"travelers\":2,\"transport\":900,\"lodging\":500,\"local\":400,\"total\":1800}。各项为全员整个行程的非负整数元，transport 是往返大交通，lodging 是住宿，local 是其余当地开支。按已确认的预算范围填写，local 范围下前两项为 0。不得套用示例值，缺乏依据时省略此行。不要代替程序声称核验成功。"

type costSheet struct {
	Scope     string `json:"scope"`
	Travelers int    `json:"travelers"`
	Transport *int64 `json:"transport"`
	Lodging   *int64 `json:"lodging"`
	Local     *int64 `json:"local"`
	Total     *int64 `json:"total"`
}

func checkSheet(raw string, c Constraints) string {
	const unknown = "费用明细不完整或格式有误，无法核算。"
	if c.Budget <= 0 || c.BudgetScope == "" || c.Travelers == 0 {
		return "请先保存人数、预算及范围，再核算费用。"
	}
	if len(raw) > 1024 || jsoncheck.UniqueStructFields(json.NewDecoder(strings.NewReader(raw))) != nil {
		return unknown
	}
	var s costSheet
	dec := json.NewDecoder(strings.NewReader(raw))
	dec.DisallowUnknownFields()
	if dec.Decode(&s) != nil || dec.Decode(new(any)) != io.EOF {
		return unknown
	}
	for _, v := range []*int64{s.Transport, s.Lodging, s.Local, s.Total} {
		if v == nil || *v < 0 || *v > 100000000 {
			return unknown
		}
	}
	if s.Travelers != c.Travelers || s.Scope != c.BudgetScope || (s.Scope == "local" && (*s.Transport != 0 || *s.Lodging != 0)) {
		return "明细人数或费用范围与已保存约束不一致，无法比较。"
	}
	sum := *s.Transport + *s.Lodging + *s.Local
	scope := fmt.Sprintf("往返 %d + 住宿 %d + 当地 %d", *s.Transport, *s.Lodging, *s.Local)
	if s.Scope == "local" {
		scope = fmt.Sprintf("仅当地 %d", *s.Local)
	}
	result := fmt.Sprintf("%d 人，%s，合计 %d 元。", s.Travelers, scope, sum)
	if *s.Total != sum {
		result += fmt.Sprintf("模型报出的 %d 元与分项之和不符。", *s.Total)
	}
	delta := math.Round(c.Budget*100) - float64(sum*100)
	if delta < 0 {
		return result + fmt.Sprintf("超出已存预算 %.2f 元，建议调整。", -delta/100)
	}
	return result + fmt.Sprintf("按上述估算余 %.2f 元。未核实实际报价。", delta/100)
}

func reviewCosts(answer string, c Constraints) (string, string) {
	var lines []string
	var sheets []string
	for _, line := range strings.Split(answer, "\n") {
		if raw, ok := strings.CutPrefix(strings.TrimSpace(line), costMark); ok {
			sheets = append(sheets, strings.TrimSpace(raw))
		} else {
			lines = append(lines, line)
		}
	}
	body := strings.Join(lines, "\n")
	note := "未提供结构化费用明细，无法判断是否超支。"
	if len(sheets) == 1 {
		note = checkSheet(sheets[0], c)
	}
	if len(sheets) > 1 {
		note = "检测到多组明细，请分方案单独核算。"
	}
	return strings.TrimSpace(body + "\n\n> **预算复核**　" + note), note
}
