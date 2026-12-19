package builtin

import (
	"compress/gzip"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"time"
)

// Weather 和风天气查询工具
type Weather struct {
	apiKey          string
	jwt             *weatherSigner
	baseURL         string
	client          *http.Client
	observeForecast func(city, locationID string, dates []string)
}

// WithForecastObserver returns a per-run copy. Only report validated dates
// whose detail rows were sent to the model, never the provider's full index.
func (w Weather) WithForecastObserver(observe func(city, locationID string, dates []string)) *Weather {
	w.observeForecast = observe
	return &w
}

type weatherLocation struct {
	ID, Timezone string
}

// NewWeather 创建天气工具
// apiKey: 和风天气 API Key
func NewWeather(apiKey, baseURL string) *Weather {
	return &Weather{
		apiKey:  apiKey,
		baseURL: strings.TrimRight(strings.TrimSpace(baseURL), "/"),
		client:  &http.Client{Timeout: 15 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }},
	}
}

func (w *Weather) Name() string { return "weather" }

func (w *Weather) Description() string {
	return "查询指定城市的实时天气或未来天气预报。" +
		"参数 city 可以是城市中文名（如'北京'、'上海'）或城市 ID。" +
		"城市搜索存在多个候选时，必须先请用户选择地点，再将选中的 Location ID 作为 city 重试，不得自行选择第一项。" +
		"参数 type 可选 'now'（实时天气，默认）或 'forecast'（3天预报）。" +
		"查询指定日期必须传 date（YYYY-MM-DD），此时默认 forecast；只能使用返回中覆盖该日期的数据，未覆盖则天气未知。"
}

func (w *Weather) Parameters() map[string]interface{} {
	return map[string]interface{}{
		"type":                 "object",
		"additionalProperties": false,
		"properties": map[string]interface{}{
			"city": map[string]interface{}{
				"type":        "string",
				"description": "城市名称，或用户已选择的候选 Location ID；多个候选时先澄清地点",
			},
			"type": map[string]interface{}{
				"type":        "string",
				"description": "查询类型：now（实时天气）或 forecast（3天预报）",
				"enum":        []string{"now", "forecast"},
			},
			"date": map[string]interface{}{
				"type":        "string",
				"description": "目的地的预报日期 YYYY-MM-DD；仅用于 forecast，未覆盖时返回未知。不传则返回三天接口提供的全部日期。",
			},
		},
		"required": []string{"city"},
	}
}

func (w *Weather) Execute(ctx context.Context, params map[string]interface{}) (string, error) {
	if err := ctx.Err(); err != nil {
		return "", err
	}
	city, ok := params["city"].(string)
	city = strings.TrimSpace(city)
	if !ok || city == "" {
		return "", fmt.Errorf("请提供城市名称")
	}

	queryType := "now"
	date := ""
	if value, exists := params["date"]; exists {
		var valid bool
		date, valid = value.(string)
		if _, err := time.Parse("2006-01-02", date); !valid || err != nil {
			return "", fmt.Errorf("date 必须是有效日期，格式为 YYYY-MM-DD")
		}
		queryType = "forecast"
	}
	if value, exists := params["type"]; exists {
		var valid bool
		queryType, valid = value.(string)
		if !valid || (queryType != "now" && queryType != "forecast") {
			return "", fmt.Errorf("type 必须是 now 或 forecast")
		}
	}
	if date != "" && queryType != "forecast" {
		return "", fmt.Errorf("指定 date 时 type 必须是 forecast，不能使用实时天气代替预报")
	}
	if w.baseURL == "" {
		return "", fmt.Errorf("请配置和风天气专属 API Host（AGENT_WEATHER_BASE_URL）")
	}

	// 1. 城市搜索 → location ID
	location, err := w.cityLookup(ctx, city)
	if err != nil {
		return "", fmt.Errorf("城市查询失败: %w", err)
	}

	// 2. 查询天气
	switch queryType {
	case "forecast":
		return w.forecast(ctx, location, city, date)
	default:
		return w.now(ctx, location.ID)
	}
}

