package service

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"regexp"
	"strings"
)

type ruleCleanResult struct {
	Payload map[string]any
	Dropped bool
}

func normalizeRuleCleanErrorPolicy(policy string) string {
	switch strings.ToLower(strings.TrimSpace(policy)) {
	case "keep_raw", "stop_task":
		return strings.ToLower(strings.TrimSpace(policy))
	default:
		return "skip"
	}
}

func validateRuleCleanConfig(config map[string]any) error {
	for _, step := range ruleConfigMapSlice(config, "steps") {
		stepType := strings.ToLower(strings.TrimSpace(ruleConfigString(step, "type")))
		switch stepType {
		case "", "rename", "remove", "default", "set_field", "set_event_type", "to_string", "to_int", "to_float",
			"to_bool", "trim", "regex_replace", "parse_json", "mask", "drop_if":
		default:
			return fmt.Errorf("数据清洗步骤类型无效: %s", stepType)
		}
	}
	return nil
}

func prepareRuleIngestCleanPayload(payload map[string]any, cleanEnabled bool, config map[string]any) (ruleCleanResult, error) {
	if !cleanEnabled {
		return ruleCleanResult{Payload: payload}, nil
	}
	return applyRuleCleanPipeline(payload, config)
}

func applyRuleCleanPipeline(payload map[string]any, config map[string]any) (ruleCleanResult, error) {
	cleaned := deepCopyRulePayload(payload)
	for _, step := range ruleConfigMapSlice(config, "steps") {
		stepType := strings.ToLower(strings.TrimSpace(ruleConfigString(step, "type")))
		switch stepType {
		case "", "noop":
			continue
		case "rename":
			if value, ok := ruleCleanGet(cleaned, ruleConfigString(step, "from")); ok {
				ruleCleanSet(cleaned, ruleConfigString(step, "to"), value)
				ruleCleanDelete(cleaned, ruleConfigString(step, "from"))
			}
		case "remove":
			ruleCleanDelete(cleaned, ruleCleanField(step))
		case "default":
			field := ruleCleanField(step)
			if _, ok := ruleCleanGet(cleaned, field); !ok {
				ruleCleanSet(cleaned, field, step["value"])
			}
		case "set_field":
			ruleCleanSet(cleaned, ruleCleanField(step), step["value"])
		case "set_event_type":
			eventType := strings.TrimSpace(ruleConfigString(step, "value"))
			if eventType == "" {
				eventType = strings.TrimSpace(ruleConfigString(step, "eventType"))
			}
			if eventType != "" {
				cleaned["eventType"] = eventType
			}
		case "to_string":
			ruleCleanTransform(cleaned, ruleCleanField(step), func(value any) any { return fmt.Sprint(value) })
		case "to_int":
			ruleCleanTransform(cleaned, ruleCleanField(step), func(value any) any { return toInt64(value) })
		case "to_float":
			ruleCleanTransform(cleaned, ruleCleanField(step), func(value any) any { return toFloat64(value) })
		case "to_bool":
			ruleCleanTransform(cleaned, ruleCleanField(step), func(value any) any { return toBool(value) })
		case "trim":
			ruleCleanTransform(cleaned, ruleCleanField(step), func(value any) any { return strings.TrimSpace(fmt.Sprint(value)) })
		case "regex_replace":
			if err := ruleCleanRegexReplace(cleaned, step); err != nil {
				return ruleCleanResult{}, err
			}
		case "parse_json":
			if err := ruleCleanParseJSON(cleaned, ruleCleanField(step)); err != nil {
				return ruleCleanResult{}, err
			}
		case "mask":
			ruleCleanMask(cleaned, step)
		case "drop_if":
			dropped, err := ruleCleanDropIf(cleaned, ruleConfigString(step, "condition"))
			if err != nil {
				return ruleCleanResult{}, err
			}
			if dropped {
				return ruleCleanResult{Payload: cleaned, Dropped: true}, nil
			}
		default:
			return ruleCleanResult{}, fmt.Errorf("数据清洗步骤类型无效: %s", stepType)
		}
	}
	return ruleCleanResult{Payload: cleaned}, nil
}

func ruleCleanField(step map[string]any) string {
	field := strings.TrimSpace(ruleConfigString(step, "field"))
	if field == "" {
		field = strings.TrimSpace(ruleConfigString(step, "path"))
	}
	return field
}

