package service

import (
	"bufio"
	"bytes"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
)

func parseRuleDataPayloads(raw []byte) ([]map[string]any, error) {
	return parseRuleDataPayloadsWithConfig(raw, nil, nil)
}

func parseRuleDataPayloadsWithConfig(raw []byte, config map[string]any, cleanConfig map[string]any) ([]map[string]any, error) {
	raw = bytes.TrimSpace(raw)
	if len(raw) == 0 {
		return nil, nil
	}
	if normalizeRulePayloadFormat(config) == "text" {
		return parseRuleTextPayloads(raw, config)
	}
	var object map[string]any
	if err := json.Unmarshal(raw, &object); err == nil && object != nil {
		return []map[string]any{limitRulePayloadMapDepth(object, rulePayloadParseDepth(cleanConfig))}, nil
	}
	var objects []map[string]any
	if err := json.Unmarshal(raw, &objects); err == nil {
		maxDepth := rulePayloadParseDepth(cleanConfig)
		for index := range objects {
			objects[index] = limitRulePayloadMapDepth(objects[index], maxDepth)
		}
		return objects, nil
	}
	scanner := bufio.NewScanner(bytes.NewReader(raw))
	scanner.Buffer(make([]byte, 1024), 1024*1024*10)
	var result []map[string]any
	lineNo := 0
	maxDepth := rulePayloadParseDepth(cleanConfig)
	for scanner.Scan() {
		lineNo++
		line := bytes.TrimSpace(scanner.Bytes())
		if len(line) == 0 {
			continue
		}
		var item map[string]any
		if err := json.Unmarshal(line, &item); err != nil {
			return nil, fmt.Errorf("第 %d 行不是合法 JSON 对象: %w", lineNo, err)
		}
		result = append(result, limitRulePayloadMapDepth(item, maxDepth))
	}
	if err := scanner.Err(); err != nil {
		return nil, err
	}
	if result == nil {
		result = []map[string]any{}
	}
	return result, nil
}

func normalizeRulePayloadFormat(config map[string]any) string {
	format := strings.ToLower(strings.TrimSpace(ruleConfigString(config, "payloadFormat")))
	if format == "" {
		format = strings.ToLower(strings.TrimSpace(ruleConfigString(config, "format")))
	}
	switch format {
	case "text", "header", "header_text", "header-text", "vpcflow", "vpc-flow":
		return "text"
	default:
		return "json"
	}
}

func parseRuleTextPayloads(raw []byte, config map[string]any) ([]map[string]any, error) {
	headerLine := strings.TrimSpace(ruleConfigString(config, "textHeader"))
	scanner := bufio.NewScanner(bytes.NewReader(raw))
	scanner.Buffer(make([]byte, 1024), 1024*1024*10)
	var (
		fields []string
		result []map[string]any
		lineNo int
	)
	if headerLine != "" {
		fields = splitRuleTextFields(headerLine, config)
	}
	for scanner.Scan() {
		lineNo++
		line := strings.TrimSpace(scanner.Text())
		if line == "" {
			continue
		}
		if len(fields) == 0 {
			fields = splitRuleTextFields(strings.TrimPrefix(line, "#"), config)
			continue
		}
		values := splitRuleTextFields(line, config)
		if len(values) == 0 {
			continue
		}
		row := make(map[string]any, len(fields))
		for index, field := range fields {
			if field == "" {
				continue
			}
			if index < len(values) {
				row[field] = values[index]
			} else {
				row[field] = ""
			}
		}
		if len(values) > len(fields) {
			row["_extra"] = strings.Join(values[len(fields):], " ")
		}
		result = append(result, row)
	}
	if err := scanner.Err(); err != nil {
		return nil, err
	}
	if len(fields) == 0 {
		return nil, fmt.Errorf("文本日志缺少表头")
	}
	if result == nil {
		result = []map[string]any{}
	}
	return result, nil
}

