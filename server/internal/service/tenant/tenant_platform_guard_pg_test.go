package tenant

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gtime"

	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/library/bizctx"
	"vogo/internal/library/inputerror"
	"vogo/internal/library/pgmodel"
	"vogo/internal/model"
	"vogo/internal/model/do"
	tenantruntime "vogo/internal/service/tenant/runtime"
	"vogo/internal/test/bizfixture"
	"vogo/internal/test/pgtest"
	"vogo/utility/snowflake"
)

// insertGuardPackageTx 建一个启用的套餐，返回 ID。
func insertGuardPackageTx(ctx context.Context, tx gdb.TX, status int) (string, error) {
	id := fmt.Sprint(snowflake.GenID())
	_, err := pgmodel.PublicTX(ctx, tx, dao.TenantPackage).Data(do.TenantPackage{
		Id: id, Name: "守卫套餐" + id, Code: "guard_" + id, MaxUsers: 5, MaxStorage: 100, Status: status,
	}).Insert()
	return id, err
}

// insertGuardTenantTx 建一个使用 packageID 的租户，返回 ID。
func insertGuardTenantTx(ctx context.Context, tx gdb.TX, packageID string, status int) (string, error) {
	id := fmt.Sprintf("guard_%d", snowflake.GenID()%1_000_000_000)
	_, err := pgmodel.PublicTX(ctx, tx, dao.Tenant).Data(do.Tenant{
		Id: id, Name: "守卫租户", PackageId: packageID, Status: status,
		ExpireAt: gtime.New(time.Now().Add(30 * 24 * time.Hour)), GraceDays: 7,
	}).Insert()
	return id, err
}

func platformTenantRow(ctx context.Context, tx gdb.TX) (gdb.Record, error) {
	return pgmodel.PublicTX(ctx, tx, dao.Tenant).Fields("package_id,expire_at,status,grace_days").Where(do.Tenant{Id: consts.DefaultTenantId}).One()
}

func TestTenantExpiryRespectsGraceAndPlatformPostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, _ bizfixture.Fixture) error {
		pkg, err := insertGuardPackageTx(ctx, tx, 1)
		if err != nil {
			return err
		}
		const (
			enabled  = consts.TenantStatusEnabled
			expired  = consts.TenantStatusExpired
			disabled = consts.TenantStatusDisabled
		)
		want := map[string]int{consts.DefaultTenantId: enabled}
		now := time.Now()
		for _, tc := range []struct {
			status, daysUntilExpiry, graceDays, expected int
		}{
			{enabled, 1, 7, enabled},
			{enabled, -1, 7, expired},
			{enabled, -1, 0, disabled},
			{expired, -8, 7, disabled},
			{disabled, -1, 7, disabled},
		} {
			id, err := insertGuardTenantTx(ctx, tx, pkg, tc.status)
			if err != nil {
				return err
			}
			_, err = pgmodel.PublicTX(ctx, tx, dao.Tenant).Where(do.Tenant{Id: id}).Data(do.Tenant{
				ExpireAt: gtime.New(now.AddDate(0, 0, tc.daysUntilExpiry)), GraceDays: tc.graceDays,
			}).Update()
			if err != nil {
				return err
			}
			want[id] = tc.expected
		}
		// 同一轮应处理零宽限期，下一轮不应提前停用仍在宽限期内的租户。
		for round := 1; round <= 2; round++ {
			if err := NewTenantCronService().CheckExpire(ctx); err != nil {
				return err
			}
			for id, status := range want {
				got, err := pgmodel.PublicTX(ctx, tx, dao.Tenant).Fields("status").Where(do.Tenant{Id: id}).Value()
				if err != nil {
					return err
				}
				if got.Int() != status {
					return fmt.Errorf("round %d, tenant %s status = %d, want %d", round, id, got.Int(), status)
				}
			}
		}
		return nil
	})
}

