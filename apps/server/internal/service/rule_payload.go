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
	raw = bytes.TrimSpace(raw)
	if len(raw) == 0 {
		return nil, nil
	}
	var object map[string]any
	if err := json.Unmarshal(raw, &object); err == nil && object != nil {
		return []map[string]any{object}, nil
	}
	var objects []map[string]any
	if err := json.Unmarshal(raw, &objects); err == nil {
		return objects, nil
	}
	scanner := bufio.NewScanner(bytes.NewReader(raw))
	scanner.Buffer(make([]byte, 1024), 1024*1024*10)
	var result []map[string]any
	lineNo := 0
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
		result = append(result, item)
	}
	if err := scanner.Err(); err != nil {
		return nil, err
	}
	if result == nil {
		result = []map[string]any{}
	}
	return result, nil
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
