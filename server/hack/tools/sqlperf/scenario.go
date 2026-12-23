package main

import (
	"context"
	"database/sql"
	"errors"
	"flag"
	"fmt"
	"math/rand/v2"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/lib/pq"
)

const (
	probeWorkers   = 4
	newIDBase      = int64(7_000_000_000_000_000_000)
	retentionBatch = 1000 // systemmaintenance.DatabaseMaintenanceBatchSize
	retentionRuns  = 10   // systemmaintenance.DatabaseMaintenanceMaxBatches：每次定时任务一个事务里最多删 10 批
	exportPage     = 500  // exporttask.exportTaskPageSize
	exportMaxRows  = 50_000
)

// probeInsert 是另一个租户（样本租户）的写入，用来量后台操作有没有挡住别的租户。
const probeInsert = `INSERT INTO sys_log (id, tenant_id, title, method, url, status, user_id, username, created_at)
	VALUES ($1, $2, 'sqlperf.probe', 'POST', '/sqlperf/probe', 1, 0, 'sqlperf', now())`

type catStats struct {
	Category   string   `json:"category"`
	ErrorKinds []string `json:"errorKinds,omitempty"` // 出错最多的几种原因和次数
	latency
}

type mixedResult struct {
	Workers    int        `json:"workers"`
	Seconds    float64    `json:"seconds"`
	TPS        float64    `json:"tps"`
	Categories []catStats `json:"categories"`
	LockWaits  int        `json:"lockWaitsMax"`
	CPU        []string   `json:"cpu"`
}

type isolationResult struct {
	Baseline   []catStats `json:"baseline"`
	UnderLoad  []catStats `json:"underLoad"`
	Pressure   catStats   `json:"pressure"`
	PressureBy string     `json:"pressureBy"`
}

type opResult struct {
	Name         string  `json:"name"`
	Seconds      float64 `json:"seconds"`
	Detail       string  `json:"detail,omitempty"`
	ProbeMaxMS   float64 `json:"probeMaxMs"`
	ProbeP99MS   float64 `json:"probeP99Ms"`
	ProbeRuns    int     `json:"probeRuns"`
	ProbeBlocked int     `json:"probeBlockedOver1s"`
	Error        string  `json:"error,omitempty"`
}

type scenarioOutput struct {
	StartedAt   time.Time        `json:"startedAt"`
	Seconds     float64          `json:"seconds"`
	Mixed       []mixedResult    `json:"mixed"`
	Isolation   *isolationResult `json:"isolation"`
	Retention   []opResult       `json:"retention"`
	Export      []opResult       `json:"export"`
	Maintenance []opResult       `json:"maintenance"`
	TenantOps   []opResult       `json:"tenantOps"`
	Notes       []string         `json:"notes"`
}

type scenarioEnv struct {
	db     *sql.DB
	opt    options
	big    []benchItem
	small  []benchItem
	nextID atomic.Int64
	out    *scenarioOutput
}

// rollbackSteps 是不留下数据改动的几步：混合并发执行完就回滚，大租户压小租户只读。
var rollbackSteps = map[string]bool{"mixed": true, "isolation": true}

// changesData 判断选中的几步里有没有会改数据的（only 为空时全跑）。有才复制大库，在副本上跑；没有就直接用大库，省下复制的几分钟。
func changesData(only string) bool {
	if only == "" {
		return true
	}
	for _, step := range strings.Split(only, ",") {
		if !rollbackSteps[step] {
			return true
		}
	}
	return false
}

