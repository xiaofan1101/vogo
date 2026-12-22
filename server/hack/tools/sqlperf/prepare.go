package main

import (
	"context"
	"database/sql"
	"errors"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/lib/pq"
)

const (
	loadChunk    = 1_000_000
	loadWorkers  = 4
	seedLimit    = 2000
	smallMinRows = 1000
	// 估算占盘用的每行字节数（2026-12-14 实测 sys_log 1177、tenant_member 742，其余按 0.5 KB）。
	defaultRowBytes = 500
)

var rowBytes = map[string]int64{"sys_log": 1200, "tenant_member": 750}

type prepareResult struct {
	N          int64        `json:"n"`
	StartedAt  time.Time    `json:"startedAt"`
	Seconds    float64      `json:"seconds"`
	DBBytes    int64        `json:"dbBytes"`
	Tables     []*tablePlan `json:"tables"`
	Tenants    []string     `json:"tenants"`
	LoadedRows int64        `json:"loadedRows"`
}

const seedFunctions = `
CREATE SCHEMA sqlperf_seed;
GRANT USAGE ON SCHEMA sqlperf_seed TO vogo_app;
CREATE FUNCTION sqlperf_seed.u(g bigint, salt int) RETURNS float8 IMMUTABLE PARALLEL SAFE LANGUAGE sql
  AS $$ SELECT (hashint8(g * 1000003 + salt) & 2147483647)::float8 / 2147483648.0 $$;
CREATE FUNCTION sqlperf_seed.shift(g bigint) RETURNS interval IMMUTABLE PARALLEL SAFE LANGUAGE sql
  AS $$ SELECT make_interval(secs => power(sqlperf_seed.u(g, 7), 2) * 31536000) $$;
CREATE FUNCTION sqlperf_seed.ref(g bigint, salt int, base bigint, n bigint) RETURNS bigint IMMUTABLE PARALLEL SAFE LANGUAGE sql
  AS $$ SELECT base + 1 + floor(n * power(sqlperf_seed.u(g, salt), 3))::bigint $$;
CREATE FUNCTION sqlperf_seed.marker(g bigint) RETURNS text IMMUTABLE PARALLEL SAFE LANGUAGE sql
  AS $$ SELECT CASE WHEN g % 10000 = 0 THEN ' kwrare' WHEN g % 100 = 1 THEN ' kwmid' WHEN g % 2 = 0 THEN ' kwcom' ELSE '' END $$;`

