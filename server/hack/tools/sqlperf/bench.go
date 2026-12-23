package main

import (
	"context"
	"database/sql"
	"errors"
	"flag"
	"math/rand/v2"
	"sort"
	"sync"
	"time"
)

const (
	benchMaxShapes  = 200
	benchLevelLimit = 10 * time.Second
	benchTimeout    = 30 * time.Second
)

// 每档并发跑多少次（到 10 秒为止）。
var benchLevels = []struct{ workers, runs int }{{1, 100}, {16, 400}, {64, 640}}

type latency struct {
	Workers int     `json:"workers"`
	Runs    int     `json:"runs"`
	Errors  int     `json:"errors"`
	P50     float64 `json:"p50"`
	P95     float64 `json:"p95"`
	P99     float64 `json:"p99"`
	Max     float64 `json:"max"`
	QPS     float64 `json:"qps"`
}

type benchResult struct {
	Key     string    `json:"key"`
	SQL     string    `json:"sql"`
	Kind    string    `json:"kind"`
	Caller  string    `json:"caller"`
	Entry   string    `json:"entry"`
	Variant string    `json:"variant"`
	Tables  []string  `json:"tables"`
	ColdMS  float64   `json:"coldMs"`
	Levels  []latency `json:"levels"`
	Error   string    `json:"error,omitempty"`
}

type benchOutput struct {
	StartedAt time.Time      `json:"startedAt"`
	Seconds   float64        `json:"seconds"`
	Results   []*benchResult `json:"results"`
	ColdNote  string         `json:"coldNote"`
}

type benchItem struct {
	p      *prepared
	result *benchResult
}

func runBench(ctx context.Context, opt options, args []string) error {
	fs := flag.NewFlagSet("bench", flag.ExitOnError)
	maxShapes := fs.Int("max", benchMaxShapes, "最多测几种语句")
	if err := fs.Parse(args); err != nil {
		return err
	}
	items, err := benchItems(ctx, opt, *maxShapes)
	if err != nil {
		return err
	}
	out := &benchOutput{StartedAt: time.Now(),
		ColdNote: "冷缓存：重启数据库并清掉页缓存后，按顺序每种语句执行一次；排在后面的语句可能用上前面读进缓存的页"}
	logf("第二层：%d 种语句，先测冷缓存", len(items))
	if err = restartColdCache(ctx, opt); err != nil {
		return err
	}
	db, err := openDB(opt, bigDB, 70)
	if err != nil {
		return err
	}
	defer db.Close()
	for _, it := range items {
		statement, args := it.p.build(it.result.Variant, nil)
		d, err := runOnce(ctx, db, bigTenant, statement, args, false)
		it.result.ColdMS = ms(d)
		if err != nil {
			it.result.Error = err.Error()
		}
	}
	// 写语句执行完回滚，会在表里留下死行、把表撑大。先测完全部查询再测写入，查询才不会被前面的写入拖慢。
	for i, it := range readsFirst(items) {
		if it.result.Error == "" {
			for _, level := range benchLevels {
				it.result.Levels = append(it.result.Levels, runLevel(ctx, db, it, level.workers, level.runs))
			}
		}
		out.Results = append(out.Results, it.result)
		if i%20 == 0 {
			logf("第二层：%d/%d", i, len(items))
		}
	}
	out.Seconds = time.Since(out.StartedAt).Seconds()
	return writeJSON(opt.path("bench.json"), out)
}

// readsFirst 把查询排在写入前面，两类内部的先后不变。
func readsFirst(items []benchItem) []benchItem {
	ordered := make([]benchItem, 0, len(items))
	for _, isRead := range []bool{true, false} {
		for _, it := range items {
			if (it.result.Kind == "SELECT") == isRead {
				ordered = append(ordered, it)
			}
		}
	}
	return ordered
}

