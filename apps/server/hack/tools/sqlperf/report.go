package main

import (
	"encoding/csv"
	"fmt"
	"os"
	"sort"
	"strconv"
	"strings"
)

const (
	reportYellowRows = 60
	reportSQLChars   = 160
)

func runReport(opt options) error {
	var b strings.Builder
	b.WriteString("# SQL 大数据量性能测试报告\n\n设计见 docs/vogo/design/2026-12-14-sql-performance-test.md。合格线：前台单条 SQL 50 ms，后台 1 秒（我拟的）。\n\n")
	var prep prepareResult
	if readJSON(opt.path("prepare.json"), &prep) == nil {
		writePrepare(&b, &prep)
	}
	var check checkOutput
	if readJSON(opt.path("check.json"), &check) == nil {
		writeCheck(&b, &check)
		if err := writeCheckCSV(opt.path("check.csv"), check.Results); err != nil {
			return err
		}
	}
	var sites callsiteOutput
	if readJSON(opt.path("callsites.json"), &sites) == nil {
		writeCallsites(&b, &sites)
	}
	var sweep apisweepReport
	if readJSON(opt.path("apisweep.json"), &sweep) == nil {
		writeAPISweep(&b, &sweep)
	}
	var bench benchOutput
	if readJSON(opt.path("bench.json"), &bench) == nil {
		writeBench(&b, &bench)
	}
	var sc scenarioOutput
	if readJSON(opt.path("scenario.json"), &sc) == nil {
		writeScenario(&b, &sc)
	}
	var tn tenantsOutput
	if readJSON(opt.path("tenants.json"), &tn) == nil {
		writeTenants(&b, &tn)
	}
	return os.WriteFile(opt.path("report.md"), []byte(b.String()), 0o644)
}

func writePrepare(b *strings.Builder, p *prepareResult) {
	fmt.Fprintf(b, "## 一、数据\n\n档位基数 N = %d；装数开始于 %s，用时 %.0f 分钟；库大小 %.1f GB；大租户 %s，另有 %d 个小租户和样本租户 %s。\n\n",
		p.N, p.StartedAt.Format("2006-01-02 15:04"), p.Seconds/60, float64(p.DBBytes)/1e9, bigTenant, smallTenants, sampleTenant)
	type agg struct {
		tables     int
		rows, size int64
	}
	byClass := map[string]*agg{}
	var skipped, noted []string
	for _, t := range p.Tables {
		if t.Skipped != "" {
			skipped = append(skipped, fmt.Sprintf("%s（%s）", t.Name, t.Skipped))
			continue
		}
		a := byClass[t.Class]
		if a == nil {
			a = &agg{}
			byClass[t.Class] = a
		}
		a.tables++
		a.rows += t.Rows
		a.size += t.SizeBytes
		if len(t.Notes) > 0 {
			noted = append(noted, fmt.Sprintf("%s：%s", t.Name, strings.Join(t.Notes, "；")))
		}
	}
	b.WriteString("| 类 | 张数 | 大租户行数合计 | 大租户占盘 |\n| --- | --- | --- | --- |\n")
	for _, class := range []string{"hot", "log", "entity", "org", "conf"} {
		if a := byClass[class]; a != nil {
			fmt.Fprintf(b, "| %s | %d | %d | %.1f GB |\n", classLabel[class], a.tables, a.rows, float64(a.size)/1e9)
		}
	}
	b.WriteString("\n大租户每张表：\n\n| 表 | 类 | 行数 | 占盘 | 装数秒数 | 样本 |\n| --- | --- | --- | --- | --- | --- |\n")
	tables := append([]*tablePlan(nil), p.Tables...)
	sort.Slice(tables, func(i, j int) bool { return tables[i].SizeBytes > tables[j].SizeBytes })
	for _, t := range tables {
		if t.Skipped == "" && t.Rows >= 100_000 {
			fmt.Fprintf(b, "| %s | %s | %d | %.2f GB | %.0f | %s |\n", t.Name, classLabel[t.Class], t.Rows, float64(t.SizeBytes)/1e9, t.LoadSecs, t.SeedSource)
		}
	}
	writeList(b, "没造数的表", "张", skipped)
	writeList(b, "造法有调整的表", "张", noted)
}