func runPrepare(ctx context.Context, opt options, args []string) error {
	fs := flag.NewFlagSet("prepare", flag.ExitOnError)
	n := fs.Int64("n", 10_000_000, "档位基数 N")
	force := fs.Bool("force", false, "大库已装好也删掉重装")
	adopt := fs.Bool("adopt", false, "给已装好、还没有装数记录的大库补记（只认 prepare.json 里同档位的装数）")
	remark := fs.Bool("remark", false, "初始化 SQL 只加了索引这类不影响数据的改动、并已在大库上照样建好时，把装数记录的版本改成当前版本，不重装")
	if err := fs.Parse(args); err != nil {
		return err
	}
	version, err := datasetVersion(opt)
	if err != nil {
		return err
	}
	if *remark {
		return remarkBigDB(ctx, opt, *n, version)
	}
	if !*force {
		reused, err := reuseBigDB(ctx, opt, *n, version, *adopt)
		if err != nil || reused {
			if reused {
				logf("复用已装好的 %s（N=%d）", bigDB, *n)
			}
			return err
		}
	}
	prof, err := loadProfile(opt.profile)
	if err != nil {
		return err
	}
	result := &prepareResult{N: *n, StartedAt: time.Now()}
	// 先删掉上一次的装数记录：装到一半中断时，留着的旧记录档位相同，-adopt 会把装了一半的库补记成当前版本。
	// 装完才重新写，prepare.json 在就说明最近一次装数完整做完了。
	if err = os.Remove(opt.path("prepare.json")); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	if err = recreateDB(ctx, opt, bigDB); err != nil {
		return err
	}
	db, err := openDB(opt, bigDB, loadWorkers+1)
	if err != nil {
		return err
	}
	defer db.Close()
	logf("初始化 %s", bigDB)
	if err = initDatabase(ctx, opt, db); err != nil {
		return err
	}
	result.Tenants = append([]string{bigTenant}, smallTenantIDs()...)
	for _, id := range result.Tenants {
		if err = createTenant(ctx, db, id); err != nil {
			return fmt.Errorf("建租户 %s：%w", id, err)
		}
	}
	plans, err := planTables(ctx, db, prof, *n)
	if err != nil {
		return err
	}
	if err = checkDisk(ctx, opt, plans); err != nil {
		return err
	}
	if err = loadAll(ctx, db, plans); err != nil {
		return err
	}
	if err = vacuumAll(ctx, db, plans); err != nil {
		return err
	}
	for _, name := range sortedKeys(plans) {
		result.Tables = append(result.Tables, plans[name])
	}
	_ = db.QueryRowContext(ctx, "SELECT pg_database_size(current_database())").Scan(&result.DBBytes)
	result.Seconds = time.Since(result.StartedAt).Seconds()
	if err = writeJSON(opt.path("prepare.json"), result); err != nil {
		return err
	}
	return writeDatasetMark(ctx, db, datasetMark{N: *n, Version: version})
}

func smallTenantIDs() []string {
	ids := make([]string, smallTenants)
	for i := range ids {
		ids[i] = smallTenantID(i + 1)
	}
	return ids
}

// planTables 读库结构、复制样本、推断表之间的指向，给每张表定造法并试装。
func planTables(ctx context.Context, db *sql.DB, prof profile, n int64) (map[string]*tablePlan, error) {
	catalog, err := loadCatalog(ctx, db)
	if err != nil {
		return nil, err
	}
	for name := range catalog {
		if _, ok := prof.Tables[name]; !ok {
			return nil, fmt.Errorf("表 %s 没有登记在 profile.yaml", name)
		}
	}
	if _, err = db.ExecContext(ctx, seedFunctions); err != nil {
		return nil, err
	}
	names := sortedKeys(catalog)
	plans := map[string]*tablePlan{}
	for i, name := range names {
		pt := prof.Tables[name]
		t := catalog[name]
		p := &tablePlan{Name: name, Schema: t.Schema, Class: pt.Class, Rows: rowsFor(pt, n), Offset: idBase + int64(i+1)*idTableSpan,
			failedUnique: map[string]bool{}, failedCols: map[string]bool{}, tbl: t}
		// 小租户每张表是大租户的千分之一，至少 1000 行（表本来就不到 1000 行时取全部）：
		// 再少的话多对多关联表的组合不够，唯一约束满足不了。
		p.SmallRows = max(p.Rows/1000, min(p.Rows, smallMinRows))
		p.targetRows, p.targetSmall = p.Rows, p.SmallRows
		if err = copySeed(ctx, db, p); err != nil {
			return nil, fmt.Errorf("复制 %s 的样本：%w", name, err)
		}
		if t.Schema == "public" && (pt.Class == "conf" || !t.HasTenant && pt.Class != "log") {
			p.Skipped = "平台级配置表，不造数"
		}
		plans[name] = p
	}
	refs, err := inferRefs(ctx, db, plans)
	if err != nil {
		return nil, err
	}
	for _, name := range names {
		if err = planCardinality(ctx, db, plans[name], refs[name], plans); err != nil {
			return nil, err
		}
	}
	for _, name := range names {
		if p := plans[name]; p.Skipped == "" {
			p.refs, p.overrides = refs[name], prof.Tables[name].Columns
			repairPlan(ctx, db, p, plans)
			if p.Skipped != "" {
				logf("跳过 %s：%s", name, p.Skipped)
			}
		}
	}
	return plans, nil
}