// 修复前编辑平台租户 default 不受保护：在列表里正常编辑一次就会给它绑上套餐和到期时间，
// 到期后定时任务把平台租户标为过期再停用，套餐同步还会删掉平台菜单。
func TestPlatformTenantCannotBeBoundToAPackagePostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		ctx = bizctx.WithValues(ctx, bizctx.Values{TenantID: consts.DefaultTenantId, UserID: f.Actor})
		pkg, err := insertGuardPackageTx(ctx, tx, 1)
		if err != nil {
			return err
		}
		_, err = Default().Update(ctx, &model.TenantUpdateInput{Id: consts.DefaultTenantId, TenantCreateInput: model.TenantCreateInput{Name: "平台", ContactName: "平台", PackageId: pkg, ExpireAt: "2020-01-01T00:00:00Z", GraceDays: 0, Status: consts.TenantStatusDisabled}})
		if err == nil {
			return errors.New("binding the platform tenant to a package must be rejected")
		}
		if _, err = Default().Update(ctx, &model.TenantUpdateInput{Id: consts.DefaultTenantId, TenantCreateInput: model.TenantCreateInput{Name: "平台改名", ContactName: "平台", GraceDays: 7}}); err != nil {
			return fmt.Errorf("editing the platform tenant's name must still work: %w", err)
		}
		row, err := platformTenantRow(ctx, tx)
		if err != nil {
			return err
		}
		if !row["package_id"].IsNil() && row["package_id"].String() != "" || !row["expire_at"].IsNil() || row["status"].Int() != consts.TenantStatusEnabled {
			return fmt.Errorf("the platform tenant changed: %v", row)
		}
		// 数据库约束兜底：任何入口都不能让平台租户带上套餐、到期时间或非启用状态。
		if _, err = tx.ExecContext(ctx, "SAVEPOINT platform_check"); err != nil {
			return err
		}
		if _, err = tx.ExecContext(ctx, "UPDATE public.tenant SET expire_at=NOW() WHERE id='default'"); err == nil {
			return errors.New("the database must reject an expiry on the platform tenant")
		}
		_, err = tx.ExecContext(ctx, "ROLLBACK TO SAVEPOINT platform_check")
		return err
	})
}

// 修复前编辑接口整列写入到期时间和状态：只有 tenant:edit 的人能绕过续费、改状态各自的接口，
// 并发时还会用前端提交的旧值覆盖支付刚续上的时长。现在编辑不再写这两项。
func TestTenantEditDoesNotWriteExpiryOrStatusPostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		ctx = bizctx.WithValues(ctx, bizctx.Values{TenantID: consts.DefaultTenantId, UserID: f.Actor})
		pkg, err := insertGuardPackageTx(ctx, tx, 1)
		if err != nil {
			return err
		}
		tenant, err := insertGuardTenantTx(ctx, tx, pkg, consts.TenantStatusEnabled)
		if err != nil {
			return err
		}
		before, err := pgmodel.PublicTX(ctx, tx, dao.Tenant).Fields("expire_at").Where(do.Tenant{Id: tenant}).Value()
		if err != nil {
			return err
		}
		if _, err = Default().Update(ctx, &model.TenantUpdateInput{Id: tenant, TenantCreateInput: model.TenantCreateInput{Name: "改名", ContactName: "联系人", PackageId: pkg, ExpireAt: "2020-01-01T00:00:00Z", GraceDays: 7, Status: consts.TenantStatusDisabled}}); err != nil {
			return err
		}
		row, err := pgmodel.PublicTX(ctx, tx, dao.Tenant).Fields("name,expire_at,status").Where(do.Tenant{Id: tenant}).One()
		if err != nil {
			return err
		}
		if row["name"].String() != "改名" || row["status"].Int() != consts.TenantStatusEnabled || row["expire_at"].String() != before.String() {
			return fmt.Errorf("edit must only change the profile, got %v", row)
		}
		return nil
	})
}

// 修复前套餐 ID 不校验：编辑成不存在的套餐后，用户数和存储配额按 0（不限）计算，等于绕过 tenant:quota。
// 宽限天数也没有范围，超大值会让到期任务的整条更新越界报错。
func TestTenantEditValidatesPackageAndGraceDaysPostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		ctx = bizctx.WithValues(ctx, bizctx.Values{TenantID: consts.DefaultTenantId, UserID: f.Actor})
		pkg, err := insertGuardPackageTx(ctx, tx, 1)
		if err != nil {
			return err
		}
		tenant, err := insertGuardTenantTx(ctx, tx, pkg, consts.TenantStatusEnabled)
		if err != nil {
			return err
		}
		edit := func(packageID string, graceDays int) error {
			_, err := Default().Update(ctx, &model.TenantUpdateInput{Id: tenant, TenantCreateInput: model.TenantCreateInput{Name: "租户", ContactName: "联系人", PackageId: packageID, GraceDays: graceDays}})
			return err
		}
		if err = edit("missing-package", 7); err == nil || !strings.Contains(err.Error(), "套餐") {
			return fmt.Errorf("a missing package must be rejected, got %v", err)
		}
		for _, days := range []int{-1, 366, 2147483647} {
			if err = edit(pkg, days); err == nil {
				return fmt.Errorf("grace days %d must be rejected", days)
			}
		}
		return edit(pkg, 365)
	})
}

