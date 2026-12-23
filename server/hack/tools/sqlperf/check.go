package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/lib/pq"
)

// 合格线（设计第七节，我拟的）。
const (
	foregroundLimitMS = 50.0
	backgroundLimitMS = 1000.0
	redFactor         = 10.0
	bigTableRows      = 1_000_000
	bigScanRows       = 100_000
	maxPagesRead      = 10_000
	estimateFactor    = 100.0
	estimateMinRows   = 1_000
	checkTimeout      = 60 * time.Second
	vacuumEveryDML    = 2_000
)

type checkResult struct {
	Key        string   `json:"key"`
	SQL        string   `json:"sql"`
	Kind       string   `json:"kind"`
	Caller     string   `json:"caller"`
	Entry      string   `json:"entry"`
	Test       string   `json:"test"`
	Background bool     `json:"background"`
	Variant    string   `json:"variant"`
	Tables     []string `json:"tables"`
	FirstMS    float64  `json:"firstMs"`
	ExecMS     float64  `json:"execMs"`
	PlanMS     float64  `json:"planMs"`
	Rows       float64  `json:"rows"`
	Pages      int64    `json:"pages"`
	PagesRead  int64    `json:"pagesRead"`
	TempPages  int64    `json:"tempPages"`
	BigScans   []string `json:"bigScans,omitempty"`
	EstError   string   `json:"estError,omitempty"`
	Verdict    string   `json:"verdict"` // red、yellow、green、error、skip
	Reasons    []string `json:"reasons,omitempty"`
	Error      string   `json:"error,omitempty"`
	PlanFile   string   `json:"planFile,omitempty"`
}

type checkOutput struct {
	StartedAt time.Time        `json:"startedAt"`
	Seconds   float64          `json:"seconds"`
	Shapes    int              `json:"shapes"`
	Skipped   map[string]int   `json:"skipped"`
	Results   []*checkResult   `json:"results"`
	Callers   map[string]int   `json:"callers"`
	Problems  map[string]int   `json:"problems"`
	Verdicts  map[string]int   `json:"verdicts"`
	Sizes     map[string]int64 `json:"sizes"`
}

func runCheck(ctx context.Context, opt options, args []string) error {
	fs := flag.NewFlagSet("check", flag.ExitOnError)
	limit := fs.Int("limit", 0, "只测前几种语句（调试用）")
	callers := fs.String("callers", "", "只测发出函数名匹配这个正则的语句（改了索引或语句后复测用）")
	name := fs.String("name", "check", "结果写到 <name>.json，计划写到 plans-<name>/（默认 check：check.json 和 plans/）")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if !checkNamePattern.MatchString(*name) {
		return fmt.Errorf("-name 只能用小写字母、数字、横线：%q", *name)
	}
	var callerFilter *regexp.Regexp
	if *callers != "" {
		var err error
		if callerFilter, err = regexp.Compile(*callers); err != nil {
			return fmt.Errorf("-callers：%w", err)
		}
	}
	planDir := "plans"
	if *name != "check" {
		planDir = "plans-" + *name
	}
	shapes, err := loadShapes(opt.path("record"))
	if err != nil {
		return err
	}
	if len(shapes) == 0 {
		return errors.New("没有采集结果，先跑 sqlperf.sh record")
	}
	db, err := openDB(opt, bigDB, 2)
	if err != nil {
		return err
	}
	defer db.Close()
	catalog, err := loadCatalog(ctx, db)
	if err != nil {
		return err
	}
	sizes, err := relationSizes(ctx, db)
	if err != nil {
		return err
	}
	out := &checkOutput{StartedAt: time.Now(), Shapes: len(shapes), Skipped: map[string]int{}, Callers: map[string]int{},
		Problems: map[string]int{}, Verdicts: map[string]int{}, Sizes: sizes}
	if err = os.MkdirAll(opt.path(planDir), 0o755); err != nil {
		return err
	}
	b := newBinder(db, catalog, bigTenant)
	c := &checker{db: db, opt: opt, sizes: sizes, touched: map[string]bool{}, planDir: planDir, largePage: largePageCallers(shapes)}
	tested := 0
	for i, s := range shapes {
		for name := range s.Callers {
			out.Callers[name] += s.Callers[name]
		}
		if reason := skipReason(s); reason != "" {
			out.Skipped[reason]++
			continue
		}
		if callerFilter != nil && !anyCallerMatches(s.Callers, callerFilter) {
			continue
		}
		if *limit > 0 && tested >= *limit {
			break
		}
		tested++
		p := b.prepare(ctx, s)
		for _, r := range c.checkShape(ctx, p) {
			out.Results = append(out.Results, r)
			out.Verdicts[r.Verdict]++
		}
		if p.problem != "" {
			out.Problems[p.problem]++
		}
		if i%200 == 0 {
			logf("第一层：%d/%d 种语句", i, len(shapes))
		}
	}
	out.Seconds = time.Since(out.StartedAt).Seconds()
	return writeJSON(opt.path(*name+".json"), out)
}