func runScenario(ctx context.Context, opt options, args []string) error {
	fs := flag.NewFlagSet("scenario", flag.ExitOnError)
	mixedFor := fs.Duration("mixed", 5*time.Minute, "混合并发每档跑多久")
	purge := fs.Bool("purge", true, "最后清除大租户（在大库的副本上做，大库不受影响）")
	only := fs.String("only", "", "只跑这几步，逗号分隔：mixed、isolation、retention、export、maintenance、tenant")
	if err := fs.Parse(args); err != nil {
		return err
	}
	target := bigDB
	if changesData(*only) {
		dropClone, err := cloneBigDB(ctx, opt)
		if err != nil {
			return err
		}
		defer dropClone()
		target = scenarioDB
	}
	big, err := benchItems(ctx, opt, 0)
	if err != nil {
		return err
	}
	db, err := openDB(opt, target, 80)
	if err != nil {
		return err
	}
	defer db.Close()
	env := &scenarioEnv{db: db, opt: opt, big: big, out: &scenarioOutput{StartedAt: time.Now()}}
	env.nextID.Store(newIDBase)
	if env.small, err = rebind(ctx, db, big, sampleTenant); err != nil {
		return err
	}
	steps := []struct {
		key, name string
		run       func(context.Context) error
	}{
		{"mixed", "混合并发", func(ctx context.Context) error { return env.mixed(ctx, *mixedFor) }},
		{"isolation", "大租户压小租户", env.isolation},
		{"retention", "保留期清理", env.retention},
		{"export", "导出", env.export},
		{"maintenance", "维护", env.maintenance},
		{"tenant", "建租户和清除大租户", func(ctx context.Context) error { return env.tenantOps(ctx, *purge) }},
	}
	for _, step := range steps {
		if *only != "" && !strings.Contains(","+*only+",", ","+step.key+",") {
			continue
		}
		logf("第三层：%s", step.name)
		if err = step.run(ctx); err != nil {
			env.out.Notes = append(env.out.Notes, fmt.Sprintf("%s 没跑完：%v", step.name, err))
			logf("%s 没跑完：%v", step.name, err)
		}
		_ = writeJSON(opt.path("scenario.json"), env.out)
	}
	env.out.Notes = append(env.out.Notes, "恢复大租户没有测：恢复走租户备份的整套流程（读备份文件、逐表写回），不是单条 SQL，要另做")
	env.out.Seconds = time.Since(env.out.StartedAt).Seconds()
	return writeJSON(opt.path("scenario.json"), env.out)
}

// rebind 把同样的语句按另一个租户换参数（编号从那个租户的数据里取）。
func rebind(ctx context.Context, db *sql.DB, items []benchItem, tenant string) ([]benchItem, error) {
	catalog, err := loadCatalog(ctx, db)
	if err != nil {
		return nil, err
	}
	b := newBinder(db, catalog, tenant)
	out := make([]benchItem, 0, len(items))
	for _, it := range items {
		if it.result.Kind == "SELECT" {
			out = append(out, benchItem{p: b.prepare(ctx, it.p.shape), result: it.result})
		}
	}
	return out, nil
}

func category(it benchItem) string {
	upper := strings.ToUpper(it.p.sql)
	switch it.result.Kind {
	case "SELECT":
		if strings.Contains(upper, " LIMIT ") && strings.Contains(upper, " ORDER BY ") && !strings.Contains(upper, `"ID"=$`) {
			return "列表"
		}
		return "详情"
	case "INSERT":
		if len(it.p.insertIDs) == 1 {
			return "写入"
		}
	case "UPDATE":
		return "更新"
	}
	return ""
}

var mixWeights = map[string]int{"列表": 40, "详情": 30, "写入": 20, "更新": 10}

// mixed：按读写比例在 16 和 64 并发下各跑一段时间；写入和更新都在事务里执行后回滚（写入换新编号）。写入不提交：
// 采到的写语句除编号外参数固定，提交后同一条再执行就撞用户名之类的唯一约束，测的是工具重复插入而不是写入性能；
// 提交本身的耗时由别的场景里另一个租户的持续写入量。每一类里在前台热点语句中均匀挑，不偏向慢的（第二层才专挑慢的）。
func (e *scenarioEnv) mixed(ctx context.Context, d time.Duration) error {
	groups := map[string][]benchItem{}
	for _, it := range e.big {
		if c := category(it); c != "" {
			groups[c] = append(groups[c], it)
		}
	}
	for _, workers := range []int{16, 64} {
		stats, seconds, lockMax, cpu := e.runMix(ctx, bigTenant, groups, workers, d)
		total := 0
		for _, s := range stats {
			total += s.Runs
		}
		e.out.Mixed = append(e.out.Mixed, mixedResult{Workers: workers, Seconds: seconds, TPS: float64(total) / seconds, Categories: stats,
			LockWaits: lockMax, CPU: cpu})
	}
	return nil
}

