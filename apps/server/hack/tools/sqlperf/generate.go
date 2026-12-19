package main

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"github.com/lib/pq"
)

// 列的造法。
const (
	modeSeed     = "seed"     // 照抄样本行
	modeID       = "id"       // 本表编号：偏移 + 行号
	modeTenant   = "tenant"   // 装到哪个租户
	modeRef      = "ref"      // 指向另一张表：从那张表造出来的编号里按偏态取
	modeUniqRef  = "uniqref"  // 指向另一张表且要唯一：一对一轮流取
	modeShift    = "shift"    // 时间：整行平移到过去一年内，近期多
	modeUnique   = "unique"   // 唯一约束要求：在样本值后面拼行号
	modeMarker   = "marker"   // trigram 搜索列：按比例埋进高、中、低命中的关键字
	modeOverride = "override" // profile.yaml 里写的规则
	modeGeneric  = "generic"  // 按 CHECK 约束定的取值（枚举轮流取、定长字符串）
	modeAfter    = "after"    // 按 CHECK 约束要比另一列晚：那一列加一年
	// 软删除时间：测试数据里为了演示删除功能，已删除的行很多；造的数据按 5% 已删除算。
	modeSoftDelete = "softdelete"
	// 写入时间（insertTimeColumns）：随行号递增，和行在表里的存放顺序一致，同样近期多。真实的表按写入顺序存放，
	// 按创建时间翻页读到的行挨在一起；随机的时间会让翻 1 万条要读 1 万个不同的数据页，把深翻页测得远比实际慢。
	modeInsertTime = "inserttime"
)

// insertTimeColumns 是记录写入时刻的时间列（日志、明细一写入就不再改）。
var insertTimeColumns = map[string]bool{"created_at": true, "login_time": true, "collected_at": true}

const (
	idBase       = int64(4_000_000_000_000_000_000)
	idTableSpan  = int64(1_000_000_000_000)
	trialRows    = 5000
	maxRepairs   = 16
	minUniqueLen = 12
	markerLen    = 7 // sqlperf_seed.marker 最长 7 个字符（" kwrare"）
	// softDeleteEvery：每 20 行有 1 行已删除（5%）。
	softDeleteEvery = 20
)

type columnPlan struct {
	Mode   string `json:"mode"`
	Target string `json:"target,omitempty"` // ref、uniqref 指向的表
	Expr   string `json:"expr,omitempty"`   // override、generic
}

type tablePlan struct {
	Name       string                 `json:"name"`
	Schema     string                 `json:"schema"`
	Class      string                 `json:"class"`
	Rows       int64                  `json:"rows"`
	SmallRows  int64                  `json:"smallRows"`
	SeedRows   int64                  `json:"seedRows"`
	SeedSource string                 `json:"seedSource"`
	Offset     int64                  `json:"offset"`
	Columns    map[string]*columnPlan `json:"columns"`
	Notes      []string               `json:"notes,omitempty"`
	Skipped    string                 `json:"skipped,omitempty"`
	LoadSecs   float64                `json:"loadSeconds"`
	SizeBytes  int64                  `json:"sizeBytes"`

	targetRows   int64 // 按档位算出的行数；唯一约束满足不了时 Rows 会被压到样本行数
	targetSmall  int64
	failedUnique map[string]bool       // 唯一索引名 + "/" + 列：这样造仍然冲突
	failedCols   map[string]bool       // 这些列只能照抄样本
	auto         map[string]columnPlan // 撞 CHECK 约束后按约束定义自动定的取值
	refs         map[string]string     // 列 → 它指向的表
	highCard     map[string]bool       // 有索引、取值几乎不重复的列（哈希、外部编号等）：每行拼上行号
	overrides    map[string]string     // profile.yaml 里的列规则
	tbl          *table
}