var checkNamePattern = regexp.MustCompile(`^[a-z0-9-]+$`)

func anyCallerMatches(callers map[string]int, filter *regexp.Regexp) bool {
	for name := range callers {
		if filter.MatchString(name) {
			return true
		}
	}
	return false
}

type checker struct {
	db      *sql.DB
	opt     options
	sizes   map[string]int64
	dml     int
	touched map[string]bool
	planSeq int
	planDir string
	// largePage 是用 pgmodel.LargePage 取页的函数。
	largePage map[string]bool
}

func (c *checker) checkShape(ctx context.Context, p *prepared) []*checkResult {
	s := p.shape
	base := checkResult{Key: s.Key, SQL: s.SQL, Kind: statementKind(s.SQL), Caller: topName(s.Callers), Entry: topName(s.Entries),
		Test: topName(s.Tests), Background: isBackground(s)}
	for _, t := range sortedKeys(tablesIn(s.SQL)) {
		base.Tables = appendUnique(base.Tables, tablesIn(s.SQL)[t])
	}
	if p.problem != "" {
		r := base
		r.Variant, r.Verdict, r.Error = "base", "skip", p.problem
		return []*checkResult{&r}
	}
	var results []*checkResult
	for _, variant := range p.variants() {
		r := base
		r.Variant = variant
		c.measure(ctx, p, &r)
		results = append(results, &r)
	}
	return results
}

// measure 执行三次 EXPLAIN ANALYZE：第一次记首次耗时，后两次取平均；每次都在租户事务里执行再回滚。第一次就超过合格线
// 10 倍、且多半数据页已在内存里的只跑一次：已经判红，多跑两次求平均不改变结论，慢语句却要多花几倍时间。多半数据页从磁盘读的
// 照样跑满三次：慢可能只是数据还没进内存，要看后两次才分得清。红黄的执行计划用最后一次的结果写出，不再执行。
func (c *checker) measure(ctx context.Context, p *prepared, r *checkResult) {
	statement, args := p.build(r.Variant, nil)
	var plans []map[string]any
	for run := range 3 {
		plan, err := c.explain(ctx, statement, args, "FORMAT JSON")
		if err != nil {
			r.Verdict, r.Error = "error", err.Error()
			if isTimeout(err) {
				r.Verdict, r.ExecMS = "red", float64(checkTimeout.Milliseconds())
				r.Reasons = append(r.Reasons, "超过 60 秒被中断")
			}
			return
		}
		plans = append(plans, plan)
		if run == 0 {
			r.FirstMS = number(plan["Execution Time"])
			if r.FirstMS > limitMS(r)*redFactor && !mostlyReadFromDisk(plan) {
				break
			}
		}
	}
	last := plans[len(plans)-1]
	r.ExecMS = r.FirstMS
	if len(plans) == 3 {
		r.ExecMS = (number(plans[1]["Execution Time"]) + number(plans[2]["Execution Time"])) / 2
	}
	r.PlanMS = number(last["Planning Time"])
	if reason := unusedLargePageForm(statement, r.Variant, c.largePage[r.Caller], last["Plan"].(map[string]any)); reason != "" {
		r.Verdict, r.Error = "skip", reason
		return
	}
	c.judge(r, last["Plan"].(map[string]any))
	if r.Kind != "SELECT" {
		c.afterDML(ctx, r.Tables)
	}
	if r.Verdict == "red" || r.Verdict == "yellow" {
		r.PlanFile = c.savePlan(statement, last, r)
	}
}

// mostlyReadFromDisk 判断这次执行访问的数据页是否多半从磁盘读（不在 PostgreSQL 缓存里）。
func mostlyReadFromDisk(plan map[string]any) bool {
	node, _ := plan["Plan"].(map[string]any)
	read := number(node["Shared Read Blocks"])
	return read > 0 && read*2 > read+number(node["Shared Hit Blocks"])
}

func (c *checker) explain(ctx context.Context, statement string, args []any, format string) (map[string]any, error) {
	tx, err := beginTenantTx(ctx, c.db, bigTenant, checkTimeout)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback() //nolint:errcheck // 每次执行都回滚，大库数据不变
	var text string
	if err = tx.QueryRowContext(ctx, "EXPLAIN (ANALYZE, BUFFERS, "+format+") "+statement, args...).Scan(&text); err != nil {
		return nil, err
	}
	var parsed []map[string]any
	if err = json.Unmarshal([]byte(text), &parsed); err != nil || len(parsed) == 0 {
		return nil, fmt.Errorf("读不懂执行计划：%v", err)
	}
	return parsed[0], nil
}