func splitRuleTextFields(line string, config map[string]any) []string {
	line = strings.TrimSpace(line)
	switch strings.ToLower(strings.TrimSpace(ruleConfigString(config, "textDelimiter"))) {
	case "comma", "csv", ",":
		return splitAndTrimRuleTextFields(line, ",")
	case "tab", "tsv", "\\t":
		return splitAndTrimRuleTextFields(line, "\t")
	case "pipe", "|":
		return splitAndTrimRuleTextFields(line, "|")
	default:
		if delimiter := ruleConfigString(config, "delimiter"); delimiter != "" && delimiter != "whitespace" {
			return splitAndTrimRuleTextFields(line, delimiter)
		}
		return strings.Fields(line)
	}
}

func splitAndTrimRuleTextFields(line, delimiter string) []string {
	parts := strings.Split(line, delimiter)
	result := make([]string, 0, len(parts))
	for _, part := range parts {
		part = strings.TrimSpace(part)
		if part != "" {
			result = append(result, part)
		}
	}
	return result
}

func rulePayloadParseDepth(cleanConfig map[string]any) int {
	depth := toInt64(cleanConfig["parseDepth"])
	if depth <= 0 {
		depth = toInt64(cleanConfig["maxParseDepth"])
	}
	if depth < 0 {
		return 0
	}
	return int(depth)
}

func limitRulePayloadMapDepth(payload map[string]any, maxDepth int) map[string]any {
	if maxDepth <= 0 {
		return payload
	}
	limited, ok := limitRulePayloadDepth(payload, 0, maxDepth).(map[string]any)
	if !ok {
		return payload
	}
	return limited
}

func limitRulePayloadDepth(value any, depth int, maxDepth int) any {
	if maxDepth <= 0 {
		return value
	}
	switch typed := value.(type) {
	case map[string]any:
		if depth >= maxDepth {
			return compactRulePayloadJSON(typed)
		}
		next := make(map[string]any, len(typed))
		for key, item := range typed {
			next[key] = limitRulePayloadDepth(item, depth+1, maxDepth)
		}
		return next
	case []any:
		if depth >= maxDepth {
			return compactRulePayloadJSON(typed)
		}
		next := make([]any, 0, len(typed))
		for _, item := range typed {
			next = append(next, limitRulePayloadDepth(item, depth+1, maxDepth))
		}
		return next
	default:
		return value
	}
}

func compactRulePayloadJSON(value any) string {
	raw, err := json.Marshal(value)
	if err != nil {
		return fmt.Sprint(value)
	}
	return string(raw)
}

func ruleJsonPathValue(vars map[string]any, path string) (any, bool) {
	segments := parseRuleJsonPath(path)
	if len(segments) == 0 {
		return nil, false
	}
	var current any
	if segments[0] == "$" {
		if payload, ok := vars["payload"]; ok {
			current = payload
		} else if data, ok := vars["data"]; ok {
			current = data
		} else {
			current = vars
		}
		segments = segments[1:]
	} else {
		var ok bool
		current, ok = vars[segments[0]]
		if !ok {
			return nil, false
		}
		segments = segments[1:]
	}
	for _, segment := range segments {
		switch typed := current.(type) {
		case map[string]any:
			value, ok := typed[segment]
			if !ok {
				return nil, false
			}
			current = value
		case []any:
			index, err := strconv.Atoi(segment)
			if err != nil || index < 0 || index >= len(typed) {
				return nil, false
			}
			current = typed[index]
		default:
			return nil, false
		}
	}
	return current, true
}

func parseRuleJsonPath(path string) []string {
	path = strings.TrimSpace(path)
	if path == "" {
		return nil
	}
	path = strings.ReplaceAll(path, "[", ".")
	path = strings.ReplaceAll(path, "]", "")
	path = strings.ReplaceAll(path, "'", "")
	path = strings.ReplaceAll(path, "\"", "")
	parts := strings.Split(path, ".")
	segments := make([]string, 0, len(parts))
	for _, part := range parts {
		part = strings.TrimSpace(part)
		if part != "" {
			segments = append(segments, part)
		}
	}
	return segments
}
