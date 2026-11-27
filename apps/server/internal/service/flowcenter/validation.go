package flowcenter

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"math"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/gogf/gf/v2/errors/gcode"
	"github.com/gogf/gf/v2/errors/gerror"

	"vogo/internal/consts"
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

func invalid(message string) error {
	return gerror.NewCode(gcode.New(consts.CodeParamInvalid, "", nil), message)
}
func forbidden() error {
	return gerror.NewCode(gcode.New(consts.CodeNoPermission, "", nil), "流程不存在或无权执行此操作")
}
func conflict() error          { return invalid("流程已发生变化，请刷新后重试") }
func fingerprint(v any) string { b, _ := json.Marshal(v); return fmt.Sprintf("%x", sha256.Sum256(b)) }
func positiveIDs(values []string) ([]int64, error) {
	if len(values) > 100 {
		return nil, invalid("最多选择100个对象")
	}
	seen := map[int64]bool{}
	out := []int64{}
	for _, s := range values {
		id, e := strconv.ParseInt(s, 10, 64)
		if e != nil || id <= 0 || seen[id] {
			return nil, invalid("用户或角色标识无效或重复")
		}
		seen[id] = true
		out = append(out, id)
	}
	return out, nil
}
func validateConfig(c fm.Config) error {
	raw, _ := json.Marshal(c)
	if len(raw) > 128*1024 || len(c.Fields) > 50 || len(c.Steps) < 1 || len(c.Steps) > 50 {
		return invalid("最多50个字段和50个节点，至少一个审批节点")
	}
	fields := map[string]fm.Field{}
	steps := map[string]bool{}
	approval := false
	for _, f := range c.Fields {
		if !keyPattern.MatchString(f.Key) || strings.TrimSpace(f.Label) == "" || utf8.RuneCountInString(f.Label) > 80 {
			return invalid("表单字段名称或标识无效")
		}
		if _, ok := fields[f.Key]; ok {
			return invalid("字段标识重复")
		}
		fields[f.Key] = f
		switch f.Type {
		case "text", "textarea", "integer", "datetime", "boolean":
		case "select":
			if len(f.Options) < 1 || len(f.Options) > 50 {
				return invalid("需要1至50个选项")
			}
			seen := map[string]bool{}
			for _, o := range f.Options {
				if strings.TrimSpace(o) == "" || utf8.RuneCountInString(o) > 100 || seen[o] {
					return invalid("选项无效或重复")
				}
				seen[o] = true
			}
		default:
			return invalid("不支持的字段类型")
		}
	}
	for _, s := range c.Steps {
		if !keyPattern.MatchString(s.Key) || steps[s.Key] || strings.TrimSpace(s.Name) == "" || utf8.RuneCountInString(s.Name) > 80 {
			return invalid("节点名称或标识无效或重复")
		}
		steps[s.Key] = true
		if s.Kind != "approval" && s.Kind != "cc" {
			return invalid("不支持的节点类型")
		}
		approval = approval || s.Kind == "approval"
		if s.Mode != "all" && s.Mode != "any" {
			return invalid("请选择会签或或签")
		}
		if s.DueHours < 0 || s.DueHours > 8760 {
			return invalid("处理时限应在0至8760小时之间")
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
				return invalid("请指定处理人")
			}
		case "roles":
			if len(roles) == 0 {
				return invalid("请指定处理角色")
			}
		case "initiator":
		default:
			return invalid("不支持的处理人类型")
		}
		if p := s.Condition; p != nil {
			f, ok := fields[p.Field]
			if !ok {
				return invalid("条件字段不存在")
			}
			switch p.Operator {
			case "eq", "neq":
			case "gt", "gte", "lt", "lte":
				if f.Type != "integer" {
					return invalid("大小比较仅支持整数")
				}
			default:
				return invalid("不支持的条件")
			}
			if f.Type == "integer" {
				if _, e := strconv.ParseInt(p.Value, 10, 64); e != nil {
					return invalid("整数比较值无效")
				}
			}
			if len(p.Value) > 500 {
				return invalid("条件值过长")
			}
		}
	}
	if !approval {
		return invalid("至少需要一个审批节点")
	}
	return nil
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
		return invalid("请填写申请表单")
	}
	if formDataTooLarge(data) {
		return invalid("表单内容过长")
	}
	known := map[string]bool{}
	for _, f := range c.Fields {
		known[f.Key] = true
		v, ok := data[f.Key]
		if !ok || v == nil || v == "" {
			if f.Required {
				return invalid("请填写：" + f.Label)
			}
			continue
		}
		switch f.Type {
		case "integer":
			if _, ok := integer(v); !ok {
				return invalid(f.Label + "必须是安全范围内的整数")
			}
		case "boolean":
			if _, ok := v.(bool); !ok {
				return invalid(f.Label + "必须是开关值")
			}
		default:
			s, ok := v.(string)
			if !ok || utf8.RuneCountInString(s) > 4000 {
				return invalid(f.Label + "格式无效或过长")
			}
			if f.Type == "datetime" {
				if _, e := time.Parse(time.RFC3339, s); e != nil {
					return invalid(f.Label + "需要包含时区的完整日期时间")
				}
			}
			if f.Type == "select" {
				found := false
				for _, o := range f.Options {
					found = found || o == s
				}
				if !found {
					return invalid(f.Label + "选项无效")
				}
			}
		}
	}
	for k := range data {
		if !known[k] {
			return invalid("表单包含未定义字段")
		}
	}
	return nil
}
func matches(p *fm.Condition, data map[string]any) bool {
	if p == nil {
		return true
	}
	v, ok := data[p.Field]
	if !ok || v == nil {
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
func defaultRuntime() fm.Runtime {
	return fm.Runtime{Enabled: true, MaxActive: 50, DefaultDueHours: 24, ReminderMinutes: 240, HistoryDays: 180, TimeoutEnabled: true}
}
