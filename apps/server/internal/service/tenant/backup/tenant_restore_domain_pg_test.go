package backup

import (
	"context"
	"fmt"
	"testing"

	"github.com/gogf/gf/v2/database/gdb"

	"vogo/internal/consts"
	"vogo/internal/library/bizctx"
	"vogo/internal/library/inputerror"
	"vogo/internal/test/bizfixture"
	"vogo/utility/snowflake"
)

// 修复前恢复已删除的租户不检查域名：删除后它的域名被别的租户用了，恢复时撞上域名唯一索引，页面只显示「服务器内部错误」。
// 现在返回可以告诉操作人的编码。域名唯一索引只管没删除的租户（uk_tenant_domain 带 deleted_at IS NULL），所以租户删除后、
// 数据清除前，别的租户能占用它的域名，恢复回原租户（清掉删除状态）时要报出来。
func TestRestoringTenantWhoseDomainIsTakenIsRejectedPostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		ctx = bizctx.WithValues(ctx, bizctx.Values{TenantID: consts.DefaultTenantId, UserID: f.Actor})
		deleted := fmt.Sprintf("restore_dom_%d", snowflake.GenID()%1_000_000_000)
		domain := deleted + ".example.com"
		if _, err := tx.ExecContext(ctx, `INSERT INTO public.tenant (id,name,status,domain,deleted_at,archive_status,archived_at,purge_after)
			VALUES ($1,$1,1,$2,NOW(),'archived',NOW(),NOW()+INTERVAL '30 days')`, deleted, domain); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, "INSERT INTO public.tenant (id,name,status,domain) VALUES ($1,$1,1,$2)", deleted+"_new", domain); err != nil {
			return err
		}
		err := restoreTenantMetadataTx(ctx, tx, deleted)
		if reason, _, ok := inputerror.ClientText(ctx, err); !ok || reason != "backup.tenant_domain_taken" {
			return fmt.Errorf("restoring a tenant whose domain is now used by another tenant must return backup.tenant_domain_taken, got %v", err)
		}
		return nil
	})
}
