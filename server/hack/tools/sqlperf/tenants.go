package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"flag"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/lib/pq"

	"vogo/internal/test/sqlrecord"
)

const (
	tenantRowsEach = 20  // 每个租户每张表从样本租户复制多少行
	planningShapes = 300 // 量规划时间用的语句数
	// crossMemoryCapMB：跨租户语句会让一个连接缓存全部分区的结构信息，内存随租户数线性涨；
	// 推算超过这个数就不跑（性能容器所在的 Docker 虚拟机只有 8 GB）。
	crossMemoryCapMB = 2048
	tenantIDPattern  = "perf_t_%d"
)

type tenantMilestone struct {
	Tenants          int     `json:"tenants"`
	BatchSeconds     float64 `json:"batchSeconds"`
	CreateAvgMS      float64 `json:"createAvgMs"` // 最后 50 个租户平均每个建分区的耗时
	DBBytes          int64   `json:"dbBytes"`
	Relations        int64   `json:"relations"`
	PlanP50MS        float64 `json:"planP50Ms"`
	PlanP95MS        float64 `json:"planP95Ms"`
	ExecP50MS        float64 `json:"execP50Ms"`
	CrossShapes      int     `json:"crossShapes"`
	CrossPlanMaxMS   float64 `json:"crossPlanMaxMs"`
	CrossExecMaxMS   float64 `json:"crossExecMaxMs"`
	CrossSlowest     string  `json:"crossSlowest"`
	BackendMemoryMB  float64 `json:"backendMemoryMb"`
	CrossSkipped     string  `json:"crossSkipped,omitempty"`
	SyncSeconds      float64 `json:"syncSeconds"`
	SyncError        string  `json:"syncError,omitempty"`
	PlanningMeasured int     `json:"planningMeasured"`
}

type tenantsOutput struct {
	StartedAt  time.Time         `json:"startedAt"`
	Seconds    float64           `json:"seconds"`
	Milestones []tenantMilestone `json:"milestones"`
	Notes      []string          `json:"notes"`
}

func runTenants(ctx context.Context, opt options, args []string) error {
	fs := flag.NewFlagSet("tenants", flag.ExitOnError)
	targets := fs.String("targets", "100,500", "在租户数到这些值时各量一次（默认 100、500，2026-12-15 定；更多租户按这两档推算）")
	dropBig := fs.Bool("drop-big", false, "先删掉大租户库腾出磁盘（大库默认保留复用，磁盘不够时才用）")
	resume := fs.Bool("resume", false, "接着上次的租户库往下跑：不重建库，已量完的档位跳过，没量完的档位补量")
	if err := fs.Parse(args); err != nil {
		return err
	}
	marks := parseMarks(*targets)
	db, out, created, err := openTenantsDB(ctx, opt, *dropBig, *resume)
	if err != nil {
		return err
	}
	defer db.Close()
	tables, err := partitionTables(ctx, db, sampleTenant)
	if err != nil {
		return err
	}
	for _, mark := range marks {
		prev, existing := milestoneAround(out, mark)
		if mark < created || (existing != nil && existing.PlanningMeasured > 0) {
			continue
		}
		m := tenantMilestone{Tenants: mark}
		if existing != nil {
			m.BatchSeconds, m.CreateAvgMS = existing.BatchSeconds, existing.CreateAvgMS
		}
		if created < mark {
			if m.BatchSeconds, m.CreateAvgMS, err = createTenants(ctx, db, tables, created, mark); err != nil {
				return err
			}
			created = mark
		}
		if prev != nil {
			if estimate := prev.BackendMemoryMB / float64(prev.Tenants) * float64(mark); prev.CrossSkipped != "" || estimate > crossMemoryCapMB {
				m.CrossSkipped = fmt.Sprintf("按上一档（%d 个租户 %.0f MB）推算一个连接要 %.0f MB，超过 %d MB，不跑跨租户语句，免得数据库被内存不足杀掉",
					prev.Tenants, prev.BackendMemoryMB, estimate, crossMemoryCapMB)
			}
		}
		if err = measureMilestone(ctx, opt, db, &m); err != nil {
			out.Notes = append(out.Notes, fmt.Sprintf("%d 个租户时没量完：%v", mark, err))
		} else if existing != nil {
			out.Notes = append(out.Notes, fmt.Sprintf("%d 个租户这一档是接着上次的库补量的", mark))
		}
		out.Milestones = putMilestone(out.Milestones, m)
		_ = writeJSON(opt.path("tenants.json"), out)
	}
	out.Seconds += time.Since(out.StartedAt).Seconds()
	return writeJSON(opt.path("tenants.json"), out)
}

