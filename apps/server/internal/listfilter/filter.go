// Package listfilter validates optional list predicates against a server-owned schema.
// It only adds AND predicates: tenant, soft-delete and data-scope restrictions stay
// on the original model, shared by both count and page queries.
package listfilter

import (
	"bytes"
	"encoding/json"
	"io"
	"math/big"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/errors/gcode"
	"github.com/gogf/gf/v2/errors/gerror"

	"vogo/internal/consts"
)

type Kind string

const (
	Text      Kind = "text"
	Exact     Kind = "exact"
	ID        Kind = "id"
	Integer   Kind = "integer"
	Decimal   Kind = "decimal"
	Enum      Kind = "enum"
	Boolean   Kind = "boolean"
	Timestamp Kind = "timestamp"
	Date      Kind = "date"
)

type Rule struct {
	Column      string
	Kind        Kind
	Choices     []string
	Permissions []string
	Apply       func(*gdb.Model, any) *gdb.Model
}
type Schema map[string]Rule
type predicate struct {
	rule     Rule
	value    any
	operator string
}
type Filter []predicate

var decimalPattern = regexp.MustCompile(`^[+-]?([0-9]+(\.[0-9]*)?|\.[0-9]+)$`)

func invalid() error {
	return gerror.NewCode(gcode.New(consts.CodeParamInvalid, "", nil), "筛选字段或条件格式无效")
}

// Compile never accepts client-supplied column names, SQL or operators.
func Compile(raw string, schema Schema, canView func(string) bool) (Filter, error) {
	if strings.TrimSpace(raw) == "" {
		return nil, nil
	}
	if len(raw) > 8192 {
		return nil, invalid()
	}
	var values map[string]json.RawMessage
	decoder := json.NewDecoder(strings.NewReader(raw))
	if err := decoder.Decode(&values); err != nil || values == nil || len(values) > 64 {
		return nil, invalid()
	}
	if decoder.Decode(new(any)) != io.EOF {
		return nil, invalid()
	}
	keys := make([]string, 0, len(values))
	for key := range values {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	result := Filter{}
	for _, key := range keys {
		rule, ok := schema[key]
		if !ok {
			return nil, invalid()
		}
		for _, permission := range rule.Permissions {
			if canView == nil || !canView(permission) {
				return nil, gerror.NewCode(gcode.New(consts.CodeNoPermission, "", nil), "当前角色无权按此字段筛选")
			}
		}
		if rule.Kind == Integer || rule.Kind == Decimal || rule.Kind == Timestamp || rule.Kind == Date {
			bounds, err := compileRange(values[key], rule)
			if err != nil {
				return nil, err
			}
			result = append(result, bounds...)
			continue
		}
		value, err := scalar(values[key])
		if err != nil || value == "" || len([]rune(value)) > 200 {
			return nil, invalid()
		}
		var parsed any = value
		switch rule.Kind {
		case ID:
			id, err := strconv.ParseInt(value, 10, 64)
			if err != nil || id < 0 {
				return nil, invalid()
			}
			parsed = id
		case Boolean:
			if value != "true" && value != "false" {
				return nil, invalid()
			}
			parsed = value == "true"
		case Enum:
			found := false
			for _, choice := range rule.Choices {
				if value == choice {
					found = true
					break
				}
			}
			if !found {
				return nil, invalid()
			}
		case Text, Exact:
		default:
			return nil, invalid()
		}
		result = append(result, predicate{rule: rule, value: parsed, operator: "="})
	}
	return result, nil
}

func scalar(raw json.RawMessage) (string, error) {
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.UseNumber()
	var value any
	if err := decoder.Decode(&value); err != nil {
		return "", invalid()
	}
	switch v := value.(type) {
	case string:
		return strings.TrimSpace(v), nil
	case json.Number:
		return string(v), nil
	case bool:
		return strconv.FormatBool(v), nil
	default:
		return "", invalid()
	}
}

func compileRange(raw json.RawMessage, rule Rule) (Filter, error) {
	var bounds map[string]json.RawMessage
	if err := json.Unmarshal(raw, &bounds); err != nil || len(bounds) == 0 || len(bounds) > 2 {
		return nil, invalid()
	}
	lower, upper := "min", "max"
	if rule.Kind == Timestamp || rule.Kind == Date {
		lower, upper = "from", "to"
	}
	result := Filter{}
	var numbers [2]*big.Rat
	var times [2]*time.Time
	for key := range bounds {
		if key != lower && key != upper {
			return nil, invalid()
		}
	}
	for i, key := range []string{lower, upper} {
		rawValue, ok := bounds[key]
		if !ok {
			continue
		}
		value, err := scalar(rawValue)
		if err != nil || len(value) > 64 || value == "" {
			return nil, invalid()
		}
		var parsed any
		operator := ">="
		if i == 1 {
			operator = "<="
		}
		switch rule.Kind {
		case Timestamp, Date:
			format := time.RFC3339Nano
			if rule.Kind == Date {
				format = "2006-01-02"
			}
			timestamp, err := time.Parse(format, value)
			if err != nil {
				return nil, invalid()
			}
			times[i] = &timestamp
			parsed = timestamp
			if rule.Kind == Date {
				parsed = value
			}
			if i == 1 {
				operator = "<"
			}
		case Integer:
			number, err := strconv.ParseInt(value, 10, 64)
			if err != nil {
				return nil, invalid()
			}
			numbers[i] = new(big.Rat).SetInt64(number)
			parsed = number
		case Decimal:
			// Decimal text is bound as text; never round money or IDs through float64.
			if !decimalPattern.MatchString(value) {
				return nil, invalid()
			}
			number, ok := new(big.Rat).SetString(value)
			if !ok {
				return nil, invalid()
			}
			numbers[i] = number
			parsed = value
		}
		result = append(result, predicate{rule: rule, value: parsed, operator: operator})
	}
	if numbers[0] != nil && numbers[1] != nil && numbers[0].Cmp(numbers[1]) > 0 {
		return nil, invalid()
	}
	if times[0] != nil && times[1] != nil && !times[1].After(*times[0]) {
		return nil, invalid()
	}
	return result, nil
}

func (f Filter) Apply(query *gdb.Model) *gdb.Model {
	for _, condition := range f {
		rule := condition.rule
		if rule.Apply != nil {
			query = rule.Apply(query, condition.value)
			continue
		}
		if rule.Kind == Text {
			value := strings.NewReplacer(`\`, `\\`, "%", `\%`, "_", `\_`).Replace(condition.value.(string))
			query = query.Where(rule.Column+" ILIKE ?", "%"+value+"%")
			continue
		}
		switch condition.operator {
		case ">=":
			query = query.WhereGTE(rule.Column, condition.value)
		case "<=":
			query = query.WhereLTE(rule.Column, condition.value)
		case "<":
			query = query.WhereLT(rule.Column, condition.value)
		default:
			query = query.Where(rule.Column, condition.value)
		}
	}
	return query
}
