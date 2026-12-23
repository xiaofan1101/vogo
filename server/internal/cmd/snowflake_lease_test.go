package cmd

import (
	"context"
	"errors"
	"sync/atomic"
	"testing"
	"time"

	"github.com/gogf/gf/v2/frame/g"

	"vogo/internal/library/servernode"
	"vogo/internal/test/pgtest"
)

// 节点号会被后来的进程复用：新进程领到节点号时，必须清掉上一个进程在这一行上报的主密钥和同步公钥，
// 否则 Server中心会把已经退出的进程持有的主密钥算到新进程头上，切换主密钥前的检查也会误判。
// 还在续约的节点号不能被别的进程领走，否则两个进程会用同一个节点号生成重复 ID。
func TestAcquiringANodeNumberClearsThePreviousProcessReportPostgres(t *testing.T) {
	pgtest.RequireDB(t)
	ctx := context.Background()
	const nodeID = 1023
	t.Cleanup(func() {
		_, _ = g.DB().Exec(context.Background(), "DELETE FROM public.server_node WHERE node_id=$1", nodeID)
	})
	acquire := func(instanceID string) int64 {
		t.Helper()
		result, err := g.DB().Exec(ctx, buildAcquireSnowflakeNodeLeaseSQL(), nodeID, instanceID, "host", "pod", "", "10.0.0.1", 60, "v1", "abc", nil)
		if err != nil {
			t.Fatal(err)
		}
		affected, _ := result.RowsAffected()
		return affected
	}
	if _, err := g.DB().Exec(ctx, `INSERT INTO public.server_node (node_id, instance_id, master_keys, master_key_sync_public_key, lease_until)
		VALUES ($1, 'live-process', '[{"fingerprint":"0011223344556677"}]', 'old-public-key', NOW() + interval '1 minute')
		ON CONFLICT (node_id) DO UPDATE SET instance_id=EXCLUDED.instance_id, master_keys=EXCLUDED.master_keys,
		master_key_sync_public_key=EXCLUDED.master_key_sync_public_key, lease_until=EXCLUDED.lease_until`, nodeID); err != nil {
		t.Fatal(err)
	}
	if acquire("new-process") != 0 {
		t.Fatal("a node number still renewed by another process must not be taken")
	}

	if _, err := g.DB().Exec(ctx, "UPDATE public.server_node SET master_key_probe='{}',master_key_probed_at=NOW(), lease_until = NOW() - interval '1 second' WHERE node_id=$1", nodeID); err != nil {
		t.Fatal(err)
	}
	if acquire("new-process") != 1 {
		t.Fatal("an expired node number must be taken over")
	}

	row, err := g.DB().GetOne(ctx, "SELECT instance_id, master_keys::text AS master_keys, master_key_sync_public_key, master_key_probe, master_key_probed_at, version FROM public.server_node WHERE node_id=$1", nodeID)
	if err != nil {
		t.Fatal(err)
	}
	if row["instance_id"].String() != "new-process" || row["version"].String() != "v1" {
		t.Fatalf("the new process must own the row with its own version, got %v", row.Map())
	}
	if row["master_keys"].String() != "[]" || row["master_key_sync_public_key"].String() != "" || !row["master_key_probe"].IsNil() || !row["master_key_probed_at"].IsNil() {
		t.Fatalf("the previous process report must be cleared, got %v", row.Map())
	}
}

// 正常停止的进程马上让出节点号：租约立即过期，「Server中心 → Server节点」页显示离线，换主密钥前的检查不再等一个已经停掉的节点；
// 修复前要等 60 秒租约自然过期，期间这台节点一直算在线、缺主密钥。
func TestStoppedProcessReleasesItsNodeNumberPostgres(t *testing.T) {
	pgtest.RequireDB(t)
	ctx := context.Background()
	const nodeID = 1022
	t.Cleanup(func() {
		_, _ = g.DB().Exec(context.Background(), "DELETE FROM public.server_node WHERE node_id=$1", nodeID)
	})
	_, _ = g.DB().Exec(ctx, "DELETE FROM public.server_node WHERE node_id=$1", nodeID)
	if _, err := g.DB().Exec(ctx, buildAcquireSnowflakeNodeLeaseSQL(), nodeID, "stopping-process", "host", "pod", "", "10.0.0.1", 60, "v1", "abc", nil); err != nil {
		t.Fatal(err)
	}
	servernode.Set(servernode.Identity{NodeID: nodeID, InstanceID: "stopping-process"})
	startSnowflakeLeaseRenewal(ctx, nodeID, "stopping-process", time.Minute, time.Now())

	releaseSnowflakeNodeLease(ctx)

	online, err := g.DB().GetValue(ctx, "SELECT lease_until > NOW() FROM public.server_node WHERE node_id=$1", nodeID)
	if err != nil {
		t.Fatal(err)
	}
	if online.Bool() {
		t.Fatal("a stopped process must not stay online until its lease expires")
	}
	result, err := g.DB().Exec(ctx, buildAcquireSnowflakeNodeLeaseSQL(), nodeID, "next-process", "host", "pod", "", "10.0.0.2", 60, "v1", "abc", nil)
	if err != nil {
		t.Fatal(err)
	}
	if affected, _ := result.RowsAffected(); affected != 1 {
		t.Fatal("the released node number must be available to the next process")
	}
}

