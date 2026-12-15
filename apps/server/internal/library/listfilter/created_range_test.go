package listfilter

import (
	"testing"

	"vogo/internal/library/inputerror"
)

// 日志、执行记录的时间筛选两端都包含：页面送来带时区的 RFC3339，结束时间补到那一秒的最后。格式不对时要报给人看的
// 参数错误；原样把字符串交给 SQL 时，PostgreSQL 报 invalid input syntax for type timestamptz，接口成了 500。
func TestParseInclusiveTimeRangeRejectsUnparsableBoundsBeforeTheQuery(t *testing.T) {
	for _, bounds := range [][2]string{
		{"apisweep", ""},
		{"", "2026-12-15 10:00:00"},
		{"2026-12-15T10:00:01+08:00", "2026-12-15T10:00:00+08:00"},
	} {
		if _, err := ParseInclusiveTimeRange(bounds[0], bounds[1]); err == nil {
			t.Errorf("%q 应该被拒绝", bounds)
		} else if _, ok := inputerror.Message(err); !ok {
			t.Errorf("%q 应该是给人看的参数错误，实际是 %v", bounds, err)
		}
	}
	for _, bounds := range [][2]string{
		{"", ""},
		{"2026-12-15T00:00:00.000Z", "2026-12-15T23:59:59.999999Z"},
		{"2026-12-15T10:00:00+08:00", "2026-12-15T10:00:00+08:00"},
	} {
		if _, err := ParseInclusiveTimeRange(bounds[0], bounds[1]); err != nil {
			t.Errorf("%q 应该接受：%v", bounds, err)
		}
	}
}