// 修复前租户的套餐被删除后配额按 0（不限）计算；删除套餐也只检查启用中的租户，过期租户的套餐删掉后续费即可不限量使用。
func TestMissingPackageQuotaFailsClosedPostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		ctx = bizctx.WithValues(ctx, bizctx.Values{TenantID: consts.DefaultTenantId, UserID: f.Actor})
		pkg, err := insertGuardPackageTx(ctx, tx, 1)
		if err != nil {
			return err
		}
		tenant, err := insertGuardTenantTx(ctx, tx, pkg, consts.TenantStatusExpired)
		if err != nil {
			return err
		}
		if err = NewTenantPackageService().Delete(ctx, []string{pkg}); err == nil {
			return errors.New("a package still used by an expired tenant must not be deleted")
		}
		if _, err = pgmodel.PublicTX(ctx, tx, dao.TenantPackage).Where(do.TenantPackage{Id: pkg}).Data(g.Map{"deleted_at": gtime.Now()}).Update(); err != nil {
			return err
		}
		if err = tenantruntime.New().EnsureQuotaAvailable(ctx, tenant, "max_users", 1); err == nil {
			return errors.New("a tenant whose package is gone must not get unlimited users")
		}
		if err = tenantruntime.New().EnsureQuotaAvailable(ctx, consts.DefaultTenantId, "max_users", 1); err != nil {
			return fmt.Errorf("the platform tenant has no package and must stay unlimited: %w", err)
		}
		return nil
	})
}

// 修复前续费在事务外读到期时间、不加锁：与支付续期并发时，按旧值核对并覆盖，已付费的时长丢失。
// 现在续费在行锁后核对：支付已续到更晚时，这次续到更早的目标按「不能缩短」拒绝，付费续上的到期时间不变。
func TestRenewChecksTheLockedExpiryPostgres(t *testing.T) {
	ctx := withOperationLog(bizctx.WithValues(context.Background(), bizctx.Values{TenantID: consts.DefaultTenantId, UserID: 1}))
	start := time.Now().UTC().Add(24 * time.Hour).Truncate(time.Second)
	tenant := renewableTenant(t, start)
	paid := start.AddDate(1, 0, 0)
	target := start.AddDate(0, 6, 0)
	payment, err := g.DB().Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = payment.Exec("SELECT id FROM public.tenant WHERE id=$1 FOR UPDATE", tenant); err != nil {
		t.Fatal(err)
	}
	if _, err = payment.Exec("UPDATE public.tenant SET expire_at=$2 WHERE id=$1", tenant, paid); err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() {
		_, err := Default().Renew(ctx, &model.TenantRenewInput{Id: tenant, ExpireAt: target.Format(time.RFC3339)})
		done <- err
	}()
	time.Sleep(300 * time.Millisecond)
	if err = payment.Commit(); err != nil {
		t.Fatal(err)
	}
	if message, ok := inputerror.Message(<-done); !ok || message.Key != "tenant.renew_expire_at_not_after_current" {
		t.Fatalf("renewing to %s after the payment extended to %s must be rejected, got %v", target, paid, message.Key)
	}
	value, err := g.DB().GetValue(ctx, "SELECT expire_at FROM public.tenant WHERE id=$1", tenant)
	if err != nil {
		t.Fatal(err)
	}
	if got := value.GTime().Time.UTC(); !got.Equal(paid) {
		t.Fatalf("the paid expiry %s must be kept, got %s", paid, got)
	}
}

// renewableTenant 建一个有套餐、到期时间为 expireAt 的测试租户，可以续费；测试结束清掉续费记录和套餐。
func renewableTenant(t *testing.T, expireAt time.Time) string {
	t.Helper()
	tenant := pgtest.NewTenant(t)
	ctx := context.Background()
	pkg := fmt.Sprint(snowflake.GenID())
	if _, err := g.DB().Exec(ctx, "INSERT INTO public.tenant_package (id,name,code,status) VALUES ($1,$1,$1,1)", pkg); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_, _ = g.DB().Exec(ctx, "DELETE FROM public.tenant_renewal_record WHERE tenant_id=$1", tenant)
		_, _ = g.DB().Exec(ctx, "UPDATE public.tenant SET expire_at=NULL, package_id=NULL WHERE id=$1", tenant)
		_, _ = g.DB().Exec(ctx, "DELETE FROM public.tenant_package WHERE id=$1", pkg)
	})
	if _, err := g.DB().Exec(ctx, "UPDATE public.tenant SET expire_at=$2, package_id=$3 WHERE id=$1", tenant, expireAt, pkg); err != nil {
		t.Fatal(err)
	}
	return tenant
}

