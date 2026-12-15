package tenant

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/gogf/gf/v2/database/gdb"

	"vogo/internal/consts"
	"vogo/internal/library/bizctx"
	"vogo/internal/library/inputerror"
	"vogo/internal/model"
	"vogo/internal/test/bizfixture"
)

// 修复前创建租户只查未删除的租户：手填的编号和已删除的租户相同时走到新建，插入撞主键，页面只显示「服务器内部错误」。
// 删除是软删除，彻底清除后这一行也保留，所以归档中和已清除的编号都不能用普通新增再用，要返回可以告诉操作人的编码；
// 已清除的另外提示用「重新开通」。
func TestCreatingTenantWithDeletedTenantIdIsRejectedPostgres(t *testing.T) {
	for archiveStatus, want := range map[string]string{"archived": "tenant.id_used_by_deleted_tenant", "purged": "tenant.id_used_by_purged_tenant"} {
		t.Run(archiveStatus, func(t *testing.T) {
			bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
				ctx = bizctx.WithValues(ctx, bizctx.Values{TenantID: consts.DefaultTenantId, UserID: f.Actor})
				pkg, err := insertGuardPackageTx(ctx, tx, 1)
				if err != nil {
					return err
				}
				deleted, err := insertGuardTenantTx(ctx, tx, pkg, consts.TenantStatusEnabled)
				if err != nil {
					return err
				}
				if _, err = tx.ExecContext(ctx, `UPDATE public.tenant SET deleted_at=NOW(), archive_status=$2, archived_at=NOW(),
					purge_after=NOW()+INTERVAL '30 days' WHERE id=$1`, deleted, archiveStatus); err != nil {
					return err
				}
				_, err = Tenant().Edit(ctx, &model.TenantEditInput{Id: deleted, Name: "重建租户", ContactName: "联系人", PackageId: pkg,
					ExpireAt: time.Now().AddDate(1, 0, 0).Format(time.RFC3339), GraceDays: 7, Status: consts.TenantStatusEnabled})
				if reason, _, ok := inputerror.ClientText(ctx, err); !ok || reason != want {
					return fmt.Errorf("creating a tenant with a deleted tenant's id must return %s, got %v", want, err)
				}
				return nil
			})
		})
	}
}

// 修复前新建、编辑租户都不检查域名：填了别的租户在用的域名（不区分大小写），写入撞上域名唯一索引，
// 页面只显示「服务器内部错误」。现在返回可以告诉操作人的编码。
func TestTenantDomainUsedByAnotherTenantIsRejectedPostgres(t *testing.T) {
	for _, isCreate := range []bool{true, false} {
		t.Run(map[bool]string{true: "create", false: "edit"}[isCreate], func(t *testing.T) {
			bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
				ctx = bizctx.WithValues(ctx, bizctx.Values{TenantID: consts.DefaultTenantId, UserID: f.Actor})
				pkg, err := insertGuardPackageTx(ctx, tx, 1)
				if err != nil {
					return err
				}
				owner, err := insertGuardTenantTx(ctx, tx, pkg, consts.TenantStatusEnabled)
				if err != nil {
					return err
				}
				domain := owner + ".example.com"
				if _, err = tx.ExecContext(ctx, "UPDATE public.tenant SET domain=$2 WHERE id=$1", owner, domain); err != nil {
					return err
				}
				input := &model.TenantEditInput{Name: "域名冲突", ContactName: "联系人", PackageId: pkg, Domain: strings.ToUpper(domain),
					ExpireAt: time.Now().AddDate(1, 0, 0).Format(time.RFC3339), GraceDays: 7, Status: consts.TenantStatusEnabled}
				if !isCreate {
					if input.Id, err = insertGuardTenantTx(ctx, tx, pkg, consts.TenantStatusEnabled); err != nil {
						return err
					}
				}
				_, err = Tenant().Edit(ctx, input)
				if reason, _, ok := inputerror.ClientText(ctx, err); !ok || reason != "tenant.domain_taken" {
					return fmt.Errorf("a domain used by another tenant must return tenant.domain_taken, got %v", err)
				}
				return nil
			})
		})
	}
}
