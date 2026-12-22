package agentmanager

import (
	"context"
	"testing"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"

	"vogo/internal/test/bizfixture"
)

// issuedTickets 是夹具票据以外、这份配置签发的接入票据。
func (f agentFixture) issuedTickets(t *testing.T) gdb.Result {
	t.Helper()
	rows, err := g.DB().GetAll(context.Background(), `SELECT status,used_agent_id,created_by FROM shared.agent_enrollment_ticket
		WHERE tenant_id='default' AND configuration_id=$1 AND id<>$2`, f.configurationID, f.ticketID)
	if err != nil {
		t.Fatal(err)
	}
	return rows
}

// 管理员下载「带票据」的安装包时签发一张接入票据（ConfigurationPackage 的 activation=ticket 只走这个函数）：
// 票据写库为已签发，Agent 用它接入后直接是离线（已批准）状态，票据变成已使用并记下用它的节点。
func TestEnrollmentTicketLetsANodeJoinPreApprovedPostgres(t *testing.T) {
	f := newAgentFixture(t)
	output, err := f.service.ConfigurationEnrollmentTicket(platformAdmin(), f.configurationID, 60)
	if err != nil {
		t.Fatal(err)
	}
	if rows := f.issuedTickets(t); len(rows) != 1 || rows[0]["status"].String() != "issued" || rows[0]["created_by"].Int64() != 1 {
		t.Fatalf("issuing must store one issued ticket attributed to the administrator, got %v", rows)
	}
	if _, err = f.enroll(t, output.Token, "ticket-holder", newAgentKey(t)); err != nil {
		t.Fatalf("a node must be able to enroll with the issued ticket: %v", err)
	}
	if _, status := f.nodeStatus(t, "ticket-holder"); status != "offline" {
		t.Fatalf("a ticket enrollment is pre-approved and must not wait for review, got %s", status)
	}
	if rows := f.issuedTickets(t); len(rows) != 1 || rows[0]["status"].String() != "consumed" || rows[0]["used_agent_id"].String() != "ticket-holder" {
		t.Fatalf("the used ticket must be consumed by the enrolled node, got %v", rows)
	}
}

// 环境停用或配置绑定的客户端 CA 不可用时不签发票据：签出去的票据接入时签不了证书，安装包装上就是坏的。
func TestEnrollmentTicketRequiresAnEnabledEnvironmentAndCAPostgres(t *testing.T) {
	f := newAgentFixture(t)
	ctx := context.Background()
	for _, tc := range []struct {
		name, breakSQL, restoreSQL, want string
	}{
		{"disabled environment", "UPDATE shared.agent_runtime_environment SET status='disabled' WHERE tenant_id='default' AND id=$1",
			"UPDATE shared.agent_runtime_environment SET status='enabled' WHERE tenant_id='default' AND id=$1", "agent.environment_unavailable"},
		{"disabled CA", "UPDATE shared.agent_certificate_authority SET status='disabled' WHERE tenant_id='default' AND runtime_environment_id=$1",
			"UPDATE shared.agent_certificate_authority SET status='enabled' WHERE tenant_id='default' AND runtime_environment_id=$1", "agent.client_ca_unavailable"},
	} {
		if _, err := g.DB().Exec(ctx, tc.breakSQL, f.environmentID); err != nil {
			t.Fatal(err)
		}
		_, err := f.service.ConfigurationEnrollmentTicket(platformAdmin(), f.configurationID, 60)
		if err = bizfixture.ExpectClientError(err, tc.want); err != nil {
			t.Fatalf("%s: %v", tc.name, err)
		}
		if _, err = g.DB().Exec(ctx, tc.restoreSQL, f.environmentID); err != nil {
			t.Fatal(err)
		}
	}
	if rows := f.issuedTickets(t); len(rows) != 0 {
		t.Fatalf("a refused request must not leave a ticket behind, got %v", rows)
	}
}
