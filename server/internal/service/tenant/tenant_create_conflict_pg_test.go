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

// 新增租户的租户号由系统生成，请求里带的 Id 只用来编辑已有的租户：带了不存在、已删除（归档中、已清除）的租户号时
// 报「租户不存在」，不会用它新建，也不会排进后台创建。已清除的租户要用「重新开通」。
func TestTenantEditWithUnknownOrDeletedIdIsRejectedPostgres(t *testing.T) {
	for _, archiveStatus := range []string{"missing", "archived", "purged"} {
		t.Run(archiveStatus, func(t *testing.T) {
			bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
				ctx = bizctx.WithValues(ctx, bizctx.Values{TenantID: consts.DefaultTenantId, UserID: f.Actor})
				pkg, err := insertGuardPackageTx(ctx, tx, 1)
				if err != nil {
					return err
				}
				tenantID := newProvisionTenantID("unknown")
				if archiveStatus != "missing" {
					if tenantID, err = insertGuardTenantTx(ctx, tx, pkg, consts.TenantStatusEnabled); err != nil {
						return err
					}
					if _, err = tx.ExecContext(ctx, `UPDATE public.tenant SET deleted_at=NOW(), archive_status=$2, archived_at=NOW(),
						purge_after=NOW()+INTERVAL '30 days' WHERE id=$1`, tenantID, archiveStatus); err != nil {
						return err
					}
				}
				_, err = Default().Update(ctx, &model.TenantUpdateInput{Id: tenantID, TenantCreateInput: model.TenantCreateInput{Name: "自定义租户号", ContactName: "联系人", PackageId: pkg, ExpireAt: time.Now().AddDate(1, 0, 0).Format(time.RFC3339), GraceDays: 7, Status: consts.TenantStatusEnabled}})
				if reason, _, ok := inputerror.ClientText(ctx, err); !ok || reason != "tenant.not_found" {
					return fmt.Errorf("editing with an unknown or deleted tenant id must return tenant.not_found, got %v", err)
				}
				queued, err := tx.GetValue(`SELECT count(*) FROM public.tenant_provision WHERE tenant_id=$1`, tenantID)
				if err != nil || queued.Int() != 0 {
					return fmt.Errorf("an unknown tenant id must not be queued for creation: %v %v", queued, err)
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
				input := &model.TenantCreateInput{Name: "域名冲突", ContactName: "联系人", PackageId: pkg, Domain: strings.ToUpper(domain),
					ExpireAt: time.Now().AddDate(1, 0, 0).Format(time.RFC3339), GraceDays: 7, Status: consts.TenantStatusEnabled}
				if !isCreate {
					tenantID, insertErr := insertGuardTenantTx(ctx, tx, pkg, consts.TenantStatusEnabled)
					if insertErr != nil {
						return insertErr
					}
					_, err = Default().Update(ctx, &model.TenantUpdateInput{Id: tenantID, TenantCreateInput: *input})
				} else {
					_, err = Default().Create(ctx, input)
				}
				if reason, _, ok := inputerror.ClientText(ctx, err); !ok || reason != "tenant.domain_taken" {
					return fmt.Errorf("a domain used by another tenant must return tenant.domain_taken, got %v", err)
				}
				return nil
			})
		})
	}
}