func parseMarks(targets string) []int {
	var marks []int
	for _, part := range strings.Split(targets, ",") {
		var n int
		if _, err := fmt.Sscan(part, &n); err == nil && n > 0 {
			marks = append(marks, n)
		}
	}
	sort.Ints(marks)
	return marks
}

// openTenantsDB 新跑时重建租户库；接着跑时沿用库和上次的 tenants.json，返回库里已建的压测租户数。
func openTenantsDB(ctx context.Context, opt options, dropBig, resume bool) (*sql.DB, *tenantsOutput, int, error) {
	out := &tenantsOutput{Notes: []string{fmt.Sprintf("每个租户建全部分区，再从样本租户每张表复制最多 %d 行", tenantRowsEach)}}
	if resume {
		if err := readJSON(opt.path("tenants.json"), out); err != nil {
			return nil, nil, 0, fmt.Errorf("接着跑要读上次的 tenants.json：%w", err)
		}
	} else {
		if dropBig {
			if err := dropDatabase(ctx, opt, bigDB); err != nil {
				return nil, nil, 0, err
			}
		}
		if err := recreateDB(ctx, opt, tenantsDB); err != nil {
			return nil, nil, 0, err
		}
	}
	out.StartedAt = time.Now()
	db, err := openDB(opt, tenantsDB, 4)
	if err != nil {
		return nil, nil, 0, err
	}
	created := 0
	if resume {
		err = db.QueryRowContext(ctx, `SELECT count(*) FROM public.tenant WHERE id LIKE 'perf\_t\_%'`).Scan(&created)
	} else {
		logf("初始化 %s", tenantsDB)
		err = initDatabase(ctx, opt, db)
	}
	if err != nil {
		_ = db.Close()
		return nil, nil, 0, err
	}
	return db, out, created, nil
}

// createTenants 从第 from+1 个建到第 to 个，返回这一批的总秒数和最后 50 个平均每个建分区的毫秒数。
func createTenants(ctx context.Context, db *sql.DB, tables []string, from, to int) (float64, float64, error) {
	start := time.Now()
	var creates []float64
	for n := from + 1; n <= to; n++ {
		id := fmt.Sprintf(tenantIDPattern, n)
		t0 := time.Now()
		if err := createTenant(ctx, db, id); err != nil {
			return 0, 0, fmt.Errorf("建租户 %s：%w", id, err)
		}
		creates = append(creates, ms(time.Since(t0)))
		if err := copyTenantRows(ctx, db, tables, id); err != nil {
			return 0, 0, fmt.Errorf("给租户 %s 复制数据：%w", id, err)
		}
		if n%500 == 0 {
			logf("多租户：已建 %d 个租户", n)
		}
	}
	if len(creates) > 50 {
		creates = creates[len(creates)-50:]
	}
	return time.Since(start).Seconds(), mean(creates), nil
}

// milestoneAround 找出这一档之前最近量过的一档，以及这一档上次留下的结果（没有就是 nil）。
func milestoneAround(out *tenantsOutput, mark int) (prev, existing *tenantMilestone) {
	for i := range out.Milestones {
		m := &out.Milestones[i]
		switch {
		case m.Tenants == mark:
			existing = m
		case m.Tenants < mark && (prev == nil || m.Tenants > prev.Tenants):
			prev = m
		}
	}
	return prev, existing
}

// putMilestone 返回替换掉同一档旧结果（或追加）后的新列表。
func putMilestone(list []tenantMilestone, m tenantMilestone) []tenantMilestone {
	next := make([]tenantMilestone, 0, len(list)+1)
	for _, old := range list {
		if old.Tenants != m.Tenants {
			next = append(next, old)
		}
	}
	next = append(next, m)
	sort.Slice(next, func(i, j int) bool { return next[i].Tenants < next[j].Tenants })
	return next
}

func partitionTables(ctx context.Context, db *sql.DB, tenant string) ([]string, error) {
	rows, err := db.QueryContext(ctx, `SELECT relname FROM pg_class WHERE relnamespace = to_regnamespace($1) AND relkind = 'r' ORDER BY relname`, tenantSchema(tenant))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var names []string
	for rows.Next() {
		var n string
		if err = rows.Scan(&n); err != nil {
			return nil, err
		}
		names = append(names, n)
	}
	return names, rows.Err()
}