func writeList(b *strings.Builder, title, unit string, items []string) {
	if len(items) == 0 {
		return
	}
	fmt.Fprintf(b, "\n%s（%d %s）：\n\n", title, len(items), unit)
	for _, item := range items {
		fmt.Fprintf(b, "- %s\n", item)
	}
	b.WriteString("\n")
}

func writeCheck(b *strings.Builder, c *checkOutput) {
	sortResults(c.Results)
	fmt.Fprintf(b, "## 二、第一层：全量 SQL 体检\n\n采到 %d 种语句，用时 %.0f 分钟。不测的：", c.Shapes, c.Seconds/60)
	for _, reason := range sortedKeys(c.Skipped) {
		fmt.Fprintf(b, "%s %d 种；", reason, c.Skipped[reason])
	}
	counts := map[string]map[string]int{"前台": {}, "后台": {}}
	zero := 0
	for _, r := range c.Results {
		side := "前台"
		if r.Background {
			side = "后台"
		}
		counts[side][r.Verdict]++
		if r.Kind == "SELECT" && r.Verdict != "error" && r.Verdict != "skip" && r.Rows == 0 {
			zero++
		}
	}
	b.WriteString("\n\n| | 红 | 黄 | 绿 | 出错 | 没测 |\n| --- | --- | --- | --- | --- | --- |\n")
	for _, side := range []string{"前台", "后台"} {
		m := counts[side]
		fmt.Fprintf(b, "| %s | %d | %d | %d | %d | %d |\n", side, m["red"], m["yellow"], m["green"], m["error"], m["skip"])
	}
	fmt.Fprintf(b, "\n一种语句按变体（base、kw-rare、kw-common、deep-page）各算一行。返回 0 行的查询 %d 行：换参数后没查到数据，耗时偏乐观。\n\n", zero)
	writeVerdictTable(b, "红", c.Results, "red", len(c.Results))
	writeVerdictTable(b, "黄（前 60 条）", c.Results, "yellow", reportYellowRows)
	errorsByMsg := map[string]int{}
	for _, r := range c.Results {
		if r.Verdict == "error" {
			msg := r.Error
			if i := strings.Index(msg, " \""); i > 0 {
				msg = msg[:i]
			}
			errorsByMsg[msg]++
		}
	}
	if len(errorsByMsg) > 0 {
		b.WriteString("\n出错（回放时撞了约束等，不是性能问题，这些语句没测到）：\n\n")
		for _, msg := range sortedKeys(errorsByMsg) {
			fmt.Fprintf(b, "- %d 条：%s\n", errorsByMsg[msg], msg)
		}
	}
	b.WriteString("\n")
}

func writeVerdictTable(b *strings.Builder, title string, results []*checkResult, verdict string, limit int) {
	fmt.Fprintf(b, "### %s\n\n| 函数 | 入口 | 变体 | 耗时 ms | 返回行 | 原因 | 计划 |\n| --- | --- | --- | --- | --- | --- | --- |\n", title)
	n := 0
	for _, r := range results {
		if r.Verdict != verdict {
			continue
		}
		if n++; n > limit {
			break
		}
		fmt.Fprintf(b, "| %s | %s | %s | %.1f | %.0f | %s | %s |\n", r.Caller, r.Entry, r.Variant, r.ExecMS, r.Rows,
			cell(strings.Join(r.Reasons, "；")), r.PlanFile)
	}
	if n == 0 {
		b.WriteString("| 没有 | | | | | | |\n")
	}
	b.WriteString("\n")
}

func cell(s string) string {
	s = strings.NewReplacer("|", "\\|", "\n", " ").Replace(s)
	if r := []rune(s); len(r) > reportSQLChars {
		s = string(r[:reportSQLChars]) + "…"
	}
	return s
}

