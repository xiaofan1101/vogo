package listfilter

import (
	"strings"
	"time"

	"github.com/gogf/gf/v2/database/gdb"

	"vogo/internal/consts"
	"vogo/internal/library/inputerror"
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
			return result, inputerror.New(consts.CodeParamInvalid, "list_filter.time_invalid")
		}
		*bound.target = &parsed
	}
	if result.from != nil && result.to != nil && !result.to.After(*result.from) {
		return result, inputerror.New(consts.CodeParamInvalid, "list_filter.time_range_invalid")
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