// cityLookup keeps the selected location's timezone with its ID.
func (w *Weather) cityLookup(ctx context.Context, city string) (weatherLocation, error) {
	u := w.endpoint("/geo/v2/city/lookup", city)

	data, err := w.doGet(ctx, u)
	if err != nil {
		return weatherLocation{}, err
	}

	var result struct {
		Code     string `json:"code"`
		Location []struct {
			ID      string `json:"id"`
			Name    string `json:"name"`
			Adm2    string `json:"adm2"`
			Adm1    string `json:"adm1"`
			Country string `json:"country"`
			TZ      string `json:"tz"`
		} `json:"location"`
	}
	if err := json.Unmarshal(data, &result); err != nil {
		return weatherLocation{}, fmt.Errorf("解析城市数据失败: %w", err)
	}

	if result.Code == "403" {
		return weatherLocation{}, fmt.Errorf("天气 API 拒绝访问（403），请检查 API Host、凭证和订阅权限")
	}
	if result.Code != "200" || len(result.Location) == 0 {
		return weatherLocation{}, fmt.Errorf("未找到城市 '%s'（code=%s）", city, result.Code)
	}

	seen := make(map[string]weatherLocation)
	var candidates []string
	for _, location := range result.Location {
		id := strings.TrimSpace(location.ID)
		if id == "" {
			return weatherLocation{}, fmt.Errorf("城市搜索响应缺少地点 ID，无法确认目的地")
		}
		if _, exists := seen[id]; exists {
			continue
		}
		seen[id] = weatherLocation{ID: id, Timezone: strings.TrimSpace(location.TZ)}
		candidates = append(candidates, fmt.Sprintf("%s（%s / %s / %s，Location ID：%s）", location.Name, location.Adm2, location.Adm1, location.Country, id))
	}
	// An explicit returned ID selects a candidate; names and provider ranking do not.
	if selected, exists := seen[city]; exists {
		return selected, nil
	}
	if len(seen) == 1 {
		return seen[strings.TrimSpace(result.Location[0].ID)], nil
	}
	return weatherLocation{}, fmt.Errorf("地点不明确，尚未查询天气。请用户选择以下候选，再将选中的 Location ID 作为 city 重试：\n%s", strings.Join(candidates, "\n"))
}

// now 实时天气
func (w *Weather) now(ctx context.Context, locationID string) (string, error) {
	u := w.endpoint("/v7/weather/now", locationID)

	data, err := w.doGet(ctx, u)
	if err != nil {
		return "", err
	}

	fetchedAt := time.Now().UTC()
	var result struct {
		Code       string `json:"code"`
		UpdateTime string `json:"updateTime"`
		Now        struct {
			ObsTime   string `json:"obsTime"`
			Temp      string `json:"temp"`
			FeelsLike string `json:"feelsLike"`
			Text      string `json:"text"`
			WindDir   string `json:"windDir"`
			WindScale string `json:"windScale"`
			Humidity  string `json:"humidity"`
		} `json:"now"`
	}
	if err := json.Unmarshal(data, &result); err != nil {
		return "", fmt.Errorf("解析天气数据失败: %w", err)
	}

	if result.Code != "200" {
		return "", fmt.Errorf("天气查询失败（code=%s），请确认 Key 是否已激活实时天气 API", result.Code)
	}
	if strings.TrimSpace(result.Now.Temp) == "" || strings.TrimSpace(result.Now.Text) == "" {
		return "", fmt.Errorf("天气响应缺少温度或天气描述")
	}
	if _, ok := temperatureValue(result.Now.Temp); !ok {
		return "", fmt.Errorf("天气响应包含无效温度，无法作为规划依据")
	}

	return fmt.Sprintf("【天气观测】\n%s温度：%s°C（体感 %s），天气：%s，风向：%s，风力：%s，湿度：%s",
		observationEvidence(locationID, fetchedAt, result.UpdateTime, result.Now.ObsTime),
		result.Now.Temp, observationValue(result.Now.FeelsLike, "°C"), result.Now.Text,
		observationValue(result.Now.WindDir, ""), observationValue(result.Now.WindScale, "级"), observationValue(result.Now.Humidity, "%")), nil
}