// copySeed 把样本租户（没有就平台租户、再没有就任意租户）的行复制成样本；一行都没有时按类型造一行。
func copySeed(ctx context.Context, db *sql.DB, p *tablePlan) error {
	src := pq.QuoteIdentifier(p.Schema) + "." + pq.QuoteIdentifier(p.Name)
	seed := "sqlperf_seed." + pq.QuoteIdentifier(p.Name)
	where := "true"
	if p.tbl.HasTenant {
		for _, tenant := range []string{sampleTenant, "default"} {
			var count int64
			if err := db.QueryRowContext(ctx, fmt.Sprintf("SELECT count(*) FROM %s WHERE tenant_id = $1", src), tenant).Scan(&count); err != nil {
				return err
			}
			if count > 0 {
				where = "tenant_id = " + pq.QuoteLiteral(tenant)
				p.SeedSource = tenant
				break
			}
		}
	}
	statement := fmt.Sprintf("CREATE TABLE %s AS SELECT (row_number() OVER () - 1) AS sqlperf_rn, x.* FROM (SELECT * FROM %s WHERE %s ORDER BY 1 LIMIT %d) x",
		seed, src, where, seedLimit)
	if _, err := db.ExecContext(ctx, statement); err != nil {
		return err
	}
	if err := db.QueryRowContext(ctx, "SELECT count(*) FROM "+seed).Scan(&p.SeedRows); err != nil {
		return err
	}
	if p.SeedRows > 0 {
		if p.SeedSource == "" {
			p.SeedSource = "any"
		}
		return nil
	}
	p.SeedSource, p.SeedRows = "synthetic", 1
	cols, values := []string{"sqlperf_rn"}, []string{"0"}
	for i := range p.tbl.Columns {
		c := &p.tbl.Columns[i]
		switch {
		case c.DefExpr != "":
			cols, values = append(cols, c.Name), append(values, c.DefExpr)
		case c.NotNull:
			cols, values = append(cols, c.Name), append(values, genericValue(c))
		}
	}
	_, err := db.ExecContext(ctx, fmt.Sprintf("INSERT INTO %s (%s) SELECT %s", seed, quoteIdents(cols), strings.Join(values, ", ")))
	return err
}

// planCardinality 让该多值的列多值。样本只有几十上千行，照抄会让有索引的列只有那么几个值（合成的样本更是只有一个），
// 查起来一个值命中几十万行，测出来的慢是假的：
//   - 有索引、样本里几乎不重复的列（哈希、外部编号、手机号等）每行拼上行号；
//   - 合成样本的表：单列 CHECK 列出取值的列在取值里轮流取，xxx_id 按名字找它指向的表，其余有索引的文字列每行不同。
func planCardinality(ctx context.Context, db *sql.DB, p *tablePlan, refs map[string]string, plans map[string]*tablePlan) error {
	p.highCard = map[string]bool{}
	synthetic := p.SeedSource == "synthetic"
	if synthetic {
		p.auto = map[string]columnPlan{}
		for col, values := range p.tbl.Enums {
			quoted := make([]string, len(values))
			for i, v := range values {
				quoted[i] = pq.QuoteLiteral(v)
			}
			p.auto[col] = columnPlan{Mode: modeGeneric, Expr: fmt.Sprintf("(ARRAY[%s])[1 + (g %% %d)]", strings.Join(quoted, ", "), len(values))}
		}
		for _, c := range p.tbl.Columns {
			if c.TypName == "int8" && c.Name != "id" && refs[c.Name] == "" {
				if target := refByName(p.Name, c.Name, plans); target != "" {
					refs[c.Name] = target
				}
			}
		}
	}
	for col := range p.tbl.Indexed {
		c := p.tbl.column(col)
		if c == nil || col == "id" || col == "tenant_id" || refs[col] != "" || len(p.tbl.Enums[col]) > 0 || !(isTextType(c) || c.TypName == "int8") {
			continue
		}
		if synthetic {
			p.highCard[col] = isTextType(c)
			continue
		}
		var ratio float64
		if err := db.QueryRowContext(ctx, fmt.Sprintf("SELECT coalesce(count(DISTINCT %[1]s)::float8 / nullif(count(%[1]s), 0), 0) FROM sqlperf_seed.%[2]s",
			pq.QuoteIdentifier(col), pq.QuoteIdentifier(p.Name))).Scan(&ratio); err != nil {
			return err
		}
		if p.SeedRows >= highCardMinSeed && ratio > highCardRatio {
			p.highCard[col] = true
		}
	}
	return nil
}

