package main

import (
	"context"
	"database/sql"
	"fmt"
	"math/rand/v2"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/lib/pq"

	"vogo/internal/test/sqlrecord"
)

// 参数怎么换成大库里的值。
const (
	argKeep    = iota // 照用采集到的值
	argTenant         // 换成当前租户
	argPool           // 从大库这一列里随机取真实值
	argKeyword        // 关键字：按变体换成高、中、低命中的词
	argTime           // 时间：放宽到最近一周
)

const (
	poolSize     = 64
	narrowWindow = 24 * time.Hour
)

var (
	compareRe = regexp.MustCompile(`(?i)(?:"?([A-Za-z_]\w*)"?\.)?"?([A-Za-z_]\w*)"?\s*(=|>=|<=|<>|!=|>|<|NOT\s+ILIKE|ILIKE|NOT\s+LIKE|LIKE|@>|<@|&&)\s*(?:ANY\s*\(\s*)?\$(\d+)`)
	inListRe  = regexp.MustCompile(`(?i)(?:"?([A-Za-z_]\w*)"?\.)?"?([A-Za-z_]\w*)"?\s+(?:NOT\s+)?IN\s*\(((?:\s*\$\d+\s*,?)+)\)`)
	betweenRe = regexp.MustCompile(`(?i)(?:"?([A-Za-z_]\w*)"?\.)?"?([A-Za-z_]\w*)"?\s+BETWEEN\s+\$(\d+)\s+AND\s+\$(\d+)`)
	insertRe  = regexp.MustCompile(`(?is)^\s*INSERT\s+INTO\s+("?[\w.]+"?)\s*\(([^)]*)\)\s*VALUES\s*(.+?)(\s+ON\s+CONFLICT.*|\s+RETURNING.*)?$`)
	tupleRe   = regexp.MustCompile(`\(([^()]*)\)`)
	dollarRe  = regexp.MustCompile(`\$(\d+)`)
	offsetRe  = regexp.MustCompile(`(?i)\bOFFSET\s+\d+`)
)

type argPlan struct {
	kind   int
	value  any
	pool   []any
	prefix bool // 前缀匹配（'x%'）：池里是真实值的前几个字符
}

// prepared 是一种语句换好参数规则后的样子，可以按变体生成 SQL 和参数。
type prepared struct {
	shape   *sqlrecord.Shape
	sql     string
	args    []argPlan
	hasLike bool
	problem string
	// deepOffset 是 deep-page 变体跳过的行数。
	deepOffset int64
	// insertIDs 是 INSERT 里编号列的参数位置；第三层提交写入时要换成新编号。
	insertIDs []int
}

func (p *prepared) variants() []string {
	names := []string{"base"}
	if p.hasLike {
		names = append(names, "kw-rare", "kw-common")
	}
	// 「先取全部命中行」只用在 1 万条以内，没有几百万行处的页。
	if offsetRe.MatchString(p.sql) && !isMatchedKeys(p.sql) {
		names = append(names, "deep-page")
	}
	return names
}

var keywordOf = map[string]string{"base": "kwmid", "kw-rare": "kwrare", "kw-common": "kwcom", "deep-page": "kwcom", "short": "ab"}

// build 生成一个变体的 SQL 和参数；rnd 为空时取每个池的第一个值（第一层），否则随机取（第二层）。
func (p *prepared) build(variant string, rnd *rand.Rand) (string, []any) {
	statement := p.sql
	if variant == "deep-page" {
		statement = offsetRe.ReplaceAllString(statement, "OFFSET "+strconv.FormatInt(p.deepOffset, 10))
	}
	args := make([]any, len(p.args))
	for i, a := range p.args {
		switch a.kind {
		case argPool:
			pick := 0
			if rnd != nil {
				pick = rnd.IntN(len(a.pool))
			}
			args[i] = a.pool[pick]
		case argKeyword:
			args[i] = "%" + keywordOf[variant] + "%"
		default:
			args[i] = a.value
		}
	}
	return statement, args
}

type binding struct {
	table, column, op string
}

type binder struct {
	db      *sql.DB
	catalog map[string]*table
	tenant  string
	mu      sync.Mutex
	pools   map[string][]any
	sizes   map[string]int64 // 各表的行数，第一次用到时读
}