// testLeaseTiming 是缩短的租约：400 毫秒到期，最后 100 毫秒停用。
var testLeaseTiming = leaseTiming{ttl: 400 * time.Millisecond, interval: 40 * time.Millisecond, retry: 20 * time.Millisecond,
	attempt: 50 * time.Millisecond, margin: 100 * time.Millisecond}

var errDatabaseDown = errors.New("connection refused")

// 数据库短暂不可用时租约还没到期，进程不能退出：修复前任何一次续约报错都立即退出，数据库重启一次就让全部 Server 节点一起停掉。
func TestLeaseSurvivesAShortDatabaseOutage(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	var calls atomic.Int64
	err := keepSnowflakeLease(ctx, testLeaseTiming, time.Now(), func(context.Context) (bool, error) {
		switch n := calls.Add(1); {
		case n <= 5:
			return false, errDatabaseDown
		case n >= 20:
			// 恢复后已经连续续了很多次（超过一个租约的时间），可以停了。
			cancel()
		}
		return true, nil
	})
	if err != nil {
		t.Fatalf("a lease renewed again before it expired must be kept, got %v", err)
	}
	if calls.Load() < 20 {
		t.Fatalf("renewal must go on after the outage, got %d calls", calls.Load())
	}
}

// 一直续不上时，要在租约到期前停用节点号：到期后别的实例可以领走它，两个进程会生成重复 ID。
func TestLeaseIsGivenUpBeforeItExpires(t *testing.T) {
	for name, renew := range map[string]func(context.Context) (bool, error){
		"数据库一直报错":       func(context.Context) (bool, error) { return false, errDatabaseDown },
		"续约卡住，收到取消也不返回": func(context.Context) (bool, error) { select {} },
	} {
		startedAt := time.Now()
		done := make(chan error, 1)
		go func() { done <- keepSnowflakeLease(context.Background(), testLeaseTiming, startedAt, renew) }()
		select {
		case err := <-done:
			if err == nil {
				t.Errorf("%s: an expiring lease must be reported as lost", name)
			}
			if elapsed := time.Since(startedAt); elapsed < testLeaseTiming.ttl/2 || elapsed >= testLeaseTiming.ttl {
				t.Errorf("%s: the lease must be retried and then given up before it expires, took %s", name, elapsed)
			}
		case <-time.After(5 * time.Second):
			t.Errorf("%s: the lease expired but the process kept using the node number", name)
		}
	}
}

// 节点号明确被别的实例领走时立即停用，不再重试。
func TestLeaseTakenByAnotherProcessIsGivenUpAtOnce(t *testing.T) {
	calls := 0
	err := keepSnowflakeLease(context.Background(), testLeaseTiming, time.Now(), func(context.Context) (bool, error) {
		calls++
		return false, nil
	})
	if !errors.Is(err, errSnowflakeLeaseTaken) || calls != 1 {
		t.Fatalf("got %v after %d calls, want the lease reported as taken after one call", err, calls)
	}
}

// 进程被暂停到租约过期之后才醒来（调试断点、虚拟机挂起），节点号没有被别人领走：再续一次就能接着用，不退出。
func TestLeaseIsRenewedOnceMoreAfterThePausedProcessResumes(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	err := keepSnowflakeLease(ctx, testLeaseTiming, time.Now().Add(-time.Minute), func(context.Context) (bool, error) {
		cancel()
		return true, nil
	})
	if err != nil {
		t.Fatalf("a node number nobody took must stay usable, got %v", err)
	}
}