// limitMS 是语句的合格线：前台 50 毫秒，后台 1 秒。
func limitMS(r *checkResult) float64 {
	if r.Background {
		return backgroundLimitMS
	}
	return foregroundLimitMS
}

// savePlan 把测量时拿到的执行计划（JSON）写成文本，供人看；不再执行一遍。
func (c *checker) savePlan(statement string, result map[string]any, r *checkResult) string {
	var b strings.Builder
	if plan, ok := result["Plan"].(map[string]any); ok {
		writePlanNode(&b, plan, 0)
	}
	fmt.Fprintf(&b, "Planning Time: %.3f ms\nExecution Time: %.3f ms\n", number(result["Planning Time"]), number(result["Execution Time"]))
	c.planSeq++
	name := fmt.Sprintf("%s/%04d-%s.txt", c.planDir, c.planSeq, r.Verdict)
	body := fmt.Sprintf("-- %s\n-- 函数：%s\n-- 入口：%s\n-- 测试：%s\n-- 变体：%s\n%s\n\n%s", strings.Join(r.Reasons, "；"), r.Caller, r.Entry, r.Test,
		r.Variant, statement, b.String())
	_ = os.WriteFile(filepath.Join(c.opt.out, name), []byte(body), 0o644)
	return name
}

// planDetailKeys 是计划节点里要写出来的条件、排序和读页信息，顺序和 PostgreSQL 的文本格式一致。
var planDetailKeys = []string{"Index Cond", "Recheck Cond", "Hash Cond", "Merge Cond", "Join Filter", "Filter",
	"Rows Removed by Filter", "Rows Removed by Join Filter", "Sort Key", "Sort Method", "Sort Space Used", "Sort Space Type",
	"Workers Planned", "Workers Launched"}

// writePlanNode 按 PostgreSQL 文本格式的样子写一个计划节点和它的子节点。
func writePlanNode(b *strings.Builder, node map[string]any, depth int) {
	indent := strings.Repeat("  ", depth)
	title := fmt.Sprint(node["Node Type"])
	if rel, ok := node["Relation Name"].(string); ok {
		title += " on " + rel
		if alias, _ := node["Alias"].(string); alias != "" && alias != rel {
			title += " " + alias
		}
	}
	if index, ok := node["Index Name"].(string); ok {
		title += " using " + index
	}
	fmt.Fprintf(b, "%s-> %s  (估 %.0f 行) (实际 %.3f..%.3f ms，%.0f 行，%.0f 次)\n", indent, title, number(node["Plan Rows"]),
		number(node["Actual Startup Time"]), number(node["Actual Total Time"]), number(node["Actual Rows"]), number(node["Actual Loops"]))
	for _, key := range planDetailKeys {
		if value, ok := node[key]; ok {
			fmt.Fprintf(b, "%s     %s: %v\n", indent, key, value)
		}
	}
	fmt.Fprintf(b, "%s     Buffers: shared hit=%.0f read=%.0f, temp written=%.0f\n", indent,
		number(node["Shared Hit Blocks"]), number(node["Shared Read Blocks"]), number(node["Temp Written Blocks"]))
	if children, ok := node["Plans"].([]any); ok {
		for _, child := range children {
			if m, ok := child.(map[string]any); ok {
				writePlanNode(b, m, depth+1)
			}
		}
	}
}

// afterDML 回滚的写入会留下死行，每 2000 次写语句清一次涉及的表。
func (c *checker) afterDML(ctx context.Context, tables []string) {
	c.dml++
	for _, t := range tables {
		c.touched[t] = true
	}
	if c.dml%vacuumEveryDML != 0 {
		return
	}
	for t := range c.touched {
		if c.sizes[t] > 0 {
			_, _ = c.db.ExecContext(ctx, "VACUUM "+pq.QuoteIdentifier(tenantSchema(bigTenant))+"."+pq.QuoteIdentifier(t))
		}
	}
	c.touched = map[string]bool{}
}