// planColumns 按当前状态给每列定造法。
func planColumns(p *tablePlan, plans map[string]*tablePlan) {
	refs, overrides := p.refs, p.overrides
	p.Rows, p.SmallRows = p.targetRows, p.targetSmall
	p.Columns = map[string]*columnPlan{}
	for _, c := range p.tbl.Columns {
		cp := &columnPlan{Mode: modeSeed}
		switch {
		case overrides[c.Name] != "":
			cp = &columnPlan{Mode: modeOverride, Expr: overrides[c.Name]}
		case p.auto[c.Name].Mode != "":
			auto := p.auto[c.Name]
			cp = &auto
		case c.Name == "tenant_id" && p.tbl.HasTenant:
			cp.Mode = modeTenant
		case c.Name == "id" && isIntType(&c):
			cp.Mode = modeID
		case p.failedCols[c.Name]:
		case refs[c.Name] != "" && plans[refs[c.Name]] != nil && plans[refs[c.Name]].Skipped == "":
			cp = &columnPlan{Mode: modeRef, Target: refs[c.Name]}
		case c.Name == "deleted_at" && isTimeType(&c):
			cp.Mode = modeSoftDelete
		case insertTimeColumns[c.Name] && isTimeType(&c):
			cp.Mode = modeInsertTime
		case isTimeType(&c):
			cp.Mode = modeShift
		}
		p.Columns[c.Name] = cp
	}
	for name := range p.highCard {
		if cp := p.Columns[name]; cp.Mode == modeSeed && !p.failedCols[name] {
			cp.Mode = modeUnique
		}
	}
	for _, u := range p.tbl.Uniques {
		satisfyUnique(p, u)
	}
	for name := range p.tbl.Trigram {
		cp := p.Columns[name]
		c := p.tbl.column(name)
		if !p.failedCols[name] && (cp.Mode == modeSeed || cp.Mode == modeUnique) && (c.MaxLen == 0 || c.MaxLen > minUniqueLen+markerLen) {
			if cp.Mode == modeUnique {
				cp.Expr = "unique"
			}
			cp.Mode = modeMarker
		}
	}
}

// satisfyUnique 让唯一索引里至少一列每行不同。
func satisfyUnique(p *tablePlan, u uniqueIndex) {
	for _, name := range u.Columns {
		if m := p.Columns[name].Mode; m == modeID || m == modeUnique || m == modeUniqRef || m == modeOverride {
			return
		}
	}
	for _, kind := range []string{"text", "ref", "int", "time"} {
		for _, name := range u.Columns {
			c, cp := p.tbl.column(name), p.Columns[name]
			// deleted_at 不拿来满足唯一性：每行不同的删除时间等于每行都已删除（带 deleted_at IS NULL 条件的部分唯一索引
			// 就是这样被满足的），列表全是空的，测出来没有参考意义。这种表在 profile.yaml 里写列规则。
			if name == "tenant_id" || name == "deleted_at" || p.failedCols[name] || p.failedUnique[u.Name+"/"+name] {
				continue
			}
			switch {
			case kind == "text" && isTextType(c) && (c.MaxLen == 0 || c.MaxLen >= minUniqueLen):
				cp.Mode = modeUnique
			case kind == "ref" && cp.Mode == modeRef:
				cp.Mode = modeUniqRef
				pairUniqueRef(p, u, name)
			case kind == "int" && c.TypName == "int8":
				cp.Mode = modeUnique
			case kind == "time" && c.TypName != "date" && isTimeType(c):
				cp.Mode = modeUnique
			default:
				continue
			}
			return
		}
	}
	// 只有租户号等固定键时，profile 仍可通过过滤条件控制入选行数，
	// 例如每个租户只有第一行是默认环境。交给试装验证，不把条件列当唯一键。
	for _, name := range u.PredicateColumns {
		if p.overrides[name] != "" {
			return
		}
	}
	// 找不到：这几列照抄样本（样本本来就不重复），只装样本那么多行。
	for _, name := range u.Columns {
		if cp := p.Columns[name]; cp.Mode == modeRef || cp.Mode == modeShift || cp.Mode == modeInsertTime {
			cp.Mode, cp.Target = modeSeed, ""
		}
	}
	p.Notes = append(p.Notes, fmt.Sprintf("唯一索引 %s 找不到能每行不同的列，只装样本行数", u.Name))
	p.Rows, p.SmallRows = min(p.Rows, p.SeedRows), min(p.SmallRows, p.SeedRows)
}