const (
	highCardMinSeed = 20
	highCardRatio   = 0.8
)

// refByName 按列名找它指向的表：xxx_id 找叫 xxx 或以 _xxx 结尾的表，有几张时取和本表名字前缀最像的；xxx_by 指向员工。
func refByName(tableName, col string, plans map[string]*tablePlan) string {
	if strings.HasSuffix(col, "_by") {
		return "admin_user"
	}
	base, ok := strings.CutSuffix(col, "_id")
	if !ok {
		return ""
	}
	best, bestPrefix := "", -1
	for _, name := range sortedKeys(plans) {
		if name != base && !strings.HasSuffix(name, "_"+base) {
			continue
		}
		prefix := 0
		for prefix < min(len(name), len(tableName)) && name[prefix] == tableName[prefix] {
			prefix++
		}
		if prefix > bestPrefix {
			best, bestPrefix = name, prefix
		}
	}
	return best
}

// inferRefs 按样本数据推断一列指向哪张表：这一列的值大多是那张表样本里的编号。
func inferRefs(ctx context.Context, db *sql.DB, plans map[string]*tablePlan) (map[string]map[string]string, error) {
	var union []string
	for _, name := range sortedKeys(plans) {
		p := plans[name]
		if c := p.tbl.column("id"); c != nil && isIntType(c) && p.SeedSource != "synthetic" {
			union = append(union, fmt.Sprintf("SELECT %s AS tbl, id FROM sqlperf_seed.%s", pq.QuoteLiteral(name), pq.QuoteIdentifier(name)))
		}
	}
	if _, err := db.ExecContext(ctx, "CREATE TABLE sqlperf_seed.all_ids AS "+strings.Join(union, " UNION ALL ")+"; CREATE INDEX ON sqlperf_seed.all_ids (id)"); err != nil {
		return nil, err
	}
	refs := map[string]map[string]string{}
	for _, name := range sortedKeys(plans) {
		p := plans[name]
		refs[name] = map[string]string{}
		for _, c := range p.tbl.Columns {
			if c.Name == "id" || c.TypName != "int8" || p.SeedSource == "synthetic" {
				continue
			}
			target, err := refTarget(ctx, db, name, c.Name)
			if err != nil {
				return nil, err
			}
			if target != "" {
				refs[name][c.Name] = target
			}
		}
	}
	return refs, nil
}

func refTarget(ctx context.Context, db *sql.DB, tableName, col string) (string, error) {
	var total, hits int64
	var target sql.NullString
	err := db.QueryRowContext(ctx, fmt.Sprintf(`
		WITH v AS (SELECT DISTINCT %[1]s AS v FROM sqlperf_seed.%[2]s WHERE %[1]s IS NOT NULL AND %[1]s > 1000000)
		SELECT (SELECT count(*) FROM v), m.tbl, coalesce(m.hits, 0)
		  FROM (SELECT 1) one LEFT JOIN LATERAL (
		       SELECT a.tbl, count(*) AS hits FROM v JOIN sqlperf_seed.all_ids a ON a.id = v.v GROUP BY a.tbl ORDER BY 2 DESC LIMIT 1) m ON true`,
		pq.QuoteIdentifier(col), pq.QuoteIdentifier(tableName))).Scan(&total, &target, &hits)
	if err != nil || total == 0 || !target.Valid || hits*2 < total {
		return "", err
	}
	return target.String, nil
}

