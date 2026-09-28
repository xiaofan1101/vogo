package listfilter

import (
	"strings"
	"time"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/errors/gcode"
	"github.com/gogf/gf/v2/errors/gerror"

	"vogo/internal/consts"
)

type ListCreatedRange struct{ from, to *time.Time }

// Offset-bearing timestamps keep date filters independent of the server timezone.
// The upper bound is exclusive; the UI advances its inclusive end second by one second.
func ParseListCreatedRange(from, to string) (ListCreatedRange, error) {
	result := ListCreatedRange{}
	for _, bound := range []struct {
		value  string
		target **time.Time
	}{{from, &result.from}, {to, &result.to}} {
		if strings.TrimSpace(bound.value) == "" {
			continue
		}
		parsed, err := time.Parse(time.RFC3339Nano, strings.TrimSpace(bound.value))
		if err != nil {
			return result, gerror.NewCode(gcode.New(consts.CodeParamInvalid, "", nil), "筛选时间格式无效")
		}
		*bound.target = &parsed
	}
	if result.from != nil && result.to != nil && !result.to.After(*result.from) {
		return result, gerror.NewCode(gcode.New(consts.CodeParamInvalid, "", nil), "筛选结束时间必须晚于开始时间")
	}
	return result, nil
}

func (r ListCreatedRange) Apply(query *gdb.Model, column string) *gdb.Model {
	if r.from != nil {
		query = query.WhereGTE(column, *r.from)
	}
	if r.to != nil {
		query = query.WhereLT(column, *r.to)
	}
	return query
}