func (e *scenarioEnv) runMix(ctx context.Context, tenant string, groups map[string][]benchItem, workers int, d time.Duration) ([]catStats, float64, int, []string) {
	var cats []string
	totalWeight := 0
	for c, items := range groups {
		if len(items) > 0 && mixWeights[c] > 0 {
			cats = append(cats, c)
			totalWeight += mixWeights[c]
		}
	}
	sort.Strings(cats)
	rec := newRecorder()
	stopMonitor := make(chan struct{})
	var lockMax atomic.Int64
	var cpu []string
	var monitor sync.WaitGroup
	monitor.Go(func() { cpu = e.monitor(ctx, stopMonitor, &lockMax) })
	deadline := time.Now().Add(d)
	started := time.Now()
	var wg sync.WaitGroup
	for w := range workers {
		wg.Go(func() {
			rnd := rand.New(rand.NewPCG(uint64(w)+1, uint64(time.Now().UnixNano())))
			for time.Now().Before(deadline) && ctx.Err() == nil {
				c := pickCategory(rnd, cats, totalWeight)
				it := groups[c][rnd.IntN(len(groups[c]))]
				statement, args := it.p.build(it.result.Variant, rnd)
				if c == "写入" {
					args[it.p.insertIDs[0]] = e.nextID.Add(1)
				}
				dur, err := runOnce(ctx, e.db, tenant, statement, args, false)
				rec.add(c, dur, err)
			}
		})
	}
	wg.Wait()
	close(stopMonitor)
	monitor.Wait()
	return rec.stats(workers), time.Since(started).Seconds(), int(lockMax.Load()), cpu
}

func pickCategory(rnd *rand.Rand, cats []string, totalWeight int) string {
	n := rnd.IntN(totalWeight)
	for _, c := range cats {
		if n < mixWeights[c] {
			return c
		}
		n -= mixWeights[c]
	}
	return cats[len(cats)-1]
}

// monitor 每 2 秒数一次在等锁的连接，每 10 秒取一次容器 CPU。
func (e *scenarioEnv) monitor(ctx context.Context, stop <-chan struct{}, lockMax *atomic.Int64) []string {
	var cpu []string
	tick := time.NewTicker(2 * time.Second)
	defer tick.Stop()
	for i := 0; ; i++ {
		select {
		case <-stop:
			return cpu
		case <-tick.C:
		}
		var waiting int64
		_ = e.db.QueryRowContext(ctx, "SELECT count(*) FROM pg_stat_activity WHERE wait_event_type = 'Lock'").Scan(&waiting)
		if waiting > lockMax.Load() {
			lockMax.Store(waiting)
		}
		if i%5 == 0 {
			cpu = append(cpu, dockerCPU(ctx, e.opt.container))
		}
	}
}

// isolation：小租户（样本租户）正常读，先单独跑，再和大租户 64 个连接的重查询（两个字的关键字、最深页）一起跑。
func (e *scenarioEnv) isolation(ctx context.Context) error {
	if len(e.small) == 0 {
		return fmt.Errorf("没有可用的小租户语句")
	}
	smallGroups := map[string][]benchItem{}
	for _, it := range e.small {
		smallGroups[category(it)] = append(smallGroups[category(it)], it)
	}
	var heavy []benchItem
	for _, it := range e.big {
		// 两个字的关键字命中远超 1 万条，代码不会先取全部命中行，那种写法不算重查询。
		if it.result.Kind == "SELECT" && !isMatchedKeys(it.p.sql) && (it.p.hasLike || offsetRe.MatchString(it.p.sql)) {
			heavy = append(heavy, it)
		}
	}
	if len(heavy) == 0 {
		return fmt.Errorf("没有带关键字或翻页的重查询")
	}
	res := &isolationResult{PressureBy: fmt.Sprintf("%d 种带关键字或翻页的列表语句，关键字换成两个字（ab）、翻页换成最深一页", len(heavy))}
	res.Baseline, _, _, _ = e.runMix(ctx, sampleTenant, smallGroups, probeWorkers, time.Minute)
	pressureRec := newRecorder()
	stop := make(chan struct{})
	var wg sync.WaitGroup
	for w := range 64 {
		wg.Go(func() {
			rnd := rand.New(rand.NewPCG(uint64(w)+100, uint64(time.Now().UnixNano())))
			for {
				select {
				case <-stop:
					return
				default:
				}
				it := heavy[rnd.IntN(len(heavy))]
				variant := "short"
				if !it.p.hasLike {
					variant = "deep-page"
				}
				statement, args := it.p.build(variant, rnd)
				d, err := runOnce(ctx, e.db, bigTenant, statement, args, false)
				pressureRec.add("重查询", d, err)
			}
		})
	}
	res.UnderLoad, _, _, _ = e.runMix(ctx, sampleTenant, smallGroups, probeWorkers, time.Minute)
	close(stop)
	wg.Wait()
	if stats := pressureRec.stats(64); len(stats) > 0 {
		res.Pressure = stats[0]
	}
	e.out.Isolation = res
	return nil
}

