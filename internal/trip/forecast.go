package trip

import (
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/dcr0coof/agent-platform/internal/tool/builtin"
)

// Attach only to the selected, run-local wrapper. The server's registry is shared.
func trackForecast(lookups []*lookup, c Constraints) *forecastCheck {
	dest := strings.TrimSpace(c.Destination)
	if dest == "" || c.StartDate == "" || c.EndDate == "" {
		return nil
	}
	for _, l := range lookups {
		if weather, ok := l.Tool.(*builtin.Weather); ok {
			check := &forecastCheck{destination: dest, start: c.StartDate, end: c.EndDate, dates: make(map[string]bool)}
			l.Tool = weather.WithForecastObserver(check.record)
			return check
		}
	}
	return nil
}

// One sequential run, after Constraints.Validate. Retain only dates from
// successful forecast calls, without parsing the human-readable transcript.
type forecastCheck struct {
	destination, start, end string
	locationID              string
	ambiguous               bool
	dates                   map[string]bool
}

func (f *forecastCheck) record(city, locationID string, dates []string) {
	if city != f.destination && locationID != f.destination {
		return
	}
	if f.locationID != "" && locationID != f.locationID {
		f.ambiguous = true
		return
	}
	f.locationID = locationID
	for _, date := range dates {
		if date >= f.start && date <= f.end {
			f.dates[date] = true
		}
	}
}

func (f *forecastCheck) summary() string {
	if f == nil {
		return ""
	}
	if f.ambiguous {
		return "同一目的地返回了不同的和风地点 ID，无法合并预报。请先确认具体地点。"
	}
	if f.locationID == "" {
		return ""
	}
	var dates []string
	for date := range f.dates {
		dates = append(dates, date)
	}
	sort.Strings(dates)

	// Work in UTC calendar days. Subtracting time.Time values directly
	// saturates at ~292 years. Never enumerate a long trip day by day.
	start, _ := time.Parse(time.DateOnly, f.start)
	end, _ := time.Parse(time.DateOnly, f.end)
	total := (end.Unix()-start.Unix())/86400 + 1
	note := fmt.Sprintf("已存行程 %s 至 %s，本轮有 %d/%d 天的和风预报明细。", f.start, f.end, len(dates), total)
	var gaps []string
	next := start
	addGap := func(last time.Time) {
		if last.Before(next) {
			return
		}
		span := next.Format(time.DateOnly)
		if last.After(next) {
			span += " 至 " + last.Format(time.DateOnly)
		}
		gaps = append(gaps, span)
	}
	for _, date := range dates {
		day, _ := time.Parse(time.DateOnly, date)
		addGap(day.AddDate(0, 0, -1))
		next = day.AddDate(0, 0, 1)
	}
	addGap(end)
	if len(gaps) > 0 {
		note += strings.Join(gaps, "、") + " 天气未知，临行前请再查。"
	}
	return note + "仅核对日期，时效请查看天气依据。"
}
