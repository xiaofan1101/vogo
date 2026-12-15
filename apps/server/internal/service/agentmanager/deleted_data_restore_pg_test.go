package agentmanager

import (
	"context"
	"testing"

	"github.com/gogf/gf/v2/container/gvar"
	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"

	agentmodel "vogo/internal/model/agentmanager"
	"vogo/internal/test/bizfixture"
)

// 回收站恢复 Agent 配置前要过 restoreAgentConfigurationTx（回收站按 agent_configuration 登记的恢复钩子）：
// 配置绑定的客户端 CA 必须仍属于本环境且启用，否则恢复出来的配置签不了证书，接入一律失败；
// 恢复时作废这份配置签发过、还没用的接入票据，旧安装包里的票据不能因为恢复重新生效。
func TestRestoringAConfigurationRequiresItsCAAndRevokesOldTicketsPostgres(t *testing.T) {
	f := newAgentFixture(t)
	ctx := context.Background()
	if _, err := g.DB().Exec(ctx, "UPDATE shared.agent_configuration SET deleted_at=NOW() WHERE tenant_id='default' AND id=$1", f.configurationID); err != nil {
		t.Fatal(err)
	}
	restore := func() error {
		return f.service.withTenant(platformAdmin(), "default", func(txCtx context.Context, tx gdb.TX) error {
			return restoreAgentConfigurationTx(txCtx, tx, gdb.Record{"id": gvar.New(f.configurationID)})
		})
	}
	state := func() (string, int) {
		t.Helper()
		ticket, err := g.DB().GetValue(ctx, "SELECT status FROM shared.agent_enrollment_ticket WHERE tenant_id='default' AND id=$1", f.ticketID)
		if err != nil {
			t.Fatal(err)
		}
		revision, err := g.DB().GetValue(ctx, "SELECT revision FROM shared.agent_configuration WHERE tenant_id='default' AND id=$1", f.configurationID)
		if err != nil {
			t.Fatal(err)
		}
		return ticket.String(), revision.Int()
	}
	_, revision := state()

	// 配置进了回收站，不再引用 CA，管理员就能停用这张 CA。
	authority := f.certificateAuthorityID(t)
	setAuthority := func(enabled bool) {
		t.Helper()
		if err := f.service.CertificateAuthorityStatus(platformAdmin(), agentmodel.CertificateAuthorityStatusInput{Ids: []int64{authority}, Enabled: enabled}); err != nil {
			t.Fatal(err)
		}
	}
	setAuthority(false)
	if err := bizfixture.ExpectClientError(restore(), "agent.deleted_ca_unavailable"); err != nil {
		t.Fatalf("restoring a configuration whose CA is disabled: %v", err)
	}
	if ticket, current := state(); ticket != "issued" || current != revision {
		t.Fatalf("a refused restore must change nothing, got ticket=%s revision %d -> %d", ticket, revision, current)
	}

	setAuthority(true)
	if err := restore(); err != nil {
		t.Fatalf("a configuration whose CA is enabled must be restorable: %v", err)
	}
	if ticket, current := state(); ticket != "revoked" || current != revision+1 {
		t.Fatalf("restoring must revoke the old ticket and bump the revision, got ticket=%s revision %d -> %d", ticket, revision, current)
	}
}
