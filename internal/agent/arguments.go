package agent

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"
	"unicode/utf8"
)

var errArgumentObject = errors.New("工具参数必须是单个有效的 JSON 对象")

// Decode top-level keys before a map could silently replace earlier values.
// Tool arguments are case-sensitive maps, unlike the HTTP API's Go structs.
func toolArguments(raw string, schema map[string]any) (map[string]any, error) {
	// Some clients omit arguments for no-argument tools.
	if raw == "" {
		raw = "{}"
	}
	if !utf8.ValidString(raw) {
		return nil, errArgumentObject
	}
	d := json.NewDecoder(strings.NewReader(raw))
	if start, err := d.Token(); err != nil || start != json.Delim('{') {
		return nil, errArgumentObject
	}
	params := make(map[string]any)
	for d.More() {
		token, err := d.Token()
		key, ok := token.(string)
		if err != nil || !ok {
			return nil, errArgumentObject
		}
		if _, seen := params[key]; seen {
			return nil, errors.New("参数名重复，请每个字段只提供一次")
		}
		var value any
		if d.Decode(&value) != nil {
			return nil, errArgumentObject
		}
		params[key] = value
	}
	if end, err := d.Token(); err != nil || end != json.Delim('}') {
		return nil, errArgumentObject
	}
	if _, err := d.Token(); err != io.EOF {
		return nil, errArgumentObject
	}
	if schema["additionalProperties"] == false {
		if err := checkClosedArguments(params, schema); err != nil {
			return nil, err
		}
	}
	return params, nil
}

// The built-ins use flat string fields. Domain rules such as valid calendar
// dates and forecast coverage remain in each tool, not in a schema interpreter.
func checkClosedArguments(params, schema map[string]any) error {
	properties, _ := schema["properties"].(map[string]any)
	required, _ := schema["required"].([]string)
	for _, key := range required {
		if _, ok := params[key]; !ok {
			return fmt.Errorf("缺少必填参数 %s", key)
		}
	}
	for key, value := range params {
		property, ok := properties[key].(map[string]any)
		if !ok {
			return errors.New("存在未声明的参数，请按工具定义检查字段名和大小写")
		}
		if property["type"] == "string" {
			s, ok := value.(string)
			if !ok || (slices.Contains(required, key) && strings.TrimSpace(s) == "") {
				return fmt.Errorf("请检查字符串参数 %s，必填项不能为空", key)
			}
			if options, ok := property["enum"].([]string); ok && !slices.Contains(options, s) {
				return fmt.Errorf("%s 仅支持 %s", key, strings.Join(options, "、"))
			}
		}
	}
	return nil
}