// 续费记录要分清平台续费和订单付款续费：订单号单独返回，不拼进备注；操作人返回名字，支付回调续上的没有操作人。
func TestRenewRecordsShowSourceAndOperatorPostgres(t *testing.T) {
	ctx := withOperationLog(bizctx.WithValues(context.Background(), bizctx.Values{TenantID: consts.DefaultTenantId, UserID: 1}))
	tenant := renewableTenant(t, time.Now().UTC().Add(24*time.Hour).Truncate(time.Second))
	target := time.Now().UTC().AddDate(0, 2, 0).Truncate(time.Second)
	if _, err := Default().Renew(ctx, &model.TenantRenewInput{Id: tenant, ExpireAt: target.Format(time.RFC3339), Remark: "manual"}); err != nil {
		t.Fatal(err)
	}
	if _, err := g.DB().Exec(ctx, `INSERT INTO public.tenant_renewal_record (id, tenant_id, source, order_no, new_expire_at, created_at)
		VALUES ($1, $2, 'order', 'ORD1', $3, now() + interval '1 second')`, fmt.Sprint(snowflake.GenID()), tenant, target.AddDate(0, 1, 0)); err != nil {
		t.Fatal(err)
	}

	output, err := Default().RenewRecords(ctx, &model.TenantRenewRecordListInput{TenantId: tenant, Page: 1, PageSize: 10})
	if err != nil {
		t.Fatal(err)
	}
	if len(output.Items) != 2 {
		t.Fatalf("want 2 renewal records, got %+v", output.Items)
	}
	paid, platform := output.Items[0], output.Items[1]
	if paid.Source != consts.TenantRenewalSourceOrder || paid.OrderNo != "ORD1" || paid.OperatorName != "" || paid.Remark != "" {
		t.Errorf("order renewal = %+v", paid)
	}
	if platform.Source != consts.TenantRenewalSourcePlatform || platform.OrderNo != "" || platform.OperatorName != "Admin (admin)" || platform.Remark != "manual" {
		t.Errorf("platform renewal = %+v", platform)
	}
}

// 修复前平台专属判断只看勾选的菜单本身：“续费”按钮（tenant:renew，path 为空）能放进套餐，
// 下发时会把上级的平台菜单一起带给租户；套餐也能保存不存在或已删除的菜单 ID。
func TestPackageMenusExcludePlatformSubtreesPostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		ctx = bizctx.WithValues(ctx, bizctx.Values{TenantID: consts.DefaultTenantId, UserID: f.Actor})
		save := func(menuIds []int64) error {
			return NewTenantPackageService().Create(ctx, &model.TenantPackageCreateInput{Name: fmt.Sprintf("平台菜单%d", snowflake.GenID()), Code: fmt.Sprintf("pm_%d", snowflake.GenID()), MenuIds: menuIds, Status: 1})
		}
		if err := save([]int64{4027}); err == nil {
			return errors.New("the platform renew button must not be assignable to a package")
		}
		if err := save([]int64{999999999999}); err == nil {
			return errors.New("a missing menu id must not be saved into a package")
		}
		return nil
	})
}

// 修复前删除套餐只检查未删除的租户：归档（删除后未清除）的租户还引用它时套餐也能删，之后这个租户无法恢复。
func TestPackageUsedByAnArchivedTenantCannotBeDeletedPostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		ctx = bizctx.WithValues(ctx, bizctx.Values{TenantID: consts.DefaultTenantId, UserID: f.Actor})
		pkg, err := insertGuardPackageTx(ctx, tx, 1)
		if err != nil {
			return err
		}
		tenant, err := insertGuardTenantTx(ctx, tx, pkg, consts.TenantStatusEnabled)
		if err != nil {
			return err
		}
		if _, err = tx.ExecContext(ctx, `UPDATE public.tenant SET deleted_at=NOW(), archive_status='archived', archived_at=NOW(), purge_after=NOW()+INTERVAL '30 days' WHERE id=$1`, tenant); err != nil {
			return err
		}
		if err = NewTenantPackageService().Delete(ctx, []string{pkg}); err == nil {
			return errors.New("a package used by an archived tenant must not be deleted")
		}
		return nil
	})
}

