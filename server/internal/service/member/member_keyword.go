package member

import (
	"context"
	"strings"
	"unicode/utf8"

	"github.com/gogf/gf/v2/database/gdb"

	"vogo/internal/library/fieldpolicy"
	"vogo/internal/library/pgmodel"
	systemaccess "vogo/internal/service/system/access"
)

// 六列均为 NOT NULL。分隔符不在搜索词中时，字面量不可能横跨两个字段。
// 表达式及周分组与 idx_tenant_member_keyword_week 一致。
const memberKeywordSQL = `(m.user_id || chr(31) || m.username || chr(31) || m.nickname || chr(31) ||
	m.real_name || chr(31) || m.phone || chr(31) || m.email ILIKE ?)`

type memberKeyword struct {
	pattern  string
	columns  []string
	combined bool
}

func prepareMemberKeyword(ctx context.Context, tx gdb.TX, scoped *gdb.Model, permissions systemaccess.FieldPermissionSet, raw string, withTotal bool) (memberKeyword, error) {
	if raw == "" {
		return memberKeyword{}, nil
	}
	keyword := strings.TrimSpace(raw)
	search := memberKeyword{pattern: pgmodel.LikeContains(keyword)}
	fields := [...]struct{ column, permission string }{
		{"user_id", ""}, {"username", ""}, {"nickname", ""},
		{"real_name", "realName"}, {"phone", "phone"}, {"email", "email"},
	}
	for _, field := range fields {
		if field.permission != "" && !permissions.CanView("member:tenant-member", field.permission) {
			continue
		}
		if fieldpolicy.KeywordColumnVisible(ctx, field.column) {
			search.columns = append(search.columns, "m."+field.column)
		}
	}
	// 权限不全时只访问可见列。导出逐批沿游标走，避免每批重新探测。
	if !withTotal || len(search.columns) != len(fields) || strings.ContainsRune(keyword, '\x1f') || utf8.RuneCountInString(keyword) < 3 {
		return search, nil
	}

	// 高频词的 GIN 位图可能包含数百万行。先在相同权限和筛选范围内看至多 256 条，
	// 命中至少 1/8 时沿原有排序索引取满即停。此探测只选择执行方式，不参与总数或分页。
	const sampleSize = 256
	sample := scoped.Clone().Fields(strings.Join(search.columns, ",")).Order("m.created_at DESC, m.id DESC").Limit(sampleSize)
	hits, err := tx.Model("(?) AS m", sample).Ctx(ctx).Unscoped().Where(memberKeywordSQL, search.pattern).Count()
	if err != nil {
		return memberKeyword{}, err
	}
	search.combined = hits < sampleSize/8
	return search, nil
}

func (s memberKeyword) apply(query *gdb.Model) *gdb.Model {
	if s.pattern == "" {
		return query
	}
	if len(s.columns) == 0 {
		return query.Where("1 = 0")
	}
	if s.combined {
		return query.Where(memberKeywordSQL, s.pattern)
	}
	clauses := make([]string, len(s.columns))
	args := make([]any, len(s.columns))
	for i, column := range s.columns {
		clauses[i], args[i] = column+" ILIKE ?", s.pattern
	}
	return query.Where("("+strings.Join(clauses, " OR ")+")", args...)
}

// 默认排序按创建时间倒序（创建时间不允许为空）。以筛选范围中最新的记录为准，
// 逐一匹配它所在的 UTC 周及前三周，让 GIN 直接定位各周。这几周的记录是排序的前缀。
const memberKeywordRecent = `date_trunc('week', m.created_at AT TIME ZONE 'UTC')
	= ANY (ARRAY(
		SELECT date_trunc('week', latest.created_at AT TIME ZONE 'UTC') - n * interval '1 week'
		FROM (?) AS latest CROSS JOIN generate_series(0, 3) AS n
	))`

// 只有前缀能取满请求页时才采用它，否则在同一快照内从完整范围取整页。
const memberKeywordPage = `(
	WITH recent AS MATERIALIZED (?)
	SELECT id FROM recent WHERE (SELECT count(*) FROM recent) = ?
	UNION ALL (?)
) AS matched`

func memberKeywordPageIDs(ctx context.Context, tx gdb.TX, scoped, query *gdb.Model, order string, page, size int) *gdb.Model {
	latest := scoped.Clone().Fields("m.created_at").Order(order).Limit(1)
	keys := query.Clone().Fields("m.id").Order(order).Page(page, size)
	recent := keys.Clone().Where(memberKeywordRecent, latest)
	all := keys.Where("(SELECT count(*) FROM recent) < ?", size)
	return tx.Model(memberKeywordPage, recent, size, all).Ctx(ctx).Unscoped().Fields("matched.id")
}
