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
	if err := validateRuleFilterConfig(ruleConfigMap(config, "filter")); err != nil {
		return err
	}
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
	filterMatched, err := ruleFilterMatches(payload, ruleConfigMap(config, "filter"))
	if err != nil {
		return ruleCleanResult{}, err
	}
	if !filterMatched {
		return ruleCleanResult{Payload: payload, Dropped: true}, nil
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

func validateRuleFilterConfig(filter map[string]any) error {
	if len(filter) == 0 {
		return nil
	}
	for _, condition := range ruleConfigMapSlice(filter, "conditions") {
		if err := validateRuleFilterCondition(condition); err != nil {
			return err
		}
	}
	for _, group := range ruleConfigMapSlice(filter, "groups") {
		if err := validateRuleFilterConfig(group); err != nil {
			return err
		}
	}
	return nil
}

func validateRuleFilterCondition(condition map[string]any) error {
	operator := normalizeRuleFilterOperator(ruleConfigString(condition, "operator"))
	switch operator {
	case "eq", "ne", "contains", "not_contains", "matches", "empty", "not_empty",
		"gt", "gte", "lt", "lte", "between", "in", "not_in":
		return nil
	default:
		return fmt.Errorf("数据过滤操作符无效: %s", operator)
	}
}

func ruleFilterMatches(payload map[string]any, filter map[string]any) (bool, error) {
	if len(filter) == 0 || !ruleConfigBool(filter, "enabled") {
		return true, nil
	}
	results := make([]bool, 0)
	for _, condition := range ruleConfigMapSlice(filter, "conditions") {
		matched, err := ruleFilterConditionMatches(payload, condition)
		if err != nil {
			return false, err
		}
		results = append(results, matched)
	}
	for _, group := range ruleConfigMapSlice(filter, "groups") {
		matched, err := ruleFilterGroupMatches(payload, group)
		if err != nil {
			return false, err
		}
		results = append(results, matched)
	}
	if len(results) == 0 {
		return true, nil
	}
	return combineRuleFilterResults(ruleConfigString(filter, "logic"), results), nil
}

func ruleFilterGroupMatches(payload map[string]any, group map[string]any) (bool, error) {
	results := make([]bool, 0)
	for _, condition := range ruleConfigMapSlice(group, "conditions") {
		matched, err := ruleFilterConditionMatches(payload, condition)
		if err != nil {
			return false, err
		}
		results = append(results, matched)
	}
	for _, child := range ruleConfigMapSlice(group, "groups") {
		matched, err := ruleFilterGroupMatches(payload, child)
		if err != nil {
			return false, err
		}
		results = append(results, matched)
	}
	if len(results) == 0 {
		return true, nil
	}
	return combineRuleFilterResults(ruleConfigString(group, "logic"), results), nil
}

func ruleFilterConditionMatches(payload map[string]any, condition map[string]any) (bool, error) {
	field := strings.TrimSpace(ruleConfigString(condition, "field"))
	operator := normalizeRuleFilterOperator(ruleConfigString(condition, "operator"))
	actual, exists := ruleCleanGet(payload, field)
	expected := condition["value"]

	switch operator {
	case "empty":
		return !exists || ruleFilterValueEmpty(actual), nil
	case "not_empty":
		return exists && !ruleFilterValueEmpty(actual), nil
	}
	if !exists {
		return false, nil
	}
	switch operator {
	case "eq":
		return ruleFilterEqual(actual, expected), nil
	case "ne":
		return !ruleFilterEqual(actual, expected), nil
	case "contains":
		return strings.Contains(fmt.Sprint(actual), fmt.Sprint(expected)), nil
	case "not_contains":
		return !strings.Contains(fmt.Sprint(actual), fmt.Sprint(expected)), nil
	case "matches":
		return regexp.MatchString(fmt.Sprint(expected), fmt.Sprint(actual))
	case "gt":
		return toFloat64(actual) > toFloat64(expected), nil
	case "gte":
		return toFloat64(actual) >= toFloat64(expected), nil
	case "lt":
		return toFloat64(actual) < toFloat64(expected), nil
	case "lte":
		return toFloat64(actual) <= toFloat64(expected), nil
	case "between":
		minValue, maxValue := ruleFilterBetweenValues(condition)
		return toFloat64(actual) >= toFloat64(minValue) && toFloat64(actual) <= toFloat64(maxValue), nil
	case "in":
		return ruleFilterIn(actual, expected), nil
	case "not_in":
		return !ruleFilterIn(actual, expected), nil
	default:
		return false, fmt.Errorf("数据过滤操作符无效: %s", operator)
	}
}

func combineRuleFilterResults(logic string, results []bool) bool {
	if strings.EqualFold(strings.TrimSpace(logic), "or") {
		for _, result := range results {
			if result {
				return true
			}
		}
		return false
	}
	for _, result := range results {
		if !result {
			return false
		}
	}
	return true
}

func normalizeRuleFilterOperator(operator string) string {
	operator = strings.TrimSpace(operator)
	operator = strings.ReplaceAll(operator, "-", "_")
	switch operator {
	case "notContains":
		return "not_contains"
	case "notEmpty":
		return "not_empty"
	case "notIn":
		return "not_in"
	default:
		return strings.ToLower(operator)
	}
}

func ruleFilterValueEmpty(value any) bool {
	if value == nil {
		return true
	}
	switch typed := value.(type) {
	case string:
		return strings.TrimSpace(typed) == ""
	case []any:
		return len(typed) == 0
	case map[string]any:
		return len(typed) == 0
	default:
		return fmt.Sprint(value) == ""
	}
}

func ruleFilterEqual(actual, expected any) bool {
	if _, ok := actual.(float64); ok {
		return toFloat64(actual) == toFloat64(expected)
	}
	return fmt.Sprint(actual) == fmt.Sprint(expected)
}

func ruleFilterBetweenValues(condition map[string]any) (any, any) {
	values := ruleFilterValueSlice(condition["value"])
	if len(values) >= 2 {
		return values[0], values[1]
	}
	return condition["min"], condition["max"]
}

func ruleFilterIn(actual, expected any) bool {
	for _, item := range ruleFilterValueSlice(expected) {
		if ruleFilterEqual(actual, item) {
			return true
		}
	}
	return false
}

func ruleFilterValueSlice(value any) []any {
	switch typed := value.(type) {
	case []any:
		return typed
	case []string:
		items := make([]any, 0, len(typed))
		for _, item := range typed {
			items = append(items, item)
		}
		return items
	default:
		raw := strings.TrimSpace(fmt.Sprint(value))
		if raw == "" {
			return nil
		}
		parts := strings.Split(raw, ",")
		items := make([]any, 0, len(parts))
		for _, part := range parts {
			if part = strings.TrimSpace(part); part != "" {
				items = append(items, part)
			}
		}
		return items
	}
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