func newBinder(db *sql.DB, catalog map[string]*table, tenant string) *binder {
	return &binder{db: db, catalog: catalog, tenant: tenant, pools: map[string][]any{}}
}

// middleOffset 是翻页最慢的位置：列表翻页不限深度，从开头、末尾里近的一头开始数，最多跳过一半的行。
// 带关键字时 deep-page 用命中约一半行的词，再减半。
func (b *binder) middleOffset(ctx context.Context, statement string) (int64, error) {
	if b.sizes == nil && b.db != nil {
		sizes, err := relationSizes(ctx, b.db)
		if err != nil {
			return 0, err
		}
		b.sizes = sizes
	}
	var rows int64
	for _, name := range tablesIn(statement) {
		rows = max(rows, b.sizes[name])
	}
	if strings.Contains(strings.ToUpper(statement), "LIKE") {
		return rows / 4, nil
	}
	return rows / 2, nil
}

func (b *binder) prepare(ctx context.Context, s *sqlrecord.Shape) *prepared {
	p := &prepared{shape: s, sql: s.SQL}
	if len(s.Samples) == 0 {
		p.problem = "没有采到参数"
		return p
	}
	sample := s.Samples[0]
	if want := maxPlaceholder(s.SQL); want != len(sample) {
		p.problem = fmt.Sprintf("参数个数对不上（语句 %d 个，采到 %d 个）", want, len(sample))
		return p
	}
	var err error
	if p.deepOffset, err = b.middleOffset(ctx, s.SQL); err != nil {
		p.problem = "读不到各表的行数：" + err.Error()
		return p
	}
	bindings := bindPlaceholders(s.SQL, b.catalog)
	p.args = make([]argPlan, len(sample))
	for i, arg := range sample {
		p.args[i] = b.planArg(ctx, arg, bindings[i+1])
		if bind := bindings[i+1]; bind != nil && bind.op == "INSERT" && bind.column == "id" {
			p.insertIDs = append(p.insertIDs, i)
		}
		if p.args[i].kind == argKeyword {
			p.hasLike = true
		}
	}
	widenTimeRanges(p, bindings)
	return p
}

func (b *binder) planArg(ctx context.Context, arg sqlrecord.Arg, bind *binding) argPlan {
	plan := argPlan{kind: argKeep, value: goValue(arg)}
	if bind == nil {
		return plan
	}
	col := b.columnOf(bind)
	op := strings.ToUpper(strings.Join(strings.Fields(bind.op), " "))
	switch {
	case bind.column == "tenant_id":
		plan.kind, plan.value = argTenant, b.tenant
	case strings.HasSuffix(op, "LIKE") && arg.Kind == "str" && !strings.HasPrefix(arg.Value, "%"):
		// 前缀匹配：用大库这一列真实值的前 4 个字符
		if pool := b.pool(ctx, bind.table, bind.column); len(pool) > 0 {
			plan.kind, plan.pool, plan.prefix = argPool, prefixPool(pool), true
		}
	case strings.HasSuffix(op, "LIKE") && arg.Kind == "str":
		plan.kind = argKeyword
	case col != nil && col.TypName == "int8" && arg.Kind == "int" && isRefColumn(bind.column) && op != "SET" && !(op == "INSERT" && bind.column == "id"):
		if pool := b.pool(ctx, bind.table, bind.column); len(pool) > 0 {
			plan.kind, plan.pool = argPool, pool
		}
	case isStatusColumn(b.catalog[bind.table], bind.column):
		// 状态和枚举值多是代码里写死的（领队列、取消告警事件只碰待处理的那几行），采到的值本身就是合法取值：
		// 换成大库里的常见值（succeeded、sent）会让语句命中几百万行，测出实际不会发生的慢
	case col != nil && (op == "=" || op == "IN") && (arg.Kind == "str" || arg.Kind == "int") && !isTimeType(col):
		// 按业务键等查：从大库这一列取真实值，查得到行才像真的
		if pool := b.pool(ctx, bind.table, bind.column); len(pool) > 0 {
			plan.kind, plan.pool = argPool, pool
		}
	case col != nil && isTimeType(col) && (arg.Kind == "time" || arg.Kind == "str") && strings.ContainsAny(op, "<>"):
		if t, ok := parseTime(arg.Value); ok {
			plan.kind, plan.value = argTime, t
		}
	}
	return plan
}

