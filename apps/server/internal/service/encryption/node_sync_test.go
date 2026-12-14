package encryption

import (
	"context"
	"slices"
	"testing"

	"github.com/gogf/gf/v2/frame/g"

	"vogo/internal/library/servernode"
)

func nodeHolding(nodeID int64, name string, online bool, fingerprints ...string) servernode.Node {
	keys := make([]servernode.MasterKey, 0, len(fingerprints))
	for _, fingerprint := range fingerprints {
		keys = append(keys, servernode.MasterKey{Fingerprint: fingerprint})
	}
	return servernode.Node{NodeID: nodeID, InstanceID: name, Hostname: name, Online: online, MasterKeys: keys}
}

// 同步一台节点时，把它缺的每一把可同步的主密钥（当前、历史、后台生成还没启用的）都补上，由持有那把的节点发；
// 别的节点缺的不管。
func TestSyncToOneNodeSendsEveryKeyItLacks(t *testing.T) {
	nodes := []servernode.Node{
		nodeHolding(1, "a", true, "current", "history", "unused"),
		nodeHolding(2, "b", true, "current"),
		nodeHolding(3, "c", true),
	}

	plans := planNodeSync(context.Background(), nodes, []string{"current", "history", "unused"}, SyncInput{NodeID: 2})

	got := make([]string, 0, len(plans))
	for _, plan := range plans {
		if len(plan.Targets) != 1 || plan.Targets[0].NodeID != 2 {
			t.Fatalf("only node 2 must be a target, got %+v", plan.Targets)
		}
		if !plan.HasSource || plan.Source.NodeID != 1 {
			t.Fatalf("the key must be sent by the node holding it, got %+v", plan.Source)
		}
		got = append(got, plan.Fingerprint)
	}
	if !slices.Equal(got, []string{"history", "unused"}) {
		t.Fatalf("node 2 must receive the keys it lacks, got %v", got)
	}
}

// 「同步到所有缺少的节点」把每台在线节点缺的都补上；离线节点不算，不能同步的（没登记的）不在可同步列表里，所以也不发。
func TestSyncToAllNodesCoversEveryOnlineNodeLackingAKey(t *testing.T) {
	nodes := []servernode.Node{
		nodeHolding(1, "a", true, "current", "stray"),
		nodeHolding(2, "b", true),
		nodeHolding(3, "c", true, "current"),
	}

	plans := planNodeSync(context.Background(), nodes, []string{"current"}, SyncInput{All: true})

	if len(plans) != 1 || plans[0].Fingerprint != "current" {
		t.Fatalf("only the syncable key must be planned, got %+v", plans)
	}
	targets := make([]int64, 0)
	for _, node := range plans[0].Targets {
		targets = append(targets, node.NodeID)
	}
	if !slices.Equal(targets, []int64{2}) {
		t.Fatalf("only the online node lacking the key must be a target, got %v", targets)
	}
}

// 没有在线节点持有某把主密钥时，照样列出缺它的目标，由调用方逐个记为失败，不让整个同步报错。
func TestSyncPlanWithoutAHolderStillListsTheTargets(t *testing.T) {
	nodes := []servernode.Node{nodeHolding(1, "a", true), nodeHolding(2, "b", true)}

	plans := planNodeSync(context.Background(), nodes, []string{"lost"}, SyncInput{All: true})

	if len(plans) != 1 || plans[0].HasSource || len(plans[0].Targets) != 2 {
		t.Fatalf("a key nobody holds must be planned without a source, got %+v", plans)
	}
}

// 「Server中心 → 加密主密钥」的本地主密钥列表：每把有几台在线节点持有、缺在哪几台；离线节点不算。
func TestLocalKeyHoldingsCountOnlyOnlineNodes(t *testing.T) {
	known := []KnownLocalKey{{Fingerprint: "current", Role: KeyRoleCurrent}, {Fingerprint: "unused", Role: KeyRoleUnused}}
	nodes := []servernode.Node{
		nodeHolding(1, "a", true, "current", "unused"),
		nodeHolding(2, "b", true, "current"),
		nodeHolding(3, "c", false),
	}

	online, holdings := localKeyHoldings(known, nodes)

	if online != 2 {
		t.Fatalf("only online nodes count, got %d", online)
	}
	if holdings[0].Held != 2 || len(holdings[0].Missing) != 0 {
		t.Fatalf("every online node holds the current key, got %+v", holdings[0])
	}
	if holdings[1].Held != 1 || !slices.Equal(holdings[1].Missing, []string{"b #2"}) {
		t.Fatalf("the unused key is missing on node b, got %+v", holdings[1])
	}
}

// 指定的节点不在线时直接拒绝，不能显示成「都已持有」。
func TestSyncToANodeThatIsNotOnlineIsRefusedPostgres(t *testing.T) {
	configureDB(t)
	ctx := platformRequest()
	previousVerify := VerifyOperator
	VerifyOperator = func(context.Context, string, string) error { return nil }
	t.Cleanup(func() { VerifyOperator = previousVerify })
	_, _ = g.DB().Exec(ctx, "DELETE FROM public.server_node WHERE node_id=$1", 1018)

	_, err := SyncLocalKeys(ctx, SyncInput{NodeID: 1018})

	if errorKey(err) != "encryption.sync_node_offline" {
		t.Fatalf("syncing to a node that is not online must be refused, got %v", err)
	}
}