func writeCheckCSV(path string, results []*checkResult) error {
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	defer f.Close()
	w := csv.NewWriter(f)
	_ = w.Write([]string{"verdict", "background", "caller", "entry", "test", "variant", "kind", "exec_ms", "first_ms", "plan_ms", "rows", "pages", "pages_read", "reasons", "error", "sql"})
	for _, r := range results {
		_ = w.Write([]string{r.Verdict, fmt.Sprint(r.Background), r.Caller, r.Entry, r.Test, r.Variant, r.Kind, fmt.Sprintf("%.2f", r.ExecMS),
			fmt.Sprintf("%.2f", r.FirstMS), fmt.Sprintf("%.2f", r.PlanMS), fmt.Sprintf("%.0f", r.Rows), fmt.Sprint(r.Pages), fmt.Sprint(r.PagesRead),
			strings.Join(r.Reasons, "；"), r.Error, r.SQL})
	}
	w.Flush()
	return w.Error()
}

// writeCallsites 写覆盖缺口：连库测试没执行过的数据库调用点，它们发出的 SQL 没被采到，第一层测不到。
func writeCallsites(b *strings.Builder, c *callsiteOutput) {
	fmt.Fprintf(b, "### 覆盖缺口\n\n代码里有 %d 个数据库调用点（真正把 SQL 发给数据库的调用），连库测试执行过 %d 个，%d 个没执行过。按包统计（前 20 个包）：\n\n",
		c.Total, c.Covered, c.Total-c.Covered)
	pkgs := sortedKeys(c.Missing)
	sort.SliceStable(pkgs, func(i, j int) bool { return len(c.Missing[pkgs[i]]) > len(c.Missing[pkgs[j]]) })
	b.WriteString("| 包 | 没执行过的调用点 | 例子 |\n| --- | --- | --- |\n")
	for i, pkg := range pkgs {
		if i >= 20 {
			break
		}
		list := c.Missing[pkg]
		examples := make([]string, 0, 4)
		for _, site := range list[:min(len(list), 4)] {
			examples = append(examples, fmt.Sprintf("%s（%d 行）", site.Function, site.Line))
		}
		fmt.Fprintf(b, "| %s | %d | %s |\n", pkg, len(list), cell(strings.Join(examples, "、")))
	}
	b.WriteString("\n完整清单在 callsites.json。\n\n")
}

// apisweepReport 是接口巡检报告里这里用到的部分（完整格式见 internal/test/apisweep）。
type apisweepReport struct {
	Ops []struct {
		Op       string `json:"op"`
		OK       bool   `json:"ok"`
		Expected string `json:"expected"`
	} `json:"ops"`
	Calls []struct {
		Op         string  `json:"op"`
		Variant    string  `json:"variant"`
		Statements int     `json:"statements"`
		Millis     float64 `json:"millis"`
	} `json:"calls"`
}

// statementsShown 是报告里列出的「一次请求发出语句最多」的调用数。
const statementsShown = 15

// writeAPISweep 写接口巡检的汇总：调通了多少接口，一次请求发出语句最多的调用（多半是循环里逐条查）。
func writeAPISweep(b *strings.Builder, r *apisweepReport) {
	passed, expected := 0, 0
	for _, op := range r.Ops {
		if op.OK {
			passed++
		} else if op.Expected != "" {
			expected++
		}
	}
	fmt.Fprintf(b, "### 接口巡检\n\n%d 个接口，调通 %d 个，写明原因调不通 %d 个，其余 %d 个（清单见 apisweep.md）。一次请求发出语句最多的调用：\n\n",
		len(r.Ops), passed, expected, len(r.Ops)-passed-expected)
	calls := r.Calls
	sort.SliceStable(calls, func(i, j int) bool { return calls[i].Statements > calls[j].Statements })
	b.WriteString("| 接口 | 填法 | 语句数 | 耗时 ms |\n| --- | --- | --- | --- |\n")
	for i, c := range calls {
		if i >= statementsShown || c.Statements == 0 {
			break
		}
		fmt.Fprintf(b, "| `%s` | %s | %d | %.1f |\n", c.Op, c.Variant, c.Statements, c.Millis)
	}
	b.WriteString("\n")
}