func prefixPool(pool []any) []any {
	out := make([]any, 0, len(pool))
	for _, v := range pool {
		text := []rune(fmt.Sprint(v))
		out = append(out, string(text[:min(len(text), 4)])+"%")
	}
	return out
}

// isStatusColumn：列名是 status、xxx_status，或单列 CHECK 约束列出了取值（channel IN ('email','sms') 这类）。
func isStatusColumn(t *table, name string) bool {
	if name == "status" || strings.HasSuffix(name, "_status") {
		return true
	}
	return t != nil && len(t.Enums[name]) > 0
}

func isRefColumn(name string) bool {
	return name == "id" || strings.HasSuffix(name, "_id") || strings.HasSuffix(name, "_by")
}

func (b *binder) columnOf(bind *binding) *column {
	if t := b.catalog[bind.table]; t != nil {
		return t.column(bind.column)
	}
	return nil
}

// pool 从大库里取这一列的真实值（每列取一次，缓存起来）。
func (b *binder) pool(ctx context.Context, tableName, col string) []any {
	key := tableName + "." + col
	b.mu.Lock()
	defer b.mu.Unlock()
	if pool, ok := b.pools[key]; ok {
		return pool
	}
	t := b.catalog[tableName]
	if t == nil || t.column(col) == nil {
		b.pools[key] = nil
		return nil
	}
	target := "public." + pq.QuoteIdentifier(tableName)
	if t.Partitioned {
		target = pq.QuoteIdentifier(tenantSchema(b.tenant)) + "." + pq.QuoteIdentifier(tableName)
	}
	var pool []any
	notEmpty := "<> 0"
	if c := t.column(col); c != nil && isTextType(c) {
		notEmpty = "<> ''"
	}
	if t.column("deleted_at") != nil {
		notEmpty += " AND deleted_at IS NULL" // 业务查询几乎都只看未删除的行
	}
	for _, sample := range []string{" TABLESAMPLE SYSTEM (1)", ""} {
		rows, err := b.db.QueryContext(ctx, fmt.Sprintf("SELECT DISTINCT %[1]s FROM (SELECT %[1]s FROM %[2]s%[3]s WHERE %[1]s IS NOT NULL AND %[1]s %[5]s LIMIT %[4]d) x",
			pq.QuoteIdentifier(col), target, sample, poolSize*4, notEmpty))
		if err != nil {
			break
		}
		for rows.Next() && len(pool) < poolSize {
			var v any
			if rows.Scan(&v) == nil {
				if raw, ok := v.([]byte); ok {
					v = string(raw)
				}
				pool = append(pool, v)
			}
		}
		rows.Close()
		if len(pool) > 0 {
			break
		}
	}
	b.pools[key] = pool
	return pool
}

// bindPlaceholders 找出每个占位符对着哪张表的哪一列、用什么比较。
func bindPlaceholders(statement string, catalog map[string]*table) map[int]*binding {
	aliases := tablesIn(statement)
	out := map[int]*binding{}
	resolve := func(alias, col string) string {
		if alias != "" {
			return aliases[alias]
		}
		for _, name := range sortedKeys(aliases) {
			if t := catalog[aliases[name]]; t != nil && t.column(col) != nil {
				return aliases[name]
			}
		}
		return ""
	}
	setFrom, setTo := assignmentRange(statement)
	for _, m := range compareRe.FindAllStringSubmatchIndex(statement, -1) {
		alias, col, op := submatch(statement, m, 1), submatch(statement, m, 2), submatch(statement, m, 3)
		n, _ := strconv.Atoi(submatch(statement, m, 4))
		if m[0] >= setFrom && m[0] < setTo {
			op = "SET"
		}
		out[n] = &binding{table: resolve(alias, col), column: col, op: op}
	}
	for _, m := range inListRe.FindAllStringSubmatch(statement, -1) {
		for _, d := range dollarRe.FindAllStringSubmatch(m[3], -1) {
			n, _ := strconv.Atoi(d[1])
			out[n] = &binding{table: resolve(m[1], m[2]), column: m[2], op: "IN"}
		}
	}
	for _, m := range betweenRe.FindAllStringSubmatch(statement, -1) {
		lo, _ := strconv.Atoi(m[3])
		hi, _ := strconv.Atoi(m[4])
		out[lo] = &binding{table: resolve(m[1], m[2]), column: m[2], op: ">="}
		out[hi] = &binding{table: resolve(m[1], m[2]), column: m[2], op: "<="}
	}
	if m := insertRe.FindStringSubmatch(statement); m != nil {
		target := unquote(m[1])
		if i := strings.LastIndex(target, "."); i >= 0 {
			target = target[i+1:]
		}
		cols := strings.Split(m[2], ",")
		for _, tuple := range tupleRe.FindAllStringSubmatch(m[3], -1) {
			for i, part := range strings.Split(tuple[1], ",") {
				if d := dollarRe.FindStringSubmatch(part); d != nil && i < len(cols) {
					n, _ := strconv.Atoi(d[1])
					out[n] = &binding{table: target, column: strings.TrimSpace(unquote(cols[i])), op: "INSERT"}
				}
			}
		}
	}
	return out
}

