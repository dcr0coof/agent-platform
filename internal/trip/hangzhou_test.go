package trip

import (
	"strings"
	"testing"

	"github.com/dcr0coof/agent-platform/internal/tool"
)

// Inputs are confirmed state and synthetic model output, not an NLU benchmark.
func TestHangzhouBudget(t *testing.T) {
	c := Constraints{
		Origin: "武汉", Destination: "杭州",
		StartDate: "2027-03-06", EndDate: "2027-03-07",
		Travelers: 2, Budget: 1500, Preferences: "不自驾，尽量少走路",
	}
	const sheet = `{"scope":"local","travelers":2,"transport":0,"lodging":0,"local":1200,"total":1200}`
	t.Run("HZ01_missing_scope", func(t *testing.T) {
		if err := c.Validate(); err != nil {
			t.Fatal(err)
		}
		_, _, detail := planTools(tool.NewRegistry(), "两人去杭州两天，预算 1500 元。", c)
		if !strings.Contains(detail, "预算是否包含往返交通和住宿") {
			t.Fatal(detail)
		}
		_, note := reviewCosts(costMark+sheet, c)
		if !strings.Contains(note, "请先保存") || strings.Contains(note, "估算余") {
			t.Fatal(note)
		}
	})
	c.BudgetScope = "local"
	t.Run("HZ02_local_only", func(t *testing.T) {
		if err := c.Validate(); err != nil {
			t.Fatal(err)
		}
		if gaps := c.Missing(); len(gaps) != 0 {
			t.Fatal(gaps)
		}
		_, note := reviewCosts(costMark+sheet, c)
		if !strings.Contains(note, "2 人，仅当地 1200") || !strings.Contains(note, "余 300.00 元") {
			t.Fatal(note)
		}
		for _, bad := range []string{
			strings.Replace(sheet, `"transport":0`, `"transport":900`, 1),
			strings.Replace(sheet, `"travelers":2`, `"travelers":1`, 1),
		} {
			if _, note := reviewCosts(costMark+bad, c); !strings.Contains(note, "无法比较") {
				t.Fatal(note)
			}
		}
	})
	t.Run("HZ06_locked_minimum_over_cap", func(t *testing.T) {
		revised := c
		revised.Budget = 999.50
		// Only locked expenses remain. The supplied total incorrectly claims 900.
		const locked = `{"scope":"local","travelers":2,"transport":0,"lodging":0,"local":1200,"total":900}`
		_, note := reviewCosts(costMark+locked, revised)
		if !strings.Contains(note, "900 元与分项之和不符") || !strings.Contains(note, "超出已存预算 200.50 元") {
			t.Fatal(note)
		}
	})
}