// benchItems 从第一层结果里挑前台热点：落在甲、乙、丙类表上、没出错的语句，按第一层耗时从高到低取 limit 种；
// limit 为 0 时取全部（第三层的混合并发按这个集合均匀挑，代表各功能都在用的一般情况）。
func benchItems(ctx context.Context, opt options, limit int) ([]benchItem, error) {
	var check checkOutput
	if err := readJSON(opt.path("check.json"), &check); err != nil {
		return nil, errors.New("先跑 check：" + err.Error())
	}
	var prep prepareResult
	if err := readJSON(opt.path("prepare.json"), &prep); err != nil {
		return nil, err
	}
	hot := map[string]bool{}
	for _, t := range prep.Tables {
		if t.Class == "hot" || t.Class == "log" || t.Class == "entity" {
			hot[t.Name] = true
		}
	}
	var picked []*checkResult
	for _, r := range check.Results {
		if r.Background || r.Verdict == "error" || r.Verdict == "skip" || (r.Variant != "base" && r.Variant != "deep-page") {
			continue
		}
		for _, t := range r.Tables {
			if hot[t] {
				picked = append(picked, r)
				break
			}
		}
	}
	sort.SliceStable(picked, func(i, j int) bool { return picked[i].ExecMS > picked[j].ExecMS })
	if limit > 0 && len(picked) > limit {
		picked = picked[:limit]
	}
	shapes, err := loadShapes(opt.path("record"))
	if err != nil {
		return nil, err
	}
	db, err := openDB(opt, bigDB, 2)
	if err != nil {
		return nil, err
	}
	defer db.Close()
	catalog, err := loadCatalog(ctx, db)
	if err != nil {
		return nil, err
	}
	byKey := map[string]int{}
	for i, s := range shapes {
		byKey[s.Key] = i
	}
	b := newBinder(db, catalog, bigTenant)
	items := make([]benchItem, 0, len(picked))
	for _, r := range picked {
		index, ok := byKey[r.Key]
		if !ok {
			// 重跑了 record 但没重跑 check：这条语句在当前的语句形状里找不到，跳过，不拿第一种语句顶替去测。
			logf("跳过 %s：第一层记录里没有这条语句，请先重跑 check", r.Key)
			continue
		}
		p := b.prepare(ctx, shapes[index])
		items = append(items, benchItem{p: p, result: &benchResult{Key: r.Key, SQL: r.SQL, Kind: r.Kind, Caller: r.Caller, Entry: r.Entry,
			Variant: r.Variant, Tables: r.Tables}})
	}
	return items, nil
}

func runLevel(ctx context.Context, db *sql.DB, it benchItem, workers, runs int) latency {
	var mu sync.Mutex
	var durations []float64
	errorsSeen := 0
	deadline := time.Now().Add(benchLevelLimit)
	next := make(chan struct{}, runs)
	for range runs {
		next <- struct{}{}
	}
	close(next)
	started := time.Now()
	var wg sync.WaitGroup
	for w := range workers {
		wg.Go(func() {
			rnd := rand.New(rand.NewPCG(uint64(w), uint64(time.Now().UnixNano())))
			for range next {
				if time.Now().After(deadline) {
					return
				}
				statement, args := it.p.build(it.result.Variant, rnd)
				d, err := runOnce(ctx, db, bigTenant, statement, args, false)
				mu.Lock()
				if err != nil {
					errorsSeen++
				} else {
					durations = append(durations, ms(d))
				}
				mu.Unlock()
			}
		})
	}
	wg.Wait()
	l := latency{Workers: workers, Runs: len(durations), Errors: errorsSeen}
	if len(durations) > 0 {
		sort.Float64s(durations)
		l.P50, l.P95, l.P99, l.Max = percentile(durations, 0.5), percentile(durations, 0.95), percentile(durations, 0.99), durations[len(durations)-1]
		l.QPS = float64(len(durations)) / time.Since(started).Seconds()
	}
	return l
}

// runOnce 在租户事务里执行一次语句并读完结果，只计语句本身的时间；commit 为假时执行完回滚。
func runOnce(ctx context.Context, db *sql.DB, tenant, statement string, args []any, commit bool) (time.Duration, error) {
	tx, err := beginTenantTx(ctx, db, tenant, benchTimeout)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback() //nolint:errcheck // 提交后再回滚是空操作
	t0 := time.Now()
	rows, err := tx.QueryContext(ctx, statement, args...)
	if err != nil {
		// 出错也返回耗时：等锁超时这类错误要按等了多久计入统计。
		return time.Since(t0), err
	}
	for rows.Next() {
	}
	err = rows.Err()
	rows.Close()
	if err == nil && commit {
		err = tx.Commit()
	}
	return time.Since(t0), err
}

func percentile(sorted []float64, q float64) float64 {
	if len(sorted) == 0 {
		return 0
	}
	i := int(float64(len(sorted)-1) * q)
	return sorted[i]
}

func ms(d time.Duration) float64 { return float64(d.Microseconds()) / 1000 }