type loadJob struct {
	plan     *tablePlan
	tenant   string
	from, to int64
}

func loadJobs(plans map[string]*tablePlan, tenants []string) []loadJob {
	var jobs []loadJob
	for _, name := range sortedKeys(plans) {
		p := plans[name]
		if p.Skipped != "" {
			continue
		}
		for from := int64(1); from <= p.Rows; from += loadChunk {
			jobs = append(jobs, loadJob{plan: p, tenant: bigTenant, from: from, to: min(from+loadChunk-1, p.Rows)})
		}
		if !p.tbl.Partitioned {
			continue
		}
		for _, tenant := range tenants {
			jobs = append(jobs, loadJob{plan: p, tenant: tenant, from: 1, to: p.SmallRows})
		}
	}
	sort.SliceStable(jobs, func(i, j int) bool { return jobs[i].to-jobs[i].from > jobs[j].to-jobs[j].from })
	return jobs
}

// loadAll 用几条连接并行装数：大租户每 100 万行一批，小租户每张表一批。
func loadAll(ctx context.Context, db *sql.DB, plans map[string]*tablePlan) error {
	jobs := loadJobs(plans, smallTenantIDs())
	var total int64
	for _, j := range jobs {
		total += j.to - j.from + 1
	}
	logf("开始装数：%d 批，共 %d 行", len(jobs), total)
	queue := make(chan loadJob)
	var mu sync.Mutex
	var failed []failedJob
	var done int64
	started := time.Now()
	var wg sync.WaitGroup
	for range loadWorkers {
		wg.Go(func() {
			for j := range queue {
				rowsOf := func(t *tablePlan) int64 { return t.Rows }
				if j.tenant != bigTenant {
					rowsOf = func(t *tablePlan) int64 { return t.SmallRows }
				}
				t0 := time.Now()
				_, err := db.ExecContext(ctx, insertSQL(j.plan, plans, j.tenant, j.from, j.to, rowsOf))
				mu.Lock()
				j.plan.LoadSecs += time.Since(t0).Seconds()
				done += j.to - j.from + 1
				if err != nil {
					failed = append(failed, failedJob{job: j, err: err})
				}
				if j.to-j.from >= loadChunk-1 {
					logf("已装 %d/%d 行（%.0f%%），%s", done, total, float64(done)*100/float64(total), time.Since(started).Round(time.Second))
				}
				mu.Unlock()
			}
		})
	}
	for _, j := range jobs {
		if ctx.Err() != nil {
			break
		}
		queue <- j
	}
	close(queue)
	wg.Wait()
	retryFailed(ctx, db, plans, failed)
	return ctx.Err()
}

type failedJob struct {
	job loadJob
	err error
}

// retryFailed 逐个重装撞了约束的批次：按错误调整造法后再试，最多 3 次；还不行就记在这张表的说明里。
func retryFailed(ctx context.Context, db *sql.DB, plans map[string]*tablePlan, failed []failedJob) {
	for _, f := range failed {
		j, err := f.job, f.err
		rowsOf := func(t *tablePlan) int64 { return t.Rows }
		if j.tenant != bigTenant {
			rowsOf = smallRowsOf
		}
		for range 3 {
			var pqErr *pq.Error
			if !errors.As(err, &pqErr) || !repairOnce(ctx, db, j.plan, pqErr) {
				break
			}
			planColumns(j.plan, plans)
			if _, err = db.ExecContext(ctx, insertSQL(j.plan, plans, j.tenant, j.from, j.to, rowsOf)); err == nil {
				break
			}
		}
		if err != nil {
			j.plan.Notes = append(j.plan.Notes, fmt.Sprintf("租户 %s 第 %d–%d 行没装进去：%v", j.tenant, j.from, j.to, err))
			logf("%s：租户 %s 第 %d–%d 行没装进去：%v", j.plan.Name, j.tenant, j.from, j.to, err)
		}
	}
}