func writeBench(b *strings.Builder, o *benchOutput) {
	fmt.Fprintf(b, "## 三、第二层：热点语句耗时分布\n\n%d 种前台语句（落在甲、乙、丙类表上，按第一层耗时从高到低取），用时 %.0f 分钟。%s。并发下的耗时包含排队等连接、等锁的时间；写语句并发时会互相等同一行的锁。\n\n",
		len(o.Results), o.Seconds/60, o.ColdNote)
	b.WriteString("| 函数 | 变体 | 冷缓存 ms | 1 并发 p50/p95/p99 | 16 并发 p95 | 64 并发 p95 | 64 并发每秒 |\n| --- | --- | --- | --- | --- | --- | --- |\n")
	for _, r := range o.Results {
		if r.Error != "" {
			fmt.Fprintf(b, "| %s | %s | 出错：%s | | | | |\n", r.Caller, r.Variant, cell(r.Error))
			continue
		}
		cols := []string{"", "", "", ""}
		for _, l := range r.Levels {
			switch l.Workers {
			case 1:
				cols[0] = fmt.Sprintf("%.1f / %.1f / %.1f", l.P50, l.P95, l.P99)
			case 16:
				cols[1] = fmt.Sprintf("%.1f", l.P95)
			case 64:
				cols[2], cols[3] = fmt.Sprintf("%.1f", l.P95), fmt.Sprintf("%.0f", l.QPS)
			}
		}
		fmt.Fprintf(b, "| %s | %s | %.1f | %s | %s | %s | %s |\n", r.Caller, r.Variant, r.ColdMS, cols[0], cols[1], cols[2], cols[3])
	}
	b.WriteString("\n")
}

func writeScenario(b *strings.Builder, s *scenarioOutput) {
	b.WriteString("## 四、第三层：场景\n\n### 混合并发（列表 40%、详情 30%、写入 20%、更新 10%）\n\n每一类在落到甲、乙、丙类表上的全部前台语句里均匀挑（各功能被用到的机会相同），包括第一层判红的语句。\n\n")
	b.WriteString("写入和更新都在事务里执行后回滚（写入换新编号）；同一条写语句被几个连接同时执行时会等同一个唯一键的锁。CPU 是数据库容器的占用，每 10 秒取一次，100% 为一个核。\n\n")
	b.WriteString("| 并发 | 每秒 | 类别 | 次数 | 出错 | p50 | p95 | p99 | 最长 | 最多同时等锁 | CPU 平均 / 最高 |\n| --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- |\n")
	var errorLines []string
	for _, m := range s.Mixed {
		for _, c := range m.Categories {
			fmt.Fprintf(b, "| %d | %.0f | %s | %d | %d | %.1f | %.1f | %.1f | %.1f | %d | %s |\n", m.Workers, m.TPS, c.Category, c.Runs, c.Errors,
				c.P50, c.P95, c.P99, c.Max, m.LockWaits, cpuSummary(m.CPU))
			if len(c.ErrorKinds) > 0 {
				errorLines = append(errorLines, fmt.Sprintf("%d 并发%s：%s", m.Workers, c.Category, strings.Join(c.ErrorKinds, "；")))
			}
		}
	}
	writeList(b, "出错原因", "条", errorLines)
	if iso := s.Isolation; iso != nil {
		fmt.Fprintf(b, "\n### 大租户压小租户\n\n压力：大租户 64 个连接跑%s；压力语句自己 p95 %.0f ms、每秒 %.0f 次、出错 %d 次。小租户 4 个连接：\n\n",
			iso.PressureBy, iso.Pressure.P95, iso.Pressure.QPS, iso.Pressure.Errors)
		b.WriteString("| 类别 | 单独跑 p50 / p95 | 有压力时 p50 / p95 |\n| --- | --- | --- |\n")
		under := map[string]catStats{}
		for _, c := range iso.UnderLoad {
			under[c.Category] = c
		}
		for _, c := range iso.Baseline {
			u := under[c.Category]
			fmt.Fprintf(b, "| %s | %.1f / %.1f | %.1f / %.1f |\n", c.Category, c.P50, c.P95, u.P50, u.P95)
		}
	}
	writeOps(b, "保留期清理（同时大租户 4 个连接在写操作日志）", s.Retention)
	writeOps(b, "导出（按导出任务的做法：每页 500 行、OFFSET 翻页、每页精确计数、超过 5 万行拒绝）", s.Export)
	writeOps(b, "维护（同时样本租户 4 个连接在写操作日志）", s.Maintenance)
	writeOps(b, "建租户和清除大租户（同时样本租户 4 个连接在写操作日志）", s.TenantOps)
	writeList(b, "说明", "条", s.Notes)
}