func ruleCleanRegexReplace(payload map[string]any, step map[string]any) error {
	field := ruleCleanField(step)
	pattern := ruleConfigString(step, "pattern")
	repl := ruleConfigString(step, "replacement")
	re, err := regexp.Compile(pattern)
	if err != nil {
		return err
	}
	ruleCleanTransform(payload, field, func(value any) any {
		return re.ReplaceAllString(fmt.Sprint(value), repl)
	})
	return nil
}

func ruleCleanParseJSON(payload map[string]any, field string) error {
	value, ok := ruleCleanGet(payload, field)
	if !ok {
		return nil
	}
	text := strings.TrimSpace(fmt.Sprint(value))
	if text == "" {
		return nil
	}
	var parsed any
	if err := json.Unmarshal([]byte(text), &parsed); err != nil {
		return err
	}
	ruleCleanSet(payload, field, parsed)
	return nil
}

func ruleCleanMask(payload map[string]any, step map[string]any) {
	field := ruleCleanField(step)
	mode := strings.ToLower(strings.TrimSpace(ruleConfigString(step, "mode")))
	ruleCleanTransform(payload, field, func(value any) any {
		if mode == "hash" {
			sum := sha256.Sum256([]byte(fmt.Sprint(value)))
			return hex.EncodeToString(sum[:])
		}
		replacement := ruleConfigString(step, "replacement")
		if replacement == "" {
			replacement = "***"
		}
		return replacement
	})
}

func ruleCleanDropIf(payload map[string]any, condition string) (bool, error) {
	condition = strings.TrimSpace(condition)
	if condition == "" {
		return false, nil
	}
	vars := copyRulePayload(payload)
	vars["payload"] = payload
	vars["data"] = payload
	return evaluateRuleExpression(condition, vars)
}

func ruleCleanTransform(payload map[string]any, field string, transform func(any) any) {
	if field == "" {
		return
	}
	if value, ok := ruleCleanGet(payload, field); ok {
		ruleCleanSet(payload, field, transform(value))
	}
}

func ruleCleanGet(payload map[string]any, path string) (any, bool) {
	parts := ruleCleanPath(path)
	if len(parts) == 0 {
		return nil, false
	}
	current := any(payload)
	for _, part := range parts {
		obj, ok := current.(map[string]any)
		if !ok {
			return nil, false
		}
		current, ok = obj[part]
		if !ok {
			return nil, false
		}
	}
	return current, true
}

func ruleCleanSet(payload map[string]any, path string, value any) {
	parts := ruleCleanPath(path)
	if len(parts) == 0 {
		return
	}
	current := payload
	for _, part := range parts[:len(parts)-1] {
		next, ok := current[part].(map[string]any)
		if !ok {
			next = map[string]any{}
			current[part] = next
		}
		current = next
	}
	current[parts[len(parts)-1]] = value
}

func ruleCleanDelete(payload map[string]any, path string) {
	parts := ruleCleanPath(path)
	if len(parts) == 0 {
		return
	}
	current := payload
	for _, part := range parts[:len(parts)-1] {
		next, ok := current[part].(map[string]any)
		if !ok {
			return
		}
		current = next
	}
	delete(current, parts[len(parts)-1])
}

func ruleCleanPath(path string) []string {
	rawParts := strings.Split(strings.TrimSpace(path), ".")
	parts := make([]string, 0, len(rawParts))
	for _, part := range rawParts {
		part = strings.TrimSpace(part)
		if part != "" {
			parts = append(parts, part)
		}
	}
	return parts
}

func deepCopyRulePayload(payload map[string]any) map[string]any {
	raw, err := json.Marshal(payload)
	if err != nil {
		return copyRulePayload(payload)
	}
	var copied map[string]any
	if err := json.Unmarshal(raw, &copied); err != nil {
		return copyRulePayload(payload)
	}
	return copied
}

func ruleConfigMapSlice(config map[string]any, key string) []map[string]any {
	value := config[key]
	values, ok := value.([]any)
	if !ok {
		if typed, ok := value.([]map[string]any); ok {
			return typed
		}
		return nil
	}
	result := make([]map[string]any, 0, len(values))
	for _, item := range values {
		if typed, ok := item.(map[string]any); ok {
			result = append(result, typed)
		}
	}
	return result
}

func ruleConfigMap(config map[string]any, key string) map[string]any {
	value, ok := config[key]
	if !ok || value == nil {
		return map[string]any{}
	}
	if typed, ok := value.(map[string]any); ok {
		return typed
	}
	return map[string]any{}
}