func observationValue(value, unit string) string {
	value = strings.TrimSpace(value)
	if value == "" {
		return "未知（未提供）"
	}
	if unit == "°C" || unit == "%" {
		n, valid := temperatureValue(value)
		if !valid || (unit == "%" && (n < 0 || n > 100)) {
			return "未知（数值无效）"
		}
	}
	return value + unit
}

func temperatureValue(value string) (float64, bool) {
	n, err := strconv.ParseFloat(strings.TrimSpace(value), 64)
	return n, err == nil && !math.IsNaN(n) && !math.IsInf(n, 0)
}

func observationEvidence(locationID string, fetchedAt time.Time, updateTime, obsTime string) string {
	updated, _ := providerTimeLabel(updateTime, fetchedAt)
	observed, obs := providerTimeLabel(obsTime, fetchedAt)
	age := "未知，不能确认当前天气"
	if !obs.IsZero() && !obs.After(fetchedAt) {
		age = fetchedAt.Sub(obs).Truncate(time.Second).String() + "（相对获取时间，不保证当前仍相同）"
	}
	return fmt.Sprintf("来源：QWeather\nLocation ID：%s\n获取时间：%s\nAPI 更新时间：%s\n观测时间：%s\n观测年龄：%s\n",
		locationID, fetchedAt.UTC().Format(time.RFC3339), updated, observed, age)
}

// QWeather also documents ISO timestamps without seconds; retain the zone.
func providerTimeLabel(value string, fetchedAt time.Time) (string, time.Time) {
	value = strings.TrimSpace(value)
	if value == "" {
		return "未提供，时间未知", time.Time{}
	}
	for _, layout := range []string{time.RFC3339, "2006-01-02T15:04Z07:00"} {
		parsed, err := time.Parse(layout, value)
		if err != nil || parsed.IsZero() {
			continue
		}
		if parsed.After(fetchedAt) {
			return value + "（晚于获取时间，时钟或数据异常）", parsed
		}
		return value, parsed
	}
	return "格式无效，时间未知", time.Time{}
}