// copyTenantRows 把样本租户每张表的前几行复制给新租户（只换租户号，编号不变：主键是租户号加编号）。
func copyTenantRows(ctx context.Context, db *sql.DB, tables []string, tenant string) error {
	var b strings.Builder
	for _, name := range tables {
		cols, err := tableColumns(ctx, db, name)
		if err != nil {
			return err
		}
		exprs := make([]string, len(cols))
		for i, c := range cols {
			exprs[i] = pq.QuoteIdentifier(c)
			if c == "tenant_id" {
				exprs[i] = pq.QuoteLiteral(tenant)
			}
		}
		fmt.Fprintf(&b, "INSERT INTO %s.%s (%s) SELECT %s FROM %s.%s ORDER BY 1 LIMIT %d;\n",
			pq.QuoteIdentifier(tenantSchema(tenant)), pq.QuoteIdentifier(name), quoteIdents(cols), strings.Join(exprs, ", "),
			pq.QuoteIdentifier(tenantSchema(sampleTenant)), pq.QuoteIdentifier(name), tenantRowsEach)
	}
	_, err := db.ExecContext(ctx, b.String())
	return err
}

var columnCache = map[string][]string{}

func tableColumns(ctx context.Context, db *sql.DB, name string) ([]string, error) {
	if cols, ok := columnCache[name]; ok {
		return cols, nil
	}
	var cols pq.StringArray
	err := db.QueryRowContext(ctx, `SELECT ARRAY(SELECT attname FROM pg_attribute WHERE attrelid = ('shared.' || $1)::regclass AND attnum > 0
		AND NOT attisdropped AND attgenerated = '' ORDER BY attnum)`, name).Scan(&cols)
	columnCache[name] = cols
	return cols, err
}

// measureMilestone 量占盘、对象数、租户内语句的规划时间、跨租户（经父表）语句的耗时、同步分区存储过程的耗时。
func measureMilestone(ctx context.Context, opt options, db *sql.DB, m *tenantMilestone) error {
	_ = db.QueryRowContext(ctx, "SELECT pg_database_size(current_database()), (SELECT count(*) FROM pg_class)").Scan(&m.DBBytes, &m.Relations)
	if err := analyzeTables(ctx, opt); err != nil {
		return err
	}
	shapes, err := loadShapes(opt.path("record"))
	if err != nil {
		return err
	}
	catalog, err := loadCatalog(ctx, db)
	if err != nil {
		return err
	}
	b := newBinder(db, catalog, sampleTenant)
	var plans, execs []float64
	for _, s := range shapes {
		if len(plans) >= planningShapes {
			break
		}
		if skipReason(s) != "" || statementKind(s.SQL) != "SELECT" || strings.Contains(s.SQL, "shared.") {
			continue
		}
		p := b.prepare(ctx, s)
		if p.problem != "" {
			continue
		}
		statement, args := p.build("base", nil)
		planMS, execMS, err := explainTimes(ctx, db, sampleTenant, statement, args)
		if err == nil {
			plans, execs = append(plans, planMS), append(execs, execMS)
		}
	}
	m.PlanningMeasured = len(plans)
	sort.Float64s(plans)
	sort.Float64s(execs)
	m.PlanP50MS, m.PlanP95MS, m.ExecP50MS = percentile(plans, 0.5), percentile(plans, 0.95), percentile(execs, 0.5)
	if m.CrossSkipped == "" {
		if err = measureCrossTenant(ctx, db, shapes, catalog, m); err != nil {
			return err
		}
	}
	t0 := time.Now()
	if _, err = db.ExecContext(ctx, "CALL public.vogo_sync_tenant_partitions()"); err != nil {
		m.SyncError = err.Error()
	}
	m.SyncSeconds = time.Since(t0).Seconds()
	return nil
}