// retention：按定时任务的删除语句删大租户操作日志里过了保留期的行，同时量大租户自己的写入。
func (e *scenarioEnv) retention(ctx context.Context) error {
	statement := `WITH victims AS (SELECT ctid FROM sys_log WHERE tenant_id=$1 AND created_at<$2 ORDER BY created_at,ctid FOR UPDATE SKIP LOCKED LIMIT $3)
		DELETE FROM sys_log target USING victims WHERE target.ctid=victims.ctid`
	for _, days := range []int{364, 335} {
		cutoff := time.Now().AddDate(0, 0, -days)
		var pending int64
		if err := e.tenantScalar(ctx, bigTenant, "SELECT count(*) FROM sys_log WHERE created_at < $1", &pending, cutoff); err != nil {
			return err
		}
		res := opResult{Name: fmt.Sprintf("删 %d 天前的操作日志（共 %d 行）", days, pending)}
		var deleted int64
		var runTimes []float64
		started := time.Now()
		probe := e.startProbe(ctx, bigTenant)
		for deleted < pending && time.Since(started) < 3*time.Minute {
			t0 := time.Now()
			n, err := e.retentionRun(ctx, statement, cutoff)
			if err != nil {
				res.Error = err.Error()
				break
			}
			runTimes = append(runTimes, time.Since(t0).Seconds())
			deleted += n
			if n == 0 {
				break
			}
		}
		res.Seconds = time.Since(started).Seconds()
		probe.finish(&res)
		sort.Float64s(runTimes)
		if len(runTimes) > 0 {
			res.Detail = fmt.Sprintf("删了 %d 行，%d 次定时任务（每次一个事务最多 %d 批 × %d 行），每次最慢 %.2f 秒，平均 %.0f 行/秒",
				deleted, len(runTimes), retentionRuns, retentionBatch, runTimes[len(runTimes)-1], float64(deleted)/res.Seconds)
		}
		e.out.Retention = append(e.out.Retention, res)
	}
	e.out.Retention = append(e.out.Retention, e.waitAutovacuum(ctx))
	return nil
}

func (e *scenarioEnv) retentionRun(ctx context.Context, statement string, cutoff time.Time) (int64, error) {
	tx, err := beginTenantTx(ctx, e.db, bigTenant, time.Minute)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback() //nolint:errcheck // 提交后是空操作
	var total int64
	for range retentionRuns {
		result, err := tx.ExecContext(ctx, statement, bigTenant, cutoff, retentionBatch)
		if err != nil {
			return total, err
		}
		n, _ := result.RowsAffected()
		total += n
		if n < retentionBatch {
			break
		}
	}
	return total, tx.Commit()
}

// waitAutovacuum 删完后看自动清理多久处理死行（最多等 5 分钟）。
func (e *scenarioEnv) waitAutovacuum(ctx context.Context) opResult {
	res := opResult{Name: "删除后等自动清理（autovacuum）"}
	query := `SELECT n_dead_tup, n_live_tup, coalesce(last_autovacuum::text, '') FROM pg_stat_user_tables WHERE schemaname = $1 AND relname = 'sys_log'`
	var dead, live int64
	var before, last string
	_ = e.db.QueryRowContext(ctx, query, tenantSchema(bigTenant)).Scan(&dead, &live, &before)
	started := time.Now()
	for time.Since(started) < 5*time.Minute {
		_ = e.db.QueryRowContext(ctx, query, tenantSchema(bigTenant)).Scan(&dead, &live, &last)
		if last != before {
			res.Seconds = time.Since(started).Seconds()
			res.Detail = fmt.Sprintf("%.0f 秒后自动清理跑完，剩 %d 死行", res.Seconds, dead)
			return res
		}
		time.Sleep(10 * time.Second)
	}
	res.Seconds = time.Since(started).Seconds()
	res.Detail = fmt.Sprintf("等了 5 分钟自动清理没有跑：死行 %d、活行 %d（默认死行超过活行的 20%% 才触发）", dead, live)
	return res
}

