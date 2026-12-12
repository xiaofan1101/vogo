// Package scriptspec 是 Task Agent 内置脚本的脚本说明和参数校验，Agent 和 Server 共用同一套规则：
// Agent 运行前按它校验 Server 发来的参数，Server 保存任务时按它校验 Agent 报上来的脚本说明和用户填的参数。
package scriptspec

import (
	"encoding/json"
	"fmt"
	"math"
	"regexp"
	"strconv"
	"unicode/utf8"
)

// 内置脚本的两种类型，也是任务类型。
const (
	TypePython = "python"
	TypeGo     = "go"
)

// 参数类型。
const (
	ParamString  = "string"
	ParamInteger = "integer"
	ParamNumber  = "number"
	ParamBoolean = "boolean"
)

const (
	// MaxTimeoutSeconds 是脚本说明里超时上限的最大值，与 Agent 单次执行上限（24 小时）一致。
	MaxTimeoutSeconds = 24 * 60 * 60
	// DefaultMaxStringLength 是没写 maxLength 的字符串参数的字符上限；启动命令整体还受 Agent 的单次载荷上限约束。
	DefaultMaxStringLength = 64 * 1024
	// MaxParams 是一个脚本最多声明的参数个数。
	MaxParams = 64
	// MaxDescriptionLength 是脚本和参数说明的字符上限。
	MaxDescriptionLength = 500
	// MaxEnumValues 是一个参数最多的可选值个数。
	MaxEnumValues = 64
	// MaxPatternLength 是参数格式（正则）的字符上限。
	MaxPatternLength = 512
)

var namePattern = regexp.MustCompile(`^[a-z][a-z0-9_]{0,63}$`)

// Param 是脚本说明里的一个参数。
type Param struct {
	Name        string   `json:"name"`
	Type        string   `json:"type"`
	Required    bool     `json:"required,omitempty"`
	Description string   `json:"description,omitempty"`
	MaxLength   int      `json:"maxLength,omitempty"`
	Min         *float64 `json:"min,omitempty"`
	Max         *float64 `json:"max,omitempty"`
	Enum        []string `json:"enum,omitempty"`
	Pattern     string   `json:"pattern,omitempty"`
}

// Spec 是一份脚本说明。Digest 是 Python 脚本源码的 SHA-256（十六进制）；Go 脚本随 Agent 版本走，为空。
type Spec struct {
	Type           string  `json:"type"`
	Name           string  `json:"name"`
	Description    string  `json:"description"`
	TimeoutSeconds int     `json:"timeoutSeconds,omitempty"`
	Params         []Param `json:"params"`
	Digest         string  `json:"digest,omitempty"`
}

// ValidName 判断脚本名称或参数名是否合法：小写字母开头的小写字母、数字、下划线，最长 64 个字符。
func ValidName(name string) bool {
	return namePattern.MatchString(name)
}

var digestPattern = regexp.MustCompile(`^[0-9a-f]{64}$`)

// ValidateSpec 校验一份脚本说明。
func ValidateSpec(spec Spec) error {
	if spec.Type != TypePython && spec.Type != TypeGo {
		return fmt.Errorf("script %q has unsupported type %q", spec.Name, spec.Type)
	}
	if !ValidName(spec.Name) {
		return fmt.Errorf("script name %q must be a lowercase identifier of at most 64 characters", spec.Name)
	}
	if (spec.Type == TypePython) != (spec.Digest != "") || (spec.Digest != "" && !digestPattern.MatchString(spec.Digest)) {
		return fmt.Errorf("script %q digest is invalid", spec.Name)
	}
	if utf8.RuneCountInString(spec.Description) > MaxDescriptionLength {
		return fmt.Errorf("script %q description is too long", spec.Name)
	}
	if spec.TimeoutSeconds < 0 || spec.TimeoutSeconds > MaxTimeoutSeconds {
		return fmt.Errorf("script %q timeout must be between 0 and %d seconds", spec.Name, MaxTimeoutSeconds)
	}
	if len(spec.Params) > MaxParams {
		return fmt.Errorf("script %q declares more than %d parameters", spec.Name, MaxParams)
	}
	seen := make(map[string]struct{}, len(spec.Params))
	for _, param := range spec.Params {
		if err := validateParamSpec(spec.Name, param); err != nil {
			return err
		}
		if _, exists := seen[param.Name]; exists {
			return fmt.Errorf("script %q declares parameter %q twice", spec.Name, param.Name)
		}
		seen[param.Name] = struct{}{}
	}
	return nil
}

