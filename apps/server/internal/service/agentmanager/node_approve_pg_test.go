package agentmanager

import (
	"context"
	"testing"

	"github.com/gogf/gf/v2/frame/g"

	agentmodel "vogo/internal/model/agentmanager"
	"vogo/internal/service/jobcenter"
	"vogo/internal/test/bizfixture"
)

func (f agentFixture) locatorStatus(t *testing.T, nodeID int64) string {
	t.Helper()
	value, err := g.DB().GetValue(context.Background(), "SELECT status FROM public.agent_identity_locator WHERE tenant_id='default' AND node_id=$1", nodeID)
	if err != nil {
		t.Fatal(err)
	}
	return value.String()
}

// 不带票据接入的节点停在待审核，凭证定位记录是停用的，任务中心不认它的 Bearer 凭证。管理员批准后节点变成离线（等 Agent 连上来报心跳），
// 凭证定位记录同时启用：只改节点状态、不启用定位记录，批准过的节点依然连不上。已批准的节点不能再批准一次。
func TestNodeApproveActivatesThePendingNodeCredentialPostgres(t *testing.T) {
	f := newAgentFixture(t)
	result, err := f.enroll(t, "", "approve-agent", newAgentKey(t))
	if err != nil {
		t.Fatal(err)
	}
	id, status := f.nodeStatus(t, "approve-agent")
	if status != "pending" {
		t.Fatalf("setup: an anonymous enrollment must wait for approval, got %s", status)
	}
	ctx := context.Background()
	if _, err = jobcenter.JobCenter().AuthenticateAgent(ctx, result.BearerToken); bizfixture.ExpectClientError(err, "job.agent_credential_invalid") != nil {
		t.Fatalf("a pending node's credential must not authenticate, got %v", err)
	}
	if err = f.service.NodeApprove(platformAdmin(), agentmodel.NodeApproveInput{Id: id}); err != nil {
		t.Fatal(err)
	}
	if _, status = f.nodeStatus(t, "approve-agent"); status != "offline" {
		t.Fatalf("an approved node must wait offline for its agent, got %s", status)
	}
	if locator := f.locatorStatus(t, id); locator != "active" {
		t.Fatalf("approval must activate the node's credential locator, got %s", locator)
	}
	identity, err := jobcenter.JobCenter().AuthenticateAgent(ctx, result.BearerToken)
	if err != nil || identity.AgentRecordId != id {
		t.Fatalf("the approved node's credential must authenticate as node %d, got %d err=%v", id, identity.AgentRecordId, err)
	}
	err = f.service.NodeApprove(platformAdmin(), agentmodel.NodeApproveInput{Id: id})
	if err = bizfixture.ExpectClientError(err, "agent.node_not_pending"); err != nil {
		t.Fatalf("approving an approved node again: %v", err)
	}
}

// 批准前确认节点恰有一张可信的证书，并且凭证定位记录还在：证书已被吊销，或定位记录缺失（数据损坏、并发删除），批准都要拒绝并整体回滚，
// 节点留在待审核，不能变成离线却没有可用的证书或凭证。
func TestNodeApproveRejectsNodesWithoutUsableCredentialsPostgres(t *testing.T) {
	f := newAgentFixture(t)
	for _, tc := range []struct {
		agentID, breakSQL, want string
	}{
		{"revoked-cert", "UPDATE shared.agent_node_certificate SET status='revoked' WHERE tenant_id='default' AND node_id=$1", "agent.node_certificate_invalidated"},
		{"lost-locator", "DELETE FROM public.agent_identity_locator WHERE tenant_id='default' AND node_id=$1", "agent.node_locator_invalid"},
	} {
		if _, err := f.enroll(t, "", tc.agentID, newAgentKey(t)); err != nil {
			t.Fatal(err)
		}
		id, _ := f.nodeStatus(t, tc.agentID)
		if _, err := g.DB().Exec(context.Background(), tc.breakSQL, id); err != nil {
			t.Fatal(err)
		}
		err := f.service.NodeApprove(platformAdmin(), agentmodel.NodeApproveInput{Id: id})
		if err = bizfixture.ExpectClientError(err, tc.want); err != nil {
			t.Fatalf("%s: %v", tc.agentID, err)
		}
		if _, status := f.nodeStatus(t, tc.agentID); status != "pending" {
			t.Fatalf("%s: a refused approval must leave the node pending, got %s", tc.agentID, status)
		}
	}
}
