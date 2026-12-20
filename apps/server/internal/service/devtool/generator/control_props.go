package generator

import (
	"math"
	"math/big"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"vogo/internal/consts"
)

const (
	MaxUploadCount = 20
	MaxRowsOrStars = 100
)

func (col GenColumn) DefaultProps() map[string]any {
	props := map[string]any{}
	kind, _, scale := col.Storage()
	switch col.FormMode {
	case consts.FormModeInputDecimal:
		props["precision"] = scale
	case consts.FormModeInputTextarea:
		props["rows"] = 4
	case consts.FormModeRate:
		props["count"] = 5
	case consts.FormModeUploadImages, consts.FormModeUploadFiles:
		props["limit"] = 5
	case consts.FormModeSwitch:
		if kind == "boolean" {
			props["checked-value"], props["unchecked-value"] = true, false
		}
	}
	return props
}

var (
	acceptPattern = regexp.MustCompile(`^(?:\.[a-zA-Z0-9_.+-]+|[a-zA-Z0-9.+-]+/(?:[a-zA-Z0-9.+-]+|\*))(?:,\s*(?:\.[a-zA-Z0-9_.+-]+|[a-zA-Z0-9.+-]+/(?:[a-zA-Z0-9.+-]+|\*)))*$`)
	decimalBound  = regexp.MustCompile(`^-?(?:0|[1-9][0-9]*)(?:\.[0-9]+)?$`)
)

func integerProp(value any, min, max int) bool {
	switch n := value.(type) {
	case float64:
		return n == math.Trunc(n) && n >= float64(min) && n <= float64(max)
	case int:
		return n >= min && n <= max
	}
	return false
}

// bigint 和 numeric 的上下限也按字符串传递，不能先经 float64。
func (col GenColumn) bound(value any) (*big.Rat, bool) {
	kind, n, s := col.Storage()
	if kind == "bigint" || kind == "numeric" {
		text, ok := value.(string)
		if !ok || len(text) > 1002 || !decimalBound.MatchString(text) {
			return nil, false
		}
		if kind == "bigint" {
			if _, err := strconv.ParseInt(text, 10, 64); err != nil {
				return nil, false
			}
		} else {
			integer, fraction, _ := strings.Cut(strings.TrimPrefix(text, "-"), ".")
			if len(strings.TrimLeft(integer, "0")) > n-s || len(fraction) > s {
				return nil, false
			}
		}
		return new(big.Rat).SetString(text)
	}
	min, max := math.MinInt32, math.MaxInt32
	if kind == "smallint" {
		min, max = math.MinInt16, math.MaxInt16
	}
	if col.Name == "sort" {
		min = 0
	}
	if !integerProp(value, min, max) {
		return nil, false
	}
	if v, ok := value.(int); ok {
		return big.NewRat(int64(v), 1), true
	}
	return big.NewRat(int64(value.(float64)), 1), true
}

// InvalidProp 返回第一个不合法的属性名。布尔开关固定使用 true/false，整数开关需显式给出两个不同的值。
func (col GenColumn) InvalidProp() string {
	spec := Controls[col.FormMode]
	kind, _, scale := col.Storage()
	bounds := map[string]*big.Rat{}
	for key, value := range col.Props {
		if !slices.Contains(spec.Props, key) {
			return "props"
		}
		switch key {
		case "fixed":
			if value != "left" && value != "right" {
				return key
			}
		case "placeholder":
			if _, ok := value.(string); !ok {
				return key
			}
		case "disabled":
			if _, ok := value.(bool); !ok {
				return key
			}
		case "accept":
			if text, ok := value.(string); !ok || (text != "" && !acceptPattern.MatchString(text)) {
				return key
			}
		case "precision":
			if !integerProp(value, scale, scale) {
				return key
			}
		case "limit":
			if !integerProp(value, 1, MaxUploadCount) {
				return key
			}
		case "count", "rows":
			if !integerProp(value, 1, MaxRowsOrStars) {
				return key
			}
		case "checked-value", "unchecked-value":
			if kind == "boolean" {
				if value != (key == "checked-value") {
					return key
				}
			} else if _, ok := col.bound(value); !ok {
				return key
			}
		case "min", "max":
			b, ok := col.bound(value)
			if !ok {
				return key
			}
			bounds[key] = b
		}
	}
	if bounds["min"] != nil && bounds["max"] != nil && bounds["min"].Cmp(bounds["max"]) > 0 {
		return "min/max"
	}
	if col.FormMode == consts.FormModeSwitch && kind != "boolean" {
		on, ok := col.bound(col.Props["checked-value"])
		if !ok {
			return "checked-value"
		}
		off, ok := col.bound(col.Props["unchecked-value"])
		if !ok || on.Cmp(off) == 0 {
			return "unchecked-value"
		}
	}
	return ""
}