// vacuumAll 装完整理表和统计信息：每个分区 VACUUM ANALYZE，再 ANALYZE 父表（跨租户查询用父表的统计）。没按计划装数的表
// 也 ANALYZE：public.tenant 这类表的行是建租户时写的，不收集统计信息时规划器按默认估算，连表的计划会判错。
func vacuumAll(ctx context.Context, db *sql.DB, plans map[string]*tablePlan) error {
	logf("VACUUM ANALYZE")
	var statements []string
	for _, name := range sortedKeys(plans) {
		p := plans[name]
		if p.Skipped != "" {
			if p.tbl.Partitioned {
				statements = append(statements, "ANALYZE shared."+pq.QuoteIdentifier(name))
			} else {
				statements = append(statements, "ANALYZE public."+pq.QuoteIdentifier(name))
			}
			continue
		}
		if p.tbl.Partitioned {
			statements = append(statements, "VACUUM (ANALYZE) "+pq.QuoteIdentifier(tenantSchema(bigTenant))+"."+pq.QuoteIdentifier(name))
			statements = append(statements, "ANALYZE shared."+pq.QuoteIdentifier(name))
		} else {
			statements = append(statements, "VACUUM (ANALYZE) public."+pq.QuoteIdentifier(name))
		}
	}
	if err := runParallel(ctx, db, statements, loadWorkers); err != nil {
		return err
	}
	for _, p := range plans {
		target := "public." + pq.QuoteIdentifier(p.Name)
		if p.tbl.Partitioned {
			target = pq.QuoteIdentifier(tenantSchema(bigTenant)) + "." + pq.QuoteIdentifier(p.Name)
		}
		_ = db.QueryRowContext(ctx, "SELECT pg_total_relation_size($1::regclass)", target).Scan(&p.SizeBytes)
	}
	return nil
}

func runParallel(ctx context.Context, db *sql.DB, statements []string, workers int) error {
	queue := make(chan string)
	errs := make(chan error, len(statements))
	var wg sync.WaitGroup
	for range workers {
		wg.Go(func() {
			for s := range queue {
				if _, err := db.ExecContext(ctx, s); err != nil {
					errs <- fmt.Errorf("%s：%w", s, err)
				}
			}
		})
	}
	for _, s := range statements {
		queue <- s
	}
	close(queue)
	wg.Wait()
	close(errs)
	return <-errs
}

// checkDisk 估算占盘，容器里剩余空间不够 1.2 倍就不装。
func checkDisk(ctx context.Context, opt options, plans map[string]*tablePlan) error {
	var need int64
	for name, p := range plans {
		if p.Skipped != "" {
			continue
		}
		per := rowBytes[name]
		if per == 0 {
			per = defaultRowBytes
		}
		need += (p.Rows + p.SmallRows*smallTenants) * per
	}
	out, err := exec.CommandContext(ctx, "docker", "exec", opt.container, "df", "-B1", "--output=avail", "/var/lib/postgresql").Output()
	if err != nil {
		return fmt.Errorf("查容器剩余磁盘：%w", err)
	}
	lines := strings.Fields(string(out))
	avail, _ := strconv.ParseInt(lines[len(lines)-1], 10, 64)
	logf("估计占盘 %.1f GB，容器剩余 %.1f GB", float64(need)/1e9, float64(avail)/1e9)
	if float64(avail) < float64(need)*1.2 {
		return fmt.Errorf("磁盘不够：估计要 %.1f GB（留 20%% 余量），只剩 %.1f GB", float64(need)/1e9, float64(avail)/1e9)
	}
	return nil
}