func validateParamSpec(script string, param Param) error {
	if !ValidName(param.Name) {
		return fmt.Errorf("script %q parameter %q must be a lowercase identifier", script, param.Name)
	}
	switch param.Type {
	case ParamString, ParamInteger, ParamNumber, ParamBoolean:
	default:
		return fmt.Errorf("script %q parameter %q has unsupported type %q", script, param.Name, param.Type)
	}
	if utf8.RuneCountInString(param.Description) > MaxDescriptionLength || len(param.Enum) > MaxEnumValues ||
		utf8.RuneCountInString(param.Pattern) > MaxPatternLength {
		return fmt.Errorf("script %q parameter %q description, values or format is too long", script, param.Name)
	}
	if param.MaxLength < 0 || param.MaxLength > DefaultMaxStringLength ||
		(param.Min != nil && param.Max != nil && *param.Min > *param.Max) {
		return fmt.Errorf("script %q parameter %q limits are invalid", script, param.Name)
	}
	if param.Pattern != "" {
		if _, err := compilePattern(param.Pattern); err != nil {
			return fmt.Errorf("script %q parameter %q pattern is invalid: %w", script, param.Name, err)
		}
	}
	return nil
}

// compilePattern 把参数格式编译成整串匹配的正则。
func compilePattern(pattern string) (*regexp.Regexp, error) {
	return regexp.Compile("^(?:" + pattern + ")$")
}

// FindParam 返回脚本说明里的参数。
func (s Spec) FindParam(name string) (Param, bool) {
	for _, param := range s.Params {
		if param.Name == name {
			return param, true
		}
	}
	return Param{}, false
}

// 参数校验不通过的原因，Server 按它选提示文字。
const (
	ReasonUndeclared = "undeclared"
	ReasonRequired   = "required"
	ReasonType       = "type"
	ReasonLength     = "length"
	ReasonEnum       = "enum"
	ReasonPattern    = "pattern"
	ReasonRange      = "range"
)

// ParamError 是某个参数校验不通过：Param 是参数名，Reason 是上面的原因之一。
type ParamError struct {
	Param  string
	Reason string
}

func (e *ParamError) Error() string {
	return fmt.Sprintf("parameter %q is invalid: %s", e.Param, e.Reason)
}

// ValidateParams 按脚本说明校验参数，返回规整后的参数（整数是 int64、小数是 float64）：
// 没声明的参数、缺必填项、类型不对、超出长度或取值范围、不在可选值里、不符合格式的，都返回 *ParamError。
// params 里的数字应当是用 UseNumber 解出的 json.Number。
func ValidateParams(spec Spec, params map[string]any) (map[string]any, error) {
	for name := range params {
		if _, ok := spec.FindParam(name); !ok {
			return nil, &ParamError{Param: name, Reason: ReasonUndeclared}
		}
	}
	result := make(map[string]any, len(params))
	for _, param := range spec.Params {
		value, present := params[param.Name]
		if !present || value == nil {
			if param.Required {
				return nil, &ParamError{Param: param.Name, Reason: ReasonRequired}
			}
			continue
		}
		normalized, reason := validateValue(param, value)
		if reason != "" {
			return nil, &ParamError{Param: param.Name, Reason: reason}
		}
		result[param.Name] = normalized
	}
	return result, nil
}

// validateValue 返回规整后的值；不通过时返回原因。
func validateValue(param Param, value any) (any, string) {
	switch param.Type {
	case ParamString:
		return validateString(param, value)
	case ParamInteger:
		number, ok := value.(json.Number)
		if !ok {
			return nil, ReasonType
		}
		integer, err := strconv.ParseInt(number.String(), 10, 64)
		if err != nil {
			return nil, ReasonType
		}
		return integer, rangeReason(param, float64(integer))
	case ParamNumber:
		number, ok := value.(json.Number)
		if !ok {
			return nil, ReasonType
		}
		float, err := number.Float64()
		if err != nil || math.IsInf(float, 0) || math.IsNaN(float) {
			return nil, ReasonType
		}
		return float, rangeReason(param, float)
	case ParamBoolean:
		boolean, ok := value.(bool)
		if !ok {
			return nil, ReasonType
		}
		return boolean, ""
	default:
		return nil, ReasonType
	}
}

func validateString(param Param, value any) (any, string) {
	text, ok := value.(string)
	if !ok {
		return nil, ReasonType
	}
	limit := param.MaxLength
	if limit == 0 {
		limit = DefaultMaxStringLength
	}
	if !utf8.ValidString(text) || utf8.RuneCountInString(text) > limit {
		return nil, ReasonLength
	}
	if len(param.Enum) > 0 && !contains(param.Enum, text) {
		return nil, ReasonEnum
	}
	if param.Pattern != "" {
		pattern, err := compilePattern(param.Pattern)
		if err != nil || !pattern.MatchString(text) {
			return nil, ReasonPattern
		}
	}
	return text, ""
}

func rangeReason(param Param, value float64) string {
	if (param.Min != nil && value < *param.Min) || (param.Max != nil && value > *param.Max) {
		return ReasonRange
	}
	return ""
}

func contains(values []string, target string) bool {
	for _, value := range values {
		if value == target {
			return true
		}
	}
	return false
}
