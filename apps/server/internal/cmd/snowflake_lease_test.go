package cmd

import (
	"context"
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

// 正常停止的进程马上让出节点号：租约立即过期，节点管理页显示离线，换主密钥前的检查不再等一个已经停掉的节点；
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
	startSnowflakeLeaseRenewal(ctx, nodeID, "stopping-process", time.Minute)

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