// export：按导出任务的做法（每页 500 行、按 OFFSET 翻页、每页精确计数、超过 5 万行拒绝）导出大租户的操作日志。
func (e *scenarioEnv) export(ctx context.Context) error {
	count := `SELECT COUNT(1) FROM sys_log AS l WHERE l.tenant_id=$1 AND l.created_at >= $2 AND l.created_at <= $3`
	page := `SELECT l.id, l.title, l.method, l.url, l.ip, l.user_agent, l.status, l.duration, l.user_id, l.username, l.created_at
		FROM sys_log AS l WHERE l.tenant_id=$1 AND l.created_at >= $2 AND l.created_at <= $3 ORDER BY l.created_at DESC, l.id DESC LIMIT 500 OFFSET $4`
	end := time.Now().Add(time.Hour)
	res := opResult{Name: "不带筛选导出全部操作日志"}
	var total int64
	t0 := time.Now()
	err := e.tenantScalar(ctx, bigTenant, count, &total, bigTenant, time.Time{}, end)
	res.Seconds = time.Since(t0).Seconds()
	res.Detail = fmt.Sprintf("第一页精确计数 %d 行，没超过 %d 行，可以导出", total, exportMaxRows)
	if total > exportMaxRows {
		res.Detail = fmt.Sprintf("第一页精确计数 %d 行，超过 %d 行，导出被拒绝", total, exportMaxRows)
	}
	if err != nil {
		res.Error = err.Error()
	}
	e.out.Export = append(e.out.Export, res)
	// 找一个时间点，从它到现在正好不到 5 万行；行数本来就不够时从最早的开始。
	var begin time.Time
	if err = e.tenantScalar(ctx, bigTenant, "SELECT coalesce((SELECT created_at FROM sys_log ORDER BY created_at DESC OFFSET $1 LIMIT 1), timestamptz '2000-01-01')",
		&begin, exportMaxRows-exportPage); err != nil {
		return err
	}
	res = opResult{Name: fmt.Sprintf("按时间筛到不到 %d 行再导出", exportMaxRows)}
	var slowest float64
	t0 = time.Now()
	for offset := 0; offset < exportMaxRows; offset += exportPage {
		p0 := time.Now()
		if err = e.tenantScalar(ctx, bigTenant, count, &total, bigTenant, begin, end); err != nil {
			res.Error = err.Error()
			break
		}
		if _, err = runOnce(ctx, e.db, bigTenant, page, []any{bigTenant, begin, end, offset}, false); err != nil {
			res.Error = err.Error()
			break
		}
		slowest = max(slowest, time.Since(p0).Seconds())
	}
	res.Seconds = time.Since(t0).Seconds()
	res.Detail = fmt.Sprintf("%d 行、%d 页，最慢一页（计数 + 取页）%.2f 秒", total, exportMaxRows/exportPage, slowest)
	e.out.Export = append(e.out.Export, res)
	return nil
}

// maintenance：大租户操作日志分区上的 ANALYZE、VACUUM，父表上加列、加索引，同时量样本租户的写入有没有被挡住。
func (e *scenarioEnv) maintenance(ctx context.Context) error {
	partition := pq.QuoteIdentifier(tenantSchema(bigTenant)) + ".sys_log"
	ops := []struct{ name, sql string }{
		{"ANALYZE 大租户操作日志分区", "ANALYZE " + partition},
		{"VACUUM 大租户操作日志分区", "VACUUM " + partition},
		{"父表加可空列（全部分区）", "ALTER TABLE shared.sys_log ADD COLUMN sqlperf_tmp integer"},
		{"父表删列", "ALTER TABLE shared.sys_log DROP COLUMN sqlperf_tmp"},
		{"父表加带默认值的非空列", "ALTER TABLE shared.sys_log ADD COLUMN sqlperf_tmp2 integer NOT NULL DEFAULT 0"},
		{"父表删列", "ALTER TABLE shared.sys_log DROP COLUMN sqlperf_tmp2"},
		{"父表加索引（每个分区都建）", "CREATE INDEX sqlperf_tmp_idx ON shared.sys_log (title)"},
		{"删索引", "DROP INDEX shared.sqlperf_tmp_idx"},
	}
	for _, op := range ops {
		res := opResult{Name: op.name}
		probe := e.startProbe(ctx, sampleTenant)
		t0 := time.Now()
		if _, err := e.db.ExecContext(ctx, op.sql); err != nil {
			res.Error = err.Error()
		}
		res.Seconds = time.Since(t0).Seconds()
		probe.finish(&res)
		e.out.Maintenance = append(e.out.Maintenance, res)
	}
	return nil
}