func writeOps(b *strings.Builder, title string, ops []opResult) {
	if len(ops) == 0 {
		return
	}
	fmt.Fprintf(b, "\n### %s\n\n| 操作 | 秒 | 说明 | 同时的写入：次数 / p99 ms / 最长 ms / 超过 1 秒的次数 |\n| --- | --- | --- | --- |\n", title)
	for _, op := range ops {
		detail := op.Detail
		if op.Error != "" {
			detail += " 出错：" + op.Error
		}
		probe := ""
		if op.ProbeRuns > 0 {
			probe = fmt.Sprintf("%d / %.0f / %.0f / %d", op.ProbeRuns, op.ProbeP99MS, op.ProbeMaxMS, op.ProbeBlocked)
		}
		fmt.Fprintf(b, "| %s | %.2f | %s | %s |\n", op.Name, op.Seconds, cell(detail), probe)
	}
}

func writeTenants(b *strings.Builder, t *tenantsOutput) {
	b.WriteString("\n## 五、多租户\n\n「连接内存」是一个连接跑完全部跨租户语句（直接写了 shared.<表>、经父表扫全部租户分区的语句）后占的内存。\n\n")
	b.WriteString("| 租户数 | 这批用时 分钟 | 建一个租户 ms | 库大小 GB | 数据库对象数 | 租户内规划 p50 / p95 ms | 租户内执行 p50 ms | 跨租户语句数 | 跨租户规划最长 ms | 跨租户执行最长 ms（函数） | 连接内存 MB | 同步分区 秒 |\n")
	b.WriteString("| --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- |\n")
	for _, m := range t.Milestones {
		fmt.Fprintf(b, "| %d | %.0f | %.0f | %.1f | %d | %.2f / %.2f | %.2f | %d | %.1f | %.1f（%s） | %.0f | %.1f %s |\n", m.Tenants, m.BatchSeconds/60, m.CreateAvgMS,
			float64(m.DBBytes)/1e9, m.Relations, m.PlanP50MS, m.PlanP95MS, m.ExecP50MS, m.CrossShapes, m.CrossPlanMaxMS, m.CrossExecMaxMS, m.CrossSlowest,
			m.BackendMemoryMB, m.SyncSeconds, m.SyncError)
	}
	for _, m := range t.Milestones {
		if m.CrossSkipped != "" {
			t.Notes = append(t.Notes, fmt.Sprintf("%d 个租户：%s", m.Tenants, m.CrossSkipped))
		}
	}
	writeList(b, "说明", "条", t.Notes)
}

// cpuSummary 把每次取到的 CPU 占用（如 "763.12%"）汇总成「平均 / 最高」。
func cpuSummary(samples []string) string {
	var values []float64
	for _, sample := range samples {
		if v, err := strconv.ParseFloat(strings.TrimSuffix(sample, "%"), 64); err == nil {
			values = append(values, v)
		}
	}
	if len(values) == 0 {
		return ""
	}
	sort.Float64s(values)
	return fmt.Sprintf("%.0f%% / %.0f%%", mean(values), values[len(values)-1])
}