// judge 按合格线判红黄绿。
func (c *checker) judge(r *checkResult, plan map[string]any) {
	limit := limitMS(r)
	r.Rows = number(plan["Actual Rows"])
	r.Pages = int64(number(plan["Shared Hit Blocks"]) + number(plan["Shared Read Blocks"]))
	r.PagesRead = int64(number(plan["Shared Read Blocks"]))
	r.TempPages = int64(number(plan["Temp Written Blocks"]))
	walkPlan(plan, func(node map[string]any, loops float64) { c.inspectNode(r, node, loops) })
	red, yellow := []string{}, []string{}
	switch {
	case r.ExecMS > limit*redFactor:
		red = append(red, fmt.Sprintf("耗时 %.0f ms，超过合格线 %.0f ms 的 10 倍", r.ExecMS, limit))
	case r.ExecMS > limit:
		yellow = append(yellow, fmt.Sprintf("耗时 %.0f ms，超过合格线 %.0f ms", r.ExecMS, limit))
	}
	if len(r.BigScans) > 0 {
		reason := "大表全表扫描：" + strings.Join(r.BigScans, "、")
		if r.Background {
			yellow = append(yellow, reason)
		} else {
			red = append(red, reason)
		}
	}
	if r.TempPages > 0 {
		red = append(red, fmt.Sprintf("排序或哈希溢出到磁盘 %d 页", r.TempPages))
	}
	// 页数是访问次数（同一页访问多次算多次），只在也慢的时候算问题。
	if !r.Background && r.Pages > maxPagesRead && r.ExecMS > limit {
		yellow = append(yellow, fmt.Sprintf("访问数据页 %d 次（约 %.0f MB），其中从磁盘读 %d 页", r.Pages, float64(r.Pages)*8/1024, r.PagesRead))
	}
	if r.EstError != "" {
		yellow = append(yellow, "估算行数偏差大："+r.EstError)
	}
	r.Reasons = append(red, yellow...)
	switch {
	case len(red) > 0:
		r.Verdict = "red"
	case len(yellow) > 0:
		r.Verdict = "yellow"
	default:
		r.Verdict = "green"
	}
}

func (c *checker) inspectNode(r *checkResult, node map[string]any, loops float64) {
	nodeType, _ := node["Node Type"].(string)
	relation, _ := node["Relation Name"].(string)
	actual := number(node["Actual Rows"]) * loops
	if strings.Contains(nodeType, "Seq Scan") && c.sizes[relation] > bigTableRows {
		scanned := actual + number(node["Rows Removed by Filter"])*loops
		if scanned > bigScanRows {
			r.BigScans = appendUnique(r.BigScans, fmt.Sprintf("%s（扫了 %.0f 行）", relation, scanned))
		}
	}
	estimated := number(node["Plan Rows"]) * loops
	if r.EstError == "" && max(actual, estimated) >= estimateMinRows && max(actual, estimated) > estimateFactor*max(min(actual, estimated), 1) {
		r.EstError = fmt.Sprintf("%s %s 估 %.0f 行、实际 %.0f 行", nodeType, relation, estimated, actual)
	}
}

// walkPlan 逐个访问计划节点；loops 是这个节点执行的次数（行数要乘上它才是总数）。
func walkPlan(node map[string]any, visit func(map[string]any, float64)) {
	loops := number(node["Actual Loops"])
	if loops == 0 {
		loops = 1
	}
	visit(node, loops)
	children, _ := node["Plans"].([]any)
	for _, child := range children {
		if m, ok := child.(map[string]any); ok {
			walkPlan(m, visit)
		}
	}
}

func number(v any) float64 {
	f, _ := v.(float64)
	return f
}

func isTimeout(err error) bool {
	var pqErr *pq.Error
	return errors.As(err, &pqErr) && pqErr.Code == "57014"
}

func appendUnique(list []string, v string) []string {
	for _, have := range list {
		if have == v {
			return list
		}
	}
	return append(list, v)
}

// relationSizes 是大租户分区和 public 表的行数（按统计信息），判断「大表」用。
func relationSizes(ctx context.Context, db *sql.DB) (map[string]int64, error) {
	rows, err := db.QueryContext(ctx, `
		SELECT c.relname, max(c.reltuples)::bigint FROM pg_class c JOIN pg_namespace n ON n.oid = c.relnamespace
		 WHERE c.relkind = 'r' AND n.nspname IN ($1, 'public') GROUP BY c.relname`, tenantSchema(bigTenant))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	sizes := map[string]int64{}
	for rows.Next() {
		var name string
		var n int64
		if err = rows.Scan(&name, &n); err != nil {
			return nil, err
		}
		sizes[name] = n
	}
	return sizes, rows.Err()
}

func sortResults(results []*checkResult) {
	rank := map[string]int{"red": 0, "yellow": 1, "error": 2, "skip": 3, "green": 4}
	sort.SliceStable(results, func(i, j int) bool {
		if rank[results[i].Verdict] != rank[results[j].Verdict] {
			return rank[results[i].Verdict] < rank[results[j].Verdict]
		}
		return results[i].ExecMS > results[j].ExecMS
	})
}