// pairUniqueRef：被指向的表行数不够一对一时，再找索引里另一列指向别的表的列，两列组合起来唯一
// （第一列按行号取模，第二列按行号整除第一张表的行数）。
func pairUniqueRef(p *tablePlan, u uniqueIndex, first string) {
	for _, name := range u.Columns {
		cp := p.Columns[name]
		if name != first && cp.Mode == modeRef && !p.failedUnique[u.Name+"/"+name] {
			cp.Mode, cp.Expr = modeUniqRef, "div:"+p.Columns[first].Target
			return
		}
	}
}

// columnExpr 生成一列的 SQL 表达式；rowsOf 给出被指向的表在当前租户里的行数。
func columnExpr(p *tablePlan, c *column, plans map[string]*tablePlan, tenant string, rowsOf func(*tablePlan) int64) string {
	cp := p.Columns[c.Name]
	seed := fmt.Sprintf("s.%s", pq.QuoteIdentifier(c.Name))
	switch cp.Mode {
	case modeOverride, modeGeneric:
		return strings.ReplaceAll(cp.Expr, "{offset}", itoa(p.Offset))
	case modeTenant:
		return pq.QuoteLiteral(tenant)
	case modeID:
		return fmt.Sprintf("%d + g", p.Offset)
	case modeRef:
		t := plans[cp.Target]
		ref := fmt.Sprintf("sqlperf_seed.ref(g, %d, %d, %d)", c.Position, t.Offset, max(rowsOf(t), 1))
		if p.SeedSource == "synthetic" {
			return ref // 合成的样本行没有真实的空值分布，每行都指向一条记录
		}
		return fmt.Sprintf("CASE WHEN %s IS NULL OR %s = 0 THEN %s ELSE %s END", seed, seed, seed, ref)
	case modeUniqRef:
		t := plans[cp.Target]
		if divisor, ok := strings.CutPrefix(cp.Expr, "div:"); ok {
			return fmt.Sprintf("%d + 1 + (((g - 1) / %d) %% %d)", t.Offset, max(rowsOf(plans[divisor]), 1), max(rowsOf(t), 1))
		}
		return fmt.Sprintf("%d + 1 + ((g - 1) %% %d)", t.Offset, max(rowsOf(t), 1))
	case modeAfter:
		return fmt.Sprintf("(%s) + interval '1 year'", columnExpr(p, p.tbl.column(cp.Target), plans, tenant, rowsOf))
	case modeSoftDelete:
		return fmt.Sprintf("CASE WHEN g %% %d = 0 THEN coalesce(%s, now()) - sqlperf_seed.shift(g) END", softDeleteEvery, seed)
	case modeInsertTime:
		return insertTimeExpr(c, rowsOf(p))
	case modeShift:
		if c.TypName == "date" {
			return fmt.Sprintf("(%s - sqlperf_seed.shift(g))::date", seed)
		}
		return fmt.Sprintf("%s - sqlperf_seed.shift(g)", seed)
	case modeUnique:
		return uniqueExpr(c, seed, 0)
	case modeMarker:
		base := fmt.Sprintf("coalesce(%s::text, '')", seed)
		if cp.Expr == "unique" {
			base = uniqueExpr(c, seed, markerLen)
		}
		if c.MaxLen > 0 {
			base = fmt.Sprintf("left(%s, %d)", base, c.MaxLen-markerLen)
		}
		return fmt.Sprintf("%s || sqlperf_seed.marker(g)", base)
	default:
		return seed
	}
}

// uniqueExpr 在样本值后面拼「_行号的十六进制」，并给长度上限留出 reserve 个字符。
func uniqueExpr(c *column, seed string, reserve int) string {
	switch {
	case isTextType(c):
		prefix := fmt.Sprintf("coalesce(%s::text, '')", seed)
		if c.MaxLen > 0 {
			prefix = fmt.Sprintf("left(%s, %d)", prefix, max(c.MaxLen-reserve-10, 0))
		}
		return fmt.Sprintf("%s || '_' || to_hex(g)", prefix)
	case c.TypName == "int8":
		return fmt.Sprintf("%d + g", idBase*2-idBase/2)
	default:
		return "timestamptz '2020-01-01' + g * interval '1 millisecond'"
	}
}

