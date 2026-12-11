package monitor

import (
	"context"
	"fmt"
	"sync"
	"testing"
	"time"

	"github.com/gogf/gf/v2/frame/g"

	"vogo/internal/test/pgtest"
)

// 多个 Server 节点各自聚合请求遥测，同一分钟、同一接口的桶会在几乎同一时刻写进同一行。
// 防的是各节点按 map 的随机顺序逐行写：两个事务以相反顺序锁住同一批行，PostgreSQL 判定死锁，整批遥测进重试队列。
func TestConcurrentNodesFlushOverlappingBucketsWithoutDeadlockPostgres(t *testing.T) {
	tenantID := pgtest.NewTenant(t)
	t.Cleanup(func() {
		if _, err := g.DB().Exec(context.Background(), "DELETE FROM shared.monitor_request_bucket WHERE tenant_id = $1", tenantID); err != nil {
			t.Errorf("cleanup request buckets: %v", err)
		}
	})
	bucketAt := time.Now().UTC().Truncate(time.Minute)
	const nodes, routes, rounds = 2, 200, 5
	newBuckets := func() map[telemetryBucketKey]*telemetryBucket {
		buckets := make(map[telemetryBucketKey]*telemetryBucket, routes)
		for index := 0; index < routes; index++ {
			key := telemetryBucketKey{TenantID: tenantID, BucketAt: bucketAt, Method: "GET", Route: fmt.Sprintf("/route/%d", index), StatusClass: "2xx"}
			buckets[key] = &telemetryBucket{RequestCount: 1, DurationSumMs: 1, DurationMaxMs: 1, Histogram: make([]int64, len(telemetryDurationUpperBounds))}
		}
		return buckets
	}

	for round := 0; round < rounds; round++ {
		retries := make([]int, nodes)
		var wait sync.WaitGroup
		for node := 0; node < nodes; node++ {
			wait.Add(1)
			go func(node int) {
				defer wait.Done()
				retries[node] = len(flushTelemetryBuckets(context.Background(), newBuckets()))
			}(node)
		}
		wait.Wait()
		for node, retry := range retries {
			if retry != 0 {
				t.Fatalf("round %d: node %d left %d buckets for retry, want every concurrent flush to commit", round, node, retry)
			}
		}
	}

	total, err := g.DB().GetValue(context.Background(), "SELECT COALESCE(SUM(request_count), 0) FROM shared.monitor_request_bucket WHERE tenant_id = $1", tenantID)
	if err != nil {
		t.Fatal(err)
	}
	if want := nodes * routes * rounds; total.Int() != want {
		t.Fatalf("stored request count = %d, want %d", total.Int(), want)
	}
}