// tenantOps：在已有大租户时建一个新租户；最后清除大租户（逐表删分区），同时量样本租户的写入。
func (e *scenarioEnv) tenantOps(ctx context.Context, purge bool) error {
	res := opResult{Name: "建一个新租户（104 张表的分区）"}
	probe := e.startProbe(ctx, sampleTenant)
	t0 := time.Now()
	if err := createTenant(ctx, e.db, "perf_new"); err != nil {
		res.Error = err.Error()
	}
	res.Seconds = time.Since(t0).Seconds()
	probe.finish(&res)
	e.out.TenantOps = append(e.out.TenantOps, res)
	if !purge {
		return nil
	}
	setup := `UPDATE public.tenant SET deleted_at = now(), archive_status = 'purging', archived_at = now() - interval '1 day',
			purge_after = now() - interval '1 second' WHERE id = $1;
		INSERT INTO public.tenant_backup_record (id, tenant_id, type, status) VALUES ('sqlperf_archive', $1, 'archive', 'success')`
	if _, err := e.db.ExecContext(ctx, strings.ReplaceAll(setup, "$1", pq.QuoteLiteral(bigTenant))); err != nil {
		return fmt.Errorf("把大租户设成待清除：%w", err)
	}
	rows, err := e.db.QueryContext(ctx, `SELECT c.relname, pg_total_relation_size(c.oid) FROM pg_class c WHERE c.relnamespace = to_regnamespace($1) AND c.relkind = 'r' ORDER BY 2 DESC`,
		tenantSchema(bigTenant))
	if err != nil {
		return err
	}
	var tables []string
	for rows.Next() {
		var name string
		var size int64
		if rows.Scan(&name, &size) == nil {
			tables = append(tables, name)
		}
	}
	rows.Close()
	res = opResult{Name: fmt.Sprintf("清除大租户（逐表删 %d 个分区）", len(tables))}
	probe = e.startProbe(ctx, sampleTenant)
	var slowest float64
	slowestName := ""
	t0 = time.Now()
	for _, name := range tables {
		p0 := time.Now()
		if _, err = e.db.ExecContext(ctx, "SELECT public.vogo_drop_tenant_partition($1, $2)", bigTenant, name); err != nil {
			res.Error = fmt.Sprintf("%s：%v", name, err)
			break
		}
		if d := time.Since(p0).Seconds(); d > slowest {
			slowest, slowestName = d, name
		}
	}
	res.Seconds = time.Since(t0).Seconds()
	res.Detail = fmt.Sprintf("最慢的一张是 %s，%.2f 秒", slowestName, slowest)
	probe.finish(&res)
	e.out.TenantOps = append(e.out.TenantOps, res)
	return nil
}

func (e *scenarioEnv) tenantScalar(ctx context.Context, tenant, query string, dest any, args ...any) error {
	tx, err := beginTenantTx(ctx, e.db, tenant, 10*time.Minute)
	if err != nil {
		return err
	}
	defer tx.Rollback() //nolint:errcheck // 只读
	return tx.QueryRowContext(ctx, query, args...).Scan(dest)
}

// probe 是几条连接不停地往某个租户的操作日志里写，量后台操作期间写入要等多久。
type probe struct {
	stop chan struct{}
	wg   sync.WaitGroup
	rec  *recorder
}