// insertTimeExpr：第 g 行（共 rows 行）的写入时间。过去一年内随 g 递增，越近越密（第 g 行距今 (1-g/rows)² 年）。
func insertTimeExpr(c *column, rows int64) string {
	expr := fmt.Sprintf("now() - interval '1 year' * power(1 - g::float8 / %d, 2)", max(rows, 1))
	if c.TypName == "date" {
		return "(" + expr + ")::date"
	}
	return expr
}

func insertSQL(p *tablePlan, plans map[string]*tablePlan, tenant string, from, to int64, rowsOf func(*tablePlan) int64) string {
	cols := make([]string, 0, len(p.tbl.Columns))
	exprs := make([]string, 0, len(p.tbl.Columns))
	for i := range p.tbl.Columns {
		c := &p.tbl.Columns[i]
		cols = append(cols, pq.QuoteIdentifier(c.Name))
		exprs = append(exprs, columnExpr(p, c, plans, tenant, rowsOf))
	}
	target := pq.QuoteIdentifier(p.Schema) + "." + pq.QuoteIdentifier(p.Name)
	if p.tbl.Partitioned {
		target = pq.QuoteIdentifier(tenantSchema(tenant)) + "." + pq.QuoteIdentifier(p.Name)
	}
	return fmt.Sprintf("INSERT INTO %s (%s) SELECT %s FROM generate_series(%d::bigint, %d::bigint) AS g JOIN sqlperf_seed.%s s ON s.sqlperf_rn = g %% %d",
		target, strings.Join(cols, ", "), strings.Join(exprs, ", "), from, to, pq.QuoteIdentifier(p.Name), p.SeedRows)
}

func smallRowsOf(t *tablePlan) int64 { return t.SmallRows }

// repairPlan 先试装几千行再回滚；撞了约束就换一种造法，直到能装或确定装不了。
func repairPlan(ctx context.Context, db *sql.DB, p *tablePlan, plans map[string]*tablePlan) {
	rowsOf := func(t *tablePlan) int64 { return t.Rows }
	for range maxRepairs {
		planColumns(p, plans)
		err := trialInsert(ctx, db, insertSQL(p, plans, bigTenant, 1, min(trialRows, max(p.Rows, 1)), rowsOf))
		if err == nil && p.tbl.Partitioned {
			err = trialInsert(ctx, db, insertSQL(p, plans, smallTenantID(1), 1, p.SmallRows, smallRowsOf))
		}
		if err == nil {
			return
		}
		var pqErr *pq.Error
		if !errors.As(err, &pqErr) || !repairOnce(ctx, db, p, pqErr) {
			p.Skipped = fmt.Sprintf("造不出合法行：%v（需要在 profile.yaml 里给这张表写列规则）", err)
			return
		}
	}
	p.Skipped = "试了多种造法仍然撞约束（需要在 profile.yaml 里给这张表写列规则）"
}

func trialInsert(ctx context.Context, db *sql.DB, statement string) error {
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback() //nolint:errcheck // 试装总是回滚
	_, err = tx.ExecContext(ctx, statement)
	return err
}

// repairOnce 按错误调整一次造法；调不了返回 false。
func repairOnce(ctx context.Context, db *sql.DB, p *tablePlan, pqErr *pq.Error) bool {
	switch pqErr.Code {
	case "23505": // 唯一冲突：这一列不够唯一，换下一列
		for _, u := range p.tbl.Uniques {
			if u.Name != pqErr.Constraint && !strings.HasSuffix(pqErr.Constraint, u.Name) {
				continue
			}
			for _, name := range u.Columns {
				if m := p.Columns[name].Mode; m == modeUnique || m == modeUniqRef || m == modeMarker {
					p.failedUnique[u.Name+"/"+name] = true
					p.Notes = append(p.Notes, fmt.Sprintf("唯一索引 %s：%s 不够唯一，换一列", u.Name, name))
					return true
				}
			}
		}
		return false
	case "23514": // CHECK 约束：把约束涉及的列改回照抄样本
		cols, err := constraintColumns(ctx, db, p, pqErr.Constraint)
		if err != nil {
			return false
		}
		changed := false
		for _, name := range cols {
			if m := p.Columns[name].Mode; m != modeSeed && m != modeID && m != modeTenant && m != modeOverride && !p.failedCols[name] {
				p.failedCols[name] = true
				changed = true
			}
		}
		if changed {
			p.Notes = append(p.Notes, fmt.Sprintf("CHECK 约束 %s：%s 改为照抄样本", pqErr.Constraint, strings.Join(cols, "、")))
			return true
		}
		return autoValue(ctx, db, p, pqErr.Constraint, cols)
	case "23502": // 非空：样本里是空值
		return false
	}
	return false
}