// forecast 3天预报
func (w *Weather) forecast(ctx context.Context, location weatherLocation, city, date string) (string, error) {
	u := w.endpoint("/v7/weather/3d", location.ID)

	data, err := w.doGet(ctx, u)
	if err != nil {
		return "", err
	}
	fetchedAt := time.Now().UTC()

	var result struct {
		Code       string `json:"code"`
		UpdateTime string `json:"updateTime"`
		Daily      []struct {
			FxDate       string `json:"fxDate"`
			TempMax      string `json:"tempMax"`
			TempMin      string `json:"tempMin"`
			TextDay      string `json:"textDay"`
			Precip       string `json:"precip"`
			WindDirDay   string `json:"windDirDay"`
			WindScaleDay string `json:"windScaleDay"`
		} `json:"daily"`
	}
	if err := json.Unmarshal(data, &result); err != nil {
		return "", fmt.Errorf("解析预报数据失败: %w", err)
	}

	if result.Code != "200" || len(result.Daily) == 0 {
		return "", fmt.Errorf("预报查询失败（code=%s）", result.Code)
	}

	sort.Slice(result.Daily, func(i, j int) bool { return result.Daily[i].FxDate < result.Daily[j].FxDate })
	dates := make([]string, 0, len(result.Daily))
	for i, d := range result.Daily {
		if _, err := time.Parse("2006-01-02", d.FxDate); err != nil {
			return "", fmt.Errorf("预报响应包含无效日期")
		}
		if i > 0 && d.FxDate == result.Daily[i-1].FxDate {
			return "", fmt.Errorf("预报响应包含重复日期")
		}
		if strings.TrimSpace(d.TempMin) == "" || strings.TrimSpace(d.TempMax) == "" || strings.TrimSpace(d.TextDay) == "" {
			return "", fmt.Errorf("预报响应缺少温度或天气描述")
		}
		min, minOK := temperatureValue(d.TempMin)
		max, maxOK := temperatureValue(d.TempMax)
		if !minOK || !maxOK || min > max {
			return "", fmt.Errorf("预报响应包含无效温度或颠倒的温度区间，无法作为规划依据")
		}
		dates = append(dates, d.FxDate)
	}
	updated, _ := providerTimeLabel(result.UpdateTime, fetchedAt)
	var output strings.Builder
	fmt.Fprintf(&output, "【3天天气预报】\n来源：QWeather\nLocation ID：%s\n获取时间：%s\n预报更新时间：%s\n可用预报日期：%s\n", location.ID, fetchedAt.Format(time.RFC3339), updated, strings.Join(dates, "、"))
	localDate := destinationDate(location.Timezone, fetchedAt)
	if localDate == "" {
		output.WriteString("目的地时区或当地日期：未知，无法判定活动日期有效性\n")
	} else {
		fmt.Fprintf(&output, "目的地时区：%s\n获取时目的地日期：%s\n", location.Timezone, localDate)
	}
	if date != "" {
		fmt.Fprintf(&output, "请求日期：%s\n", date)
	}
	var included []string
	for _, d := range result.Daily {
		if date != "" && date != d.FxDate {
			continue
		}
		included = append(included, d.FxDate)
		fmt.Fprintf(&output, "  %s：%s，%s~%s°C，风向：%s，风力：%s\n",
			d.FxDate, d.TextDay, d.TempMin, d.TempMax, observationValue(d.WindDirDay, ""), observationValue(d.WindScaleDay, "级"))
		fmt.Fprintf(&output, "    %s\n", precipitationAlternative(d.Precip, result.UpdateTime, fetchedAt, d.FxDate, localDate))
	}
	if w.observeForecast != nil {
		w.observeForecast(city, location.ID, included)
	}
	if len(included) == 0 {
		output.WriteString("天气未知：请求日期未被本次预报覆盖，不能用其他日期的天气推断。\n")
	}
	return output.String(), nil
}

func (w *Weather) doGet(ctx context.Context, url string) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, "GET", url, nil)
	if err != nil {
		return nil, err
	}
	if w.jwt != nil {
		token, err := w.jwt.sign(time.Now())
		if err != nil {
			return nil, fmt.Errorf("和风天气 JWT 签发失败")
		}
		req.Header.Set("Authorization", "Bearer "+token)
	} else {
		req.Header.Set("X-QW-Api-Key", w.apiKey)
	}
	req.Header.Set("Accept", "application/json")

	resp, err := w.client.Do(req)
	if err != nil {
		if w.jwt != nil {
			if ctx.Err() != nil {
				return nil, ctx.Err()
			}
			return nil, fmt.Errorf("和风天气请求失败，请检查网络、超时和 API Host")
		}
		return nil, fmt.Errorf("请求失败: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("天气 HTTP %d (%s)", resp.StatusCode, http.StatusText(resp.StatusCode))
	}
	// 默认 Transport 自动解压；同时兼容主动压缩响应及自定义 Transport。
	var reader io.Reader = resp.Body
	if strings.EqualFold(resp.Header.Get("Content-Encoding"), "gzip") {
		gz, err := gzip.NewReader(resp.Body)
		if err != nil {
			return nil, fmt.Errorf("解压天气响应失败: %w", err)
		}
		defer gz.Close()
		reader = gz
	}

	const maxResponseBytes = 1 << 20
	data, err := io.ReadAll(io.LimitReader(reader, maxResponseBytes+1))
	if err != nil {
		return nil, fmt.Errorf("读取响应失败: %w", err)
	}
	if len(data) > maxResponseBytes {
		return nil, fmt.Errorf("天气响应超过 %d 字节", maxResponseBytes)
	}
	return data, nil
}

func (w *Weather) endpoint(path, location string) string {
	return w.baseURL + path + "?location=" + strings.ReplaceAll(url.QueryEscape(location), "+", "%20")
}