func (e *scenarioEnv) startProbe(ctx context.Context, tenant string) *probe {
	p := &probe{stop: make(chan struct{}), rec: newRecorder()}
	for range probeWorkers {
		p.wg.Go(func() {
			for {
				select {
				case <-p.stop:
					return
				default:
				}
				d, err := runOnce(ctx, e.db, tenant, probeInsert, []any{e.nextID.Add(1), tenant}, true)
				p.rec.add("probe", d, err)
				time.Sleep(20 * time.Millisecond)
			}
		})
	}
	return p
}

func (p *probe) finish(res *opResult) {
	close(p.stop)
	p.wg.Wait()
	stats := p.rec.stats(probeWorkers)
	if len(stats) == 0 {
		return
	}
	res.ProbeMaxMS, res.ProbeP99MS, res.ProbeRuns = stats[0].Max, stats[0].P99, stats[0].Runs
	for _, d := range p.rec.durations["probe"] {
		if d > 1000 {
			res.ProbeBlocked++
		}
	}
	// 出错的探针写入（等锁超时报 57014 等）也算被挡住：只看成功的写入，被挡到超时的那些就从报告里消失了。
	// 出错的写入耗时也记在 durations 里，超过 1 秒的已经数过一次，这里只补上不到 1 秒就出错的。
	for _, d := range p.rec.failed["probe"] {
		if d <= 1000 {
			res.ProbeBlocked++
		}
	}
}

// recorder 按类别收集耗时。
type recorder struct {
	mu sync.Mutex
	// durations 是每一类所有尝试的耗时（成功和出错的都有），failed 只有出错的那些：出错的也要进耗时统计，
	// 被挡住直到超时的语句才不会从报告里消失；某一类全部出错时这一类也照样列出。
	durations  map[string][]float64
	failed     map[string][]float64
	errors     map[string]int
	errorKinds map[string]map[string]int
	started    time.Time
}

const errorKindsShown = 3 // 每一类报告里列出的出错原因种数

func newRecorder() *recorder {
	return &recorder{durations: map[string][]float64{}, failed: map[string][]float64{}, errors: map[string]int{}, errorKinds: map[string]map[string]int{}, started: time.Now()}
}

func (r *recorder) add(cat string, d time.Duration, err error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.durations[cat] = append(r.durations[cat], ms(d))
	if err != nil {
		r.errors[cat]++
		r.failed[cat] = append(r.failed[cat], ms(d))
		if r.errorKinds[cat] == nil {
			r.errorKinds[cat] = map[string]int{}
		}
		r.errorKinds[cat][errorKind(err)]++
	}
}

func (r *recorder) stats(workers int) []catStats {
	r.mu.Lock()
	defer r.mu.Unlock()
	elapsed := time.Since(r.started).Seconds()
	var out []catStats
	for _, cat := range sortedKeys(r.durations) {
		d := append([]float64(nil), r.durations[cat]...)
		sort.Float64s(d)
		succeeded := len(d) - r.errors[cat]
		out = append(out, catStats{Category: cat, ErrorKinds: topKinds(r.errorKinds[cat], errorKindsShown), latency: latency{Workers: workers, Runs: len(d), Errors: r.errors[cat],
			P50: percentile(d, 0.5), P95: percentile(d, 0.95), P99: percentile(d, 0.99), Max: d[len(d)-1], QPS: float64(succeeded) / elapsed}})
	}
	return out
}

// errorKind 把错误归成一类：数据库错误取错误码和不带具体取值的说明，其余取错误文字的前 80 个字符。
func errorKind(err error) string {
	var pqErr *pq.Error
	if errors.As(err, &pqErr) {
		return fmt.Sprintf("%s %s", pqErr.Code, pqErr.Message)
	}
	text := err.Error()
	if runes := []rune(text); len(runes) > 80 {
		text = string(runes[:80])
	}
	return text
}

// topKinds 按次数从多到少取前 n 种，写成「原因（次数）」。
func topKinds(kinds map[string]int, n int) []string {
	names := sortedKeys(kinds)
	sort.SliceStable(names, func(i, j int) bool { return kinds[names[i]] > kinds[names[j]] })
	if len(names) > n {
		names = names[:n]
	}
	out := make([]string, 0, len(names))
	for _, name := range names {
		out = append(out, fmt.Sprintf("%s（%d 次）", name, kinds[name]))
	}
	return out
}
