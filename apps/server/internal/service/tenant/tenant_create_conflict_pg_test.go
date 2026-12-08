package tenant

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"

	"vogo/internal/base/bizctx"
	"vogo/internal/base/inputerror"
	"vogo/internal/consts"
	"vogo/internal/model"
	"vogo/internal/testutil/bizfixture"
	"vogo/internal/testutil/pgtest"
	"vogo/utility/snowflake"
)

// 修复前两个人同时用同一个新编号建租户：两边都查不到这个编号，后插入的一方等先插入的一方提交后撞主键，
// 页面只显示「服务器内部错误」。现在返回可以告诉操作人的编码。
func TestConcurrentTenantCreateWithSameIdIsRejectedPostgres(t *testing.T) {
	pgtest.RequireDB(t)
	ctx := platformAdminContext()
	pkg := fmt.Sprint(snowflake.GenID())
	tenantID := fmt.Sprintf("race_%d", snowflake.GenID()%1_000_000_000)
	if _, err := g.DB().Exec(ctx, "INSERT INTO public.tenant_package (id,name,code,status) VALUES ($1,$1,$1,1)", pkg); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_, _ = g.DB().Exec(context.Background(), "DELETE FROM public.tenant WHERE id=$1", tenantID)
		_, _ = g.DB().Exec(context.Background(), "DELETE FROM public.tenant_package WHERE id=$1", pkg)
	})
	first, err := g.DB().Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = first.Exec("INSERT INTO public.tenant (id,name,package_id,status) VALUES ($1,$1,$2,1)", tenantID, pkg); err != nil {
		_ = first.Rollback()
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() {
		_, err := Tenant().Edit(ctx, &model.TenantEditInput{Id: tenantID, Name: "并发租户", ContactName: "联系人", PackageId: pkg,
			ExpireAt: time.Now().AddDate(1, 0, 0).Format("2006-01-02 15:04:05"), GraceDays: 7, Status: consts.TenantStatusEnabled})
		done <- err
	}()
	select {
	case err = <-done:
		_ = first.Rollback()
		t.Fatalf("the second create must wait for the first insert, returned %v", err)
	case <-time.After(300 * time.Millisecond):
	}
	if err = first.Commit(); err != nil {
		t.Fatal(err)
	}
	err = <-done
	if reason, _, ok := inputerror.ClientText(ctx, err); !ok || reason != "tenant.id_taken" {
		t.Fatalf("a concurrent create with the same id must return tenant.id_taken, got %v", err)
	}
}

// 修复前创建租户只查未删除的租户：手填的编号和已删除的租户相同时走到新建，插入撞主键，页面只显示「服务器内部错误」。
// 删除是软删除，彻底清除后这一行也保留，所以归档中和已清除的编号都不能再用，要返回可以告诉操作人的编码。
func TestCreatingTenantWithDeletedTenantIdIsRejectedPostgres(t *testing.T) {
	for _, archiveStatus := range []string{"archived", "purged"} {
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
					ExpireAt: time.Now().AddDate(1, 0, 0).Format("2006-01-02 15:04:05"), GraceDays: 7, Status: consts.TenantStatusEnabled})
				if reason, _, ok := inputerror.ClientText(ctx, err); !ok || reason != "tenant.id_used_by_deleted_tenant" {
					return fmt.Errorf("creating a tenant with a deleted tenant's id must return tenant.id_used_by_deleted_tenant, got %v", err)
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
					ExpireAt: time.Now().AddDate(1, 0, 0).Format("2006-01-02 15:04:05"), GraceDays: 7, Status: consts.TenantStatusEnabled}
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