// 修复前删除套餐和下单之间没有锁：删除检查完待支付订单后，并发创建的订单仍会指向这个套餐，付款时无法履约。
// 现在下单对套餐行加共享锁，删除加排他锁，删除会等下单提交后再检查。
func TestPackageDeleteWaitsForAnInFlightOrderPostgres(t *testing.T) {
	tenant := pgtest.NewTenant(t)
	ctx := platformAdminContext()
	pkg := fmt.Sprint(snowflake.GenID())
	if _, err := g.DB().Exec(ctx, "INSERT INTO public.tenant_package (id,name,code,status) VALUES ($1,$1,$1,1)", pkg); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_, _ = g.DB().Exec(context.Background(), "DELETE FROM public.tenant_order WHERE package_id=$1", pkg)
		_, _ = g.DB().Exec(context.Background(), "DELETE FROM public.tenant_package WHERE id=$1", pkg)
	})
	order, err := g.DB().Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = order.Exec("SELECT id FROM public.tenant_package WHERE id=$1 AND deleted_at IS NULL FOR SHARE", pkg); err != nil {
		t.Fatal(err)
	}
	if _, err = order.Exec("INSERT INTO public.tenant_order (id,tenant_id,package_id,order_no,amount_cents,currency,months,status) VALUES ($1,$2,$3,$1,100,'CNY',1,1)",
		fmt.Sprint(snowflake.GenID()), tenant, pkg); err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() { done <- NewTenantPackageService().Delete(ctx, []string{pkg}) }()
	select {
	case err = <-done:
		_ = order.Rollback()
		t.Fatalf("deleting the package must wait for the in-flight order, returned %v", err)
	case <-time.After(300 * time.Millisecond):
	}
	if err = order.Commit(); err != nil {
		t.Fatal(err)
	}
	if err = <-done; err == nil {
		t.Fatal("a package with a pending order must not be deleted")
	}
}

func TestTenantBatchStatusIsAtomicPostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		pkg, err := insertGuardPackageTx(ctx, tx, 1)
		if err != nil {
			return err
		}
		a, err := insertGuardTenantTx(ctx, tx, pkg, 1)
		if err != nil {
			return err
		}
		b, err := insertGuardTenantTx(ctx, tx, pkg, 1)
		if err != nil {
			return err
		}
		for _, id := range []string{consts.DefaultTenantId, "missing_tenant"} {
			if err := Default().BatchStatus(ctx, []string{a, id}, 2); err == nil {
				return fmt.Errorf("invalid tenant %s was accepted", id)
			}
		}
		if err := Default().BatchStatus(ctx, []string{b, a, a}, 2); err != nil {
			return err
		}
		if err := Default().BatchStatus(ctx, []string{a}, 2); err == nil {
			return fmt.Errorf("stale selection accepted")
		}
		if _, err := pgmodel.PublicTX(ctx, tx, dao.Tenant).Where(do.Tenant{Id: b}).Data(do.Tenant{ExpireAt: gtime.New(time.Now().Add(-time.Hour))}).Update(); err != nil {
			return err
		}
		if err := Default().BatchStatus(ctx, []string{a, b}, 1); err == nil {
			return fmt.Errorf("expired tenant was accepted")
		}
		n, err := pgmodel.PublicTX(ctx, tx, dao.Tenant).WhereIn("id", []string{a, b}).Where(do.Tenant{Status: 2}).Count()
		if err != nil || n != 2 {
			return fmt.Errorf("rollback left %d disabled tenants: %v", n, err)
		}
		if len(f.OperationLog.Changes()) != 2 {
			return fmt.Errorf("expected two audited changes, got %v", f.OperationLog.Changes())
		}
		return nil
	})
}

// 单个租户启停和批量一样：没过期的租户能在启用、停用之间切换；已过期的租户不能直接点「启用」，要先续费。
func TestTenantSetStatusRejectsEnablingAnExpiredTenantPostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		pkg, err := insertGuardPackageTx(ctx, tx, 1)
		if err != nil {
			return err
		}
		live, err := insertGuardTenantTx(ctx, tx, pkg, 1)
		if err != nil {
			return err
		}
		expired, err := insertGuardTenantTx(ctx, tx, pkg, 1)
		if err != nil {
			return err
		}
		if _, err := tx.Exec("UPDATE public.tenant SET status=3, expire_at=NOW()-INTERVAL '1 day' WHERE id=$1", expired); err != nil {
			return err
		}
		if err := Default().SetStatus(ctx, live, 2); err != nil {
			return fmt.Errorf("disabling a live tenant: %w", err)
		}
		if err := bizfixture.ExpectClientError(Default().SetStatus(ctx, expired, 1), "tenant.status_expired_renew_first"); err != nil {
			return err
		}
		return nil
	})
}
