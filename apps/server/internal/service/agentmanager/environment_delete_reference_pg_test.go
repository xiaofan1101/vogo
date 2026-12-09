package agentmanager

import (
	"context"
	"testing"
	"time"

	"github.com/gogf/gf/v2/frame/g"

	"vogo/internal/consts"
	"vogo/internal/library/i18n"
	"vogo/internal/library/inputerror"
	"vogo/internal/test/pgtest"
)

// 平台管理员删除别的租户的运行环境时，删除前的引用检查按被删除的运行环境所在的租户查：目标租户里还有以强关系引用它的数据
// （节点证书）时被拦、提示列出引用方和条数，运行环境还在；同样的引用只在别的租户（这里是操作人所在的平台租户）时不拦。
// 检查若按操作人的租户查，目标租户里的引用就漏过去了。
func TestPlatformEnvironmentDeleteChecksReferencesInTheTargetTenantPostgres(t *testing.T) {
	tenantID := pgtest.NewTenant(t)
	ctx := context.Background()
	base := time.Now().UnixNano() / 100
	environmentID, targetCertificate, otherCertificate := base+1, base+2, base+3
	t.Cleanup(func() {
		_, _ = g.DB().Exec(ctx, "DELETE FROM shared.agent_node_certificate WHERE id IN ($1,$2)", targetCertificate, otherCertificate)
		_, _ = g.DB().Exec(ctx, "DELETE FROM shared.agent_runtime_environment WHERE tenant_id=$1", tenantID)
	})
	if _, err := g.DB().Exec(ctx, `INSERT INTO shared.agent_runtime_environment (id,tenant_id,code,name,status) VALUES($1,$2,'ref-env','ref env','enabled')`,
		environmentID, tenantID); err != nil {
		t.Fatal(err)
	}
	insertCertificate := func(id int64, tenant string) {
		t.Helper()
		if _, err := g.DB().Exec(ctx, `INSERT INTO shared.agent_node_certificate
			(id,tenant_id,runtime_environment_id,node_id,certificate_authority_id,certificate_pem,fingerprint,serial_number,not_before,not_after)
			VALUES($1,$2,$3,$4,$5,'pem',$6,$6,now()-interval '1 day',now()+interval '1 day')`,
			id, tenant, environmentID, id+10, id+20, "ref-"+tenant); err != nil {
			t.Fatal(err)
		}
	}
	active := func() int {
		t.Helper()
		count, err := g.DB().GetValue(ctx, "SELECT count(*) FROM shared.agent_runtime_environment WHERE id=$1 AND deleted_at IS NULL", environmentID)
		if err != nil {
			t.Fatal(err)
		}
		return count.Int()
	}

	insertCertificate(targetCertificate, tenantID)
	err := New().PlatformRuntimeEnvironmentDelete(platformAdmin(), tenantID, []int64{environmentID})
	message, ok := inputerror.Message(err)
	if !ok || message.Key != "relations.dependents_exist" {
		t.Fatalf("a reference in the target tenant must block the deletion, got %v", err)
	}
	for lang, want := range map[i18n.Lang]string{
		i18n.ZhCN: "仍有数据引用该记录：节点证书 1 条。请先处理这些记录",
		i18n.EnUS: "Other data still references this record: node certificates (1). Handle those records first.",
	} {
		if got := i18n.Text(lang, message.Key, message.Params); got != want {
			t.Errorf("%s message = %q, want %q", lang, got, want)
		}
	}
	if active() != 1 {
		t.Fatal("a blocked deletion must keep the environment")
	}

	if _, err := g.DB().Exec(ctx, "DELETE FROM shared.agent_node_certificate WHERE id=$1", targetCertificate); err != nil {
		t.Fatal(err)
	}
	insertCertificate(otherCertificate, consts.DefaultTenantId)
	if err := New().PlatformRuntimeEnvironmentDelete(platformAdmin(), tenantID, []int64{environmentID}); err != nil {
		t.Fatalf("a reference in another tenant must not block the deletion: %v", err)
	}
	if active() != 0 {
		t.Fatal("the environment must be deleted")
	}
}
