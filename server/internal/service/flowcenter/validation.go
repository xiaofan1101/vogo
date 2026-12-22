package flowcenter

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"math"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"vogo/internal/consts"
	"vogo/internal/library/i18n"
	"vogo/internal/library/inputerror"
	fm "vogo/internal/model/flowcenter"
)

var keyPattern = regexp.MustCompile(`^[a-zA-Z][a-zA-Z0-9_.-]{0,79}$`)
var requestPattern = regexp.MustCompile(`^[a-zA-Z0-9_-]{8,80}$`)

// maxFormDataBytes 是申请表单序列化后的字节上限，与流程草稿配置的容量上限一致。
const maxFormDataBytes = 128 * 1024

// formDataTooLarge 按序列化后的字节数判断申请表单是否超过上限。
func formDataTooLarge(data map[string]any) bool {
	raw, _ := json.Marshal(data)
	return len(raw) > maxFormDataBytes
}

// invalid 创建流程中心的输入报错；key 是翻译表里的编码（flow.*）。
func invalid(key string, params ...i18n.Params) error {
	return inputerror.Invalid(key, params...)
}
func forbidden() error {
	return inputerror.New(consts.CodeNoPermission, "flow.not_found_or_forbidden")
}
func conflict() error          { return invalid("flow.changed") }
func fingerprint(v any) string { b, _ := json.Marshal(v); return fmt.Sprintf("%x", sha256.Sum256(b)) }
func positiveIDs(values []string) ([]int64, error) {
	if len(values) > 100 {
		return nil, invalid("flow.too_many_targets")
	}
	seen := map[int64]bool{}
	out := []int64{}
	for _, s := range values {
		id, e := strconv.ParseInt(s, 10, 64)
		if e != nil || id <= 0 || seen[id] {
			return nil, invalid("flow.target_ids_invalid")
		}
		seen[id] = true
		out = append(out, id)
	}
	return out, nil
}
func validateConfig(c fm.Config) error {
	raw, _ := json.Marshal(c)
	if len(raw) > 128*1024 || len(c.Fields) > 50 || len(c.Steps) < 1 || len(c.Steps) > 50 {
		return invalid("flow.config_size_invalid")
	}
	fields := map[string]fm.Field{}
	steps := map[string]bool{}
	approval := false
	for _, f := range c.Fields {
		if !keyPattern.MatchString(f.Key) || strings.TrimSpace(f.Label) == "" || utf8.RuneCountInString(f.Label) > 80 {
			return invalid("flow.field_invalid")
		}
		if _, ok := fields[f.Key]; ok {
			return invalid("flow.field_key_duplicate")
		}
		fields[f.Key] = f
		switch f.Type {
		case "text", "textarea", "integer", "datetime", "boolean":
		case "select":
			if len(f.Options) < 1 || len(f.Options) > 50 {
				return invalid("flow.options_count_invalid")
			}
			seen := map[string]bool{}
			for _, o := range f.Options {
				if strings.TrimSpace(o) == "" || utf8.RuneCountInString(o) > 100 || seen[o] {
					return invalid("flow.option_invalid")
				}
				seen[o] = true
			}
		default:
			return invalid("flow.field_type_unsupported")
		}
	}
	for _, s := range c.Steps {
		if !keyPattern.MatchString(s.Key) || steps[s.Key] || strings.TrimSpace(s.Name) == "" || utf8.RuneCountInString(s.Name) > 80 {
			return invalid("flow.step_invalid")
		}
		steps[s.Key] = true
		if s.Kind != "approval" && s.Kind != "cc" {
			return invalid("flow.step_kind_unsupported")
		}
		approval = approval || s.Kind == "approval"
		if s.Mode != "all" && s.Mode != "any" {
			return invalid("flow.step_mode_required")
		}
		if s.DueHours < 0 || s.DueHours > 8760 {
			return invalid("flow.due_hours_invalid")
		}
		users, e := positiveIDs(s.UserIDs)
		if e != nil {
			return e
		}
		roles, e := positiveIDs(s.RoleIDs)
		if e != nil {
			return e
		}
		switch s.AssigneeType {
		case "users":
			if len(users) == 0 {
				return invalid("flow.assignee_users_required")
			}
		case "roles":
			if len(roles) == 0 {
				return invalid("flow.assignee_roles_required")
			}
		case "initiator":
			// 发起人不能审批自己的申请：「发起人」只能用在抄送节点（把结果抄送给发起人）。
			if s.Kind == "approval" {
				return invalid("flow.initiator_cannot_approve")
			}
		case "deptLeader":
		default:
			return invalid("flow.assignee_type_unsupported")
		}
		if p := s.Condition; p != nil {
			f, ok := fields[p.Field]
			if !ok {
				return invalid("flow.condition_field_missing")
			}
			// 日期时间按文字比较对不上：同一时刻换个时区写出来就不一样，节点会一直被跳过。
			if f.Type == "datetime" {
				return invalid("flow.condition_datetime_unsupported", i18n.Params{"step": s.Name, "field": f.Label})
			}
			switch p.Operator {
			case "eq", "neq":
			case "gt", "gte", "lt", "lte":
				if f.Type != "integer" {
					return invalid("flow.condition_compare_integer_only")
				}
			default:
				return invalid("flow.condition_unsupported")
			}
			if f.Type == "integer" {
				if _, e := strconv.ParseInt(p.Value, 10, 64); e != nil {
					return invalid("flow.condition_integer_invalid")
				}
			}
			if len(p.Value) > 500 {
				return invalid("flow.condition_value_too_long")
			}
			if !canHoldValue(f, p.Value) {
				return invalid("flow.condition_value_impossible", i18n.Params{"step": s.Name, "field": f.Label})
			}
		}
	}
	if !approval {
		return invalid("flow.approval_step_required")
	}
	return nil
}