var updateSetRe = regexp.MustCompile(`(?is)^\s*UPDATE\s+\S+(?:\s+(?:AS\s+)?\w+)?\s+SET\s`)

// assignmentRange 是 UPDATE 语句 SET 子句的位置：那里的占位符是要写的新值，不换成大库里已有的值。
func assignmentRange(statement string) (int, int) {
	loc := updateSetRe.FindStringIndex(statement)
	if loc == nil {
		return -1, -1
	}
	end := len(statement)
	if i := strings.Index(strings.ToUpper(statement[loc[1]:]), " WHERE "); i >= 0 {
		end = loc[1] + i
	}
	return loc[1], end
}

func submatch(s string, m []int, i int) string {
	if m[2*i] < 0 {
		return ""
	}
	return s[m[2*i]:m[2*i+1]]
}

// widenTimeRanges 把同一列上不到一天的时间范围放宽到「8 天前到 1 天前」：测试里常用一秒的窗口，页面上一般按天、按周查。
func widenTimeRanges(p *prepared, bindings map[int]*binding) {
	type bounds struct{ lo, hi []int }
	ranges := map[string]*bounds{}
	for n, bind := range bindings {
		if n-1 >= len(p.args) || p.args[n-1].kind != argTime {
			continue
		}
		key := bind.table + "." + bind.column
		if ranges[key] == nil {
			ranges[key] = &bounds{}
		}
		if strings.Contains(bind.op, ">") {
			ranges[key].lo = append(ranges[key].lo, n-1)
		} else {
			ranges[key].hi = append(ranges[key].hi, n-1)
		}
	}
	now := time.Now()
	for _, r := range ranges {
		if len(r.lo) != 1 || len(r.hi) != 1 {
			continue
		}
		lo, hi := p.args[r.lo[0]].value.(time.Time), p.args[r.hi[0]].value.(time.Time)
		if hi.Sub(lo) < narrowWindow {
			p.args[r.lo[0]].value, p.args[r.hi[0]].value = now.Add(-8*24*time.Hour), now.Add(-24*time.Hour)
		}
	}
}

func maxPlaceholder(statement string) int {
	most := 0
	for _, m := range dollarRe.FindAllStringSubmatch(statement, -1) {
		if n, _ := strconv.Atoi(m[1]); n > most {
			most = n
		}
	}
	return most
}

func goValue(a sqlrecord.Arg) any {
	switch a.Kind {
	case "null":
		return nil
	case "int":
		n, err := strconv.ParseInt(a.Value, 10, 64)
		if err != nil {
			return a.Value
		}
		return n
	case "float":
		f, _ := strconv.ParseFloat(a.Value, 64)
		return f
	case "bool":
		return a.Value == "true"
	case "time":
		if t, ok := parseTime(a.Value); ok {
			return t
		}
		return a.Value
	case "bytes":
		return []byte{}
	default:
		return a.Value
	}
}

func parseTime(s string) (time.Time, bool) {
	for _, layout := range []string{time.RFC3339Nano, "2006-01-02 15:04:05.999999-07", "2006-01-02 15:04:05", "2006-01-02"} {
		if t, err := time.Parse(layout, s); err == nil {
			return t, true
		}
	}
	return time.Time{}, false
}