// analyzeTables 给样本租户的分区、shared 父表和 public 表收集统计信息，一张表一个短连接。不用整库一条 ANALYZE：
// 那样一个连接要缓存全部分区的结构信息，1000 个租户（64 万个表和索引）时这个连接被内存不足杀掉，整个库跟着重启。
func analyzeTables(ctx context.Context, opt options) error {
	db, err := openDB(opt, tenantsDB, 1)
	if err != nil {
		return err
	}
	defer db.Close()
	db.SetMaxIdleConns(0) // 每条语句用完就断开，连接缓存的分区信息跟着释放
	rows, err := db.QueryContext(ctx, `SELECT format('%I.%I', n.nspname, c.relname)
		  FROM pg_class c JOIN pg_namespace n ON n.oid = c.relnamespace
		 WHERE (n.nspname = $1 AND c.relkind = 'r') OR (n.nspname = 'shared' AND c.relkind = 'p') OR (n.nspname = 'public' AND c.relkind = 'r')
		 ORDER BY 1`, tenantSchema(sampleTenant))
	if err != nil {
		return err
	}
	var names []string
	for rows.Next() {
		var name string
		if err = rows.Scan(&name); err != nil {
			rows.Close()
			return err
		}
		names = append(names, name)
	}
	rows.Close()
	if err = rows.Err(); err != nil {
		return err
	}
	for _, name := range names {
		if _, err = db.ExecContext(ctx, "ANALYZE "+name); err != nil {
			return fmt.Errorf("ANALYZE %s：%w", name, err)
		}
	}
	return nil
}

// measureCrossTenant 跑语句里直接写了 shared.<表> 的语句（经父表，会扫全部租户的分区），在同一个连接上量完再看这个连接占了多少内存。
func measureCrossTenant(ctx context.Context, db *sql.DB, shapes []*sqlrecord.Shape, catalog map[string]*table, m *tenantMilestone) error {
	conn, err := db.Conn(ctx)
	if err != nil {
		return err
	}
	defer conn.Close()
	b := newBinder(db, catalog, "default")
	for _, s := range shapes {
		if skipReason(s) != "" || statementKind(s.SQL) != "SELECT" || !strings.Contains(s.SQL, "shared.") {
			continue
		}
		p := b.prepare(ctx, s)
		if p.problem != "" {
			continue
		}
		statement, args := p.build("base", nil)
		planMS, execMS, err := explainOn(ctx, conn, "default", statement, args)
		if err != nil {
			continue
		}
		m.CrossShapes++
		m.CrossPlanMaxMS = max(m.CrossPlanMaxMS, planMS)
		if execMS > m.CrossExecMaxMS {
			m.CrossExecMaxMS, m.CrossSlowest = execMS, topName(s.Callers)
		}
	}
	var bytes int64
	_ = conn.QueryRowContext(ctx, "SELECT sum(total_bytes) FROM pg_backend_memory_contexts").Scan(&bytes)
	m.BackendMemoryMB = float64(bytes) / 1024 / 1024
	return nil
}

func explainTimes(ctx context.Context, db *sql.DB, tenant, statement string, args []any) (float64, float64, error) {
	conn, err := db.Conn(ctx)
	if err != nil {
		return 0, 0, err
	}
	defer conn.Close()
	return explainOn(ctx, conn, tenant, statement, args)
}

func explainOn(ctx context.Context, conn *sql.Conn, tenant, statement string, args []any) (float64, float64, error) {
	tx, err := conn.BeginTx(ctx, nil)
	if err != nil {
		return 0, 0, err
	}
	defer tx.Rollback() //nolint:errcheck // 只量时间
	setup := fmt.Sprintf(`SET LOCAL ROLE %s; SET LOCAL statement_timeout = 60000;
		SELECT set_config('app.tenant_id', '%s', true), set_config('search_path', '"%s", shared, public, pg_temp', true)`, appRole, tenant, tenantSchema(tenant))
	if _, err = tx.ExecContext(ctx, setup); err != nil {
		return 0, 0, err
	}
	var text string
	if err = tx.QueryRowContext(ctx, "EXPLAIN (ANALYZE, FORMAT JSON) "+statement, args...).Scan(&text); err != nil {
		return 0, 0, err
	}
	var parsed []map[string]any
	if err = json.Unmarshal([]byte(text), &parsed); err != nil || len(parsed) == 0 {
		return 0, 0, fmt.Errorf("读不懂执行计划")
	}
	return number(parsed[0]["Planning Time"]), number(parsed[0]["Execution Time"]), nil
}

func mean(values []float64) float64 {
	if len(values) == 0 {
		return 0
	}
	total := 0.0
	for _, v := range values {
		total += v
	}
	return total / float64(len(values))
}
