package backup

import (
	"context"
	"encoding/json"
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
// 现在返回可以告诉操作人的编码。
func TestRestoringTenantWhoseDomainIsTakenIsRejectedPostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		ctx = bizctx.WithValues(ctx, bizctx.Values{TenantID: consts.DefaultTenantId, UserID: f.Actor})
		archived := fmt.Sprintf("restore_dom_%d", snowflake.GenID()%1_000_000_000)
		domain := archived + ".example.com"
		if _, err := tx.ExecContext(ctx, `INSERT INTO public.tenant (id,name,status,domain,deleted_at,archive_status,archived_at,purge_after)
			VALUES ($1,$1,1,$2,NOW(),'archived',NOW(),NOW()+INTERVAL '30 days')`, archived, domain); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, "INSERT INTO public.tenant (id,name,status,domain) VALUES ($1,$1,1,$2)", archived+"_new", domain); err != nil {
			return err
		}
		raw, err := json.Marshal(map[string]any{"id": archived, "name": archived, "domain": domain})
		if err != nil {
			return err
		}
		err = restoreTenantMetadataTx(ctx, tx, archived, archived, raw)
		if reason, _, ok := inputerror.ClientText(ctx, err); !ok || reason != "backup.tenant_domain_taken" {
			return fmt.Errorf("restoring a tenant whose domain is now used by another tenant must return backup.tenant_domain_taken, got %v", err)
		}
		return nil
	})
}