var (
	literalRe = regexp.MustCompile(`'((?:[^']|'')*)'`)
	charLenRe = regexp.MustCompile(`char_length\(\(?(\w+)\)?(?:::text)?\) = (\d+)`)
	laterRe   = regexp.MustCompile(`^CHECK \(\((\w+) > (\w+)\)\)$`)
)

// autoValue 照抄样本也过不了 CHECK 约束时（多半是测试数据里没有这张表的行，样本是按类型合成的），
// 按约束定义定取值：枚举在允许的值里轮流取，定长字符串补齐长度，「甲 > 乙」让甲比乙晚一年。
func autoValue(ctx context.Context, db *sql.DB, p *tablePlan, name string, cols []string) bool {
	var def string
	if err := db.QueryRowContext(ctx, `SELECT pg_get_constraintdef(oid) FROM pg_constraint WHERE conrelid = ($1 || '.' || $2)::regclass AND conname = $3`,
		p.Schema, p.Name, name).Scan(&def); err != nil {
		return false
	}
	if p.auto == nil {
		p.auto = map[string]columnPlan{}
	}
	if m := laterRe.FindStringSubmatch(def); m != nil && p.auto[m[1]].Mode == "" {
		p.auto[m[1]] = columnPlan{Mode: modeAfter, Target: m[2]}
		p.Notes = append(p.Notes, fmt.Sprintf("CHECK 约束 %s：%s 取 %s 加一年", name, m[1], m[2]))
		return true
	}
	if len(cols) != 1 || p.auto[cols[0]].Mode != "" {
		return false
	}
	if m := charLenRe.FindStringSubmatch(def); m != nil {
		p.auto[cols[0]] = columnPlan{Mode: modeGeneric, Expr: fmt.Sprintf("rpad(to_hex(g), %s, '0')", m[2])}
	} else if lits := literalRe.FindAllStringSubmatch(def, -1); len(lits) > 0 {
		quoted := make([]string, len(lits))
		for i, l := range lits {
			quoted[i] = "'" + l[1] + "'"
		}
		p.auto[cols[0]] = columnPlan{Mode: modeGeneric, Expr: fmt.Sprintf("(ARRAY[%s])[1 + (g %% %d)]", strings.Join(quoted, ", "), len(lits))}
	} else {
		return false
	}
	p.Notes = append(p.Notes, fmt.Sprintf("CHECK 约束 %s：%s 按约束定义取值", name, cols[0]))
	return true
}

func constraintColumns(ctx context.Context, db *sql.DB, p *tablePlan, name string) ([]string, error) {
	var cols pq.StringArray
	err := db.QueryRowContext(ctx, `
		SELECT ARRAY(SELECT a.attname FROM unnest(c.conkey) k JOIN pg_attribute a ON a.attrelid = c.conrelid AND a.attnum = k)
		  FROM pg_constraint c WHERE c.conrelid = ($1 || '.' || $2)::regclass AND c.conname = $3`, p.Schema, p.Name, name).Scan(&cols)
	return cols, err
}

func genericValue(c *column) string {
	switch c.TypName {
	case "varchar", "text", "bpchar":
		return "'sqlperf'"
	case "int2", "int4", "int8", "numeric", "float4", "float8":
		return "1"
	case "bool":
		return "false"
	case "timestamptz", "timestamp":
		return "now()"
	case "date":
		return "current_date"
	case "jsonb", "json":
		return "'{}'"
	case "uuid":
		return "gen_random_uuid()"
	case "bytea":
		return `'\x00'`
	case "inet":
		return "'127.0.0.1'"
	default:
		return "NULL"
	}
}

func quoteIdents(names []string) string {
	quoted := make([]string, len(names))
	for i, n := range names {
		quoted[i] = pq.QuoteIdentifier(n)
	}
	return strings.Join(quoted, ", ")
}

func itoa(n int64) string { return strconv.FormatInt(n, 10) }
