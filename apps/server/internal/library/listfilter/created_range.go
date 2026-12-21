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
	start, end, err := parseTimeBounds(from, to)
	if err != nil {
		return ListCreatedRange{}, err
	}
	if start != nil && end != nil && !end.After(*start) {
		return ListCreatedRange{}, inputerror.New(consts.CodeParamInvalid, "list_filter.time_range_invalid")
	}
	return ListCreatedRange{from: start, to: end}, nil
}

// InclusiveTimeRange 是两端都包含的时间范围：日志、执行记录这类页面把结束时间补到那一秒的最后（.999999），
// 按小于等于查。
type InclusiveTimeRange struct{ from, to *time.Time }

// ParseInclusiveTimeRange 解析带时区的 RFC3339 时间；格式不对报给人看的参数错误，不让原样的字符串进 SQL。
func ParseInclusiveTimeRange(from, to string) (InclusiveTimeRange, error) {
	start, end, err := parseTimeBounds(from, to)
	if err != nil {
		return InclusiveTimeRange{}, err
	}
	if start != nil && end != nil && end.Before(*start) {
		return InclusiveTimeRange{}, inputerror.New(consts.CodeParamInvalid, "list_filter.time_range_invalid")
	}
	return InclusiveTimeRange{from: start, to: end}, nil
}

func (r InclusiveTimeRange) Apply(query *gdb.Model, column string) *gdb.Model {
	if r.from != nil {
		query = query.WhereGTE(column, *r.from)
	}
	if r.to != nil {
		query = query.WhereLTE(column, *r.to)
	}
	return query
}

// parseTimeBounds 解析范围的两端，空的一端不限。
func parseTimeBounds(from, to string) (start, end *time.Time, err error) {
	for _, bound := range []struct {
		value  string
		target **time.Time
	}{{from, &start}, {to, &end}} {
		if strings.TrimSpace(bound.value) == "" {
			continue
		}
		parsed, parseErr := time.Parse(time.RFC3339Nano, strings.TrimSpace(bound.value))
		if parseErr != nil {
			return nil, nil, inputerror.New(consts.CodeParamInvalid, "list_filter.time_invalid")
		}
		*bound.target = &parsed
	}
	return start, end, nil
}

// UTC 用于存储 UTC 墙钟时间的 timestamp without time zone 列。
// PostgreSQL 比较这种列时会忽略参数的时区偏移，因此先把两个边界换算到 UTC。
func (r ListCreatedRange) UTC() ListCreatedRange {
	if r.from != nil {
		start := r.from.UTC()
		r.from = &start
	}
	if r.to != nil {
		end := r.to.UTC()
		r.to = &end
	}
	return r
}

// HasStart 表示有时间下限（只看某个时间之后的）。
func (r ListCreatedRange) HasStart() bool {
	return r.from != nil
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