// canHoldValue 判断字段填写后可不可能等于 value。拿不可能出现的值作比较，「等于」永远不成立，节点会一直被跳过。
func canHoldValue(f fm.Field, value string) bool {
	switch f.Type {
	case "boolean":
		return value == "true" || value == "false"
	case "select":
		return slices.Contains(f.Options, value)
	}
	return !blank(value)
}

// blank 判断字段算不算没填：没有值，或文本只有空白字符。表单校验和条件判断都按它算。
func blank(v any) bool {
	if v == nil {
		return true
	}
	s, ok := v.(string)
	return ok && strings.TrimSpace(s) == ""
}
func integer(v any) (int64, bool) {
	switch n := v.(type) {
	case float64:
		return int64(n), !math.IsNaN(n) && !math.IsInf(n, 0) && math.Abs(n) <= 9007199254740991 && n == math.Trunc(n)
	case int:
		return int64(n), true
	case int64:
		return n, n >= -9007199254740991 && n <= 9007199254740991
	case json.Number:
		i, e := n.Int64()
		return i, e == nil && i >= -9007199254740991 && i <= 9007199254740991
	}
	return 0, false
}
func validateForm(c fm.Config, data map[string]any) error {
	if data == nil {
		return invalid("flow.form_required")
	}
	if formDataTooLarge(data) {
		return invalid("flow.form_too_large")
	}
	known := map[string]bool{}
	for _, f := range c.Fields {
		known[f.Key] = true
		v := data[f.Key]
		if blank(v) {
			if f.Required {
				return invalid("flow.form_field_required", i18n.Params{"field": f.Label})
			}
			continue
		}
		switch f.Type {
		case "integer":
			if _, ok := integer(v); !ok {
				return invalid("flow.form_field_integer", i18n.Params{"field": f.Label})
			}
		case "boolean":
			if _, ok := v.(bool); !ok {
				return invalid("flow.form_field_boolean", i18n.Params{"field": f.Label})
			}
		default:
			s, ok := v.(string)
			if !ok || utf8.RuneCountInString(s) > 4000 {
				return invalid("flow.form_field_invalid", i18n.Params{"field": f.Label})
			}
			if f.Type == "datetime" {
				if _, e := time.Parse(time.RFC3339, s); e != nil {
					return invalid("flow.form_field_datetime", i18n.Params{"field": f.Label})
				}
			}
			if f.Type == "select" {
				found := false
				for _, o := range f.Options {
					found = found || o == s
				}
				if !found {
					return invalid("flow.form_field_option_invalid", i18n.Params{"field": f.Label})
				}
			}
		}
	}
	for k := range data {
		if !known[k] {
			return invalid("flow.form_unknown_field")
		}
	}
	return nil
}
func matches(p *fm.Condition, data map[string]any) bool {
	if p == nil {
		return true
	}
	v := data[p.Field]
	// 文本框填过又清空时交上来的是空串，和没填一样，不能让「不等于」成立。
	if blank(v) {
		return false
	}
	a, num := integer(v)
	b, e := strconv.ParseInt(p.Value, 10, 64)
	switch p.Operator {
	case "eq":
		if num && e == nil {
			return a == b
		}
		return fmt.Sprint(v) == p.Value
	case "neq":
		if num && e == nil {
			return a != b
		}
		return fmt.Sprint(v) != p.Value
	case "gt":
		return num && e == nil && a > b
	case "gte":
		return num && e == nil && a >= b
	case "lt":
		return num && e == nil && a < b
	case "lte":
		return num && e == nil && a <= b
	}
	return false
}
func stageComplete(mode string, approved, total int) bool {
	return total > 0 && ((mode == "all" && approved == total) || (mode == "any" && approved > 0))
}
