package tenant

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"
	"golang.org/x/crypto/bcrypt"

	"vogo/internal/consts"
	"vogo/internal/library/bizctx"
	"vogo/internal/library/i18n"
	"vogo/internal/library/inputerror"
	"vogo/internal/library/tenancy"
	"vogo/internal/model"
	"vogo/internal/model/entity"
	systemmaintenance "vogo/internal/service/system/maintenance"
	tenantbackup "vogo/internal/service/tenant/backup"
	tenantruntime "vogo/internal/service/tenant/runtime"
	"vogo/internal/test/bizfixture"
	"vogo/internal/test/pgtest"
	"vogo/utility/snowflake"
)

// createTenantNow 走新增租户的逻辑把租户排进后台创建，再把排队的建租户处理完：测试不起后台任务，处理完租户才建好。
func createTenantNow(t *testing.T, ctx context.Context, input *model.TenantUpdateInput) *model.TenantWriteOutput {
	t.Helper()
	output, err := createAs(ctx, input)
	if err != nil {
		t.Fatal(err)
	}
	if err = Default().ProcessProvisions(ctx); err != nil {
		t.Fatal(err)
	}
	// 备份、恢复要先设维护，做完不自动解除：测试结束时解除，不留下维护中的租户（重新加密、存储迁移会一直等它解除）。
	t.Cleanup(func() {
		if _, err := g.DB().Exec(context.Background(), "DELETE FROM public.tenant_maintenance WHERE tenant_id=$1", output.Id); err != nil {
			t.Errorf("end maintenance: %v", err)
		}
	})
	return output
}

// createAs 用 input.Id 当作系统生成的租户号新增租户，只给本包测试用：对外的 Default() 总是自己生成租户号，请求里带的
// Id 只用来编辑和重新开通（重新开通照旧交给 Default()）。这里另建一个设了生成函数的服务实例，不改 Default() 的。
func createAs(ctx context.Context, input *model.TenantUpdateInput) (*model.TenantWriteOutput, error) {
	if input.Reprovision {
		return Default().Update(ctx, input)
	}
	if input.Id == "" {
		return Default().Create(ctx, &input.TenantCreateInput)
	}
	return createWithGeneratedIds(ctx, input, input.Id)
}

// createWithGeneratedIds 新增租户，生成租户号时依次给出 ids（用完重复最后一个）。
func createWithGeneratedIds(ctx context.Context, input *model.TenantUpdateInput, ids ...string) (*model.TenantWriteOutput, error) {
	req := input.TenantCreateInput
	next := 0
	service := &TenantService{tenantRuntimeSvc: Default().tenantRuntimeSvc, configSvc: Default().configSvc, tenantBackupSvc: Default().tenantBackupSvc, newTenantId: func() (string, error) {
		id := ids[min(next, len(ids)-1)]
		next++
		return id, nil
	}}
	return service.Create(ctx, &req)
}

// newProvisionPackage 建一个带「用户管理列表」菜单的启用套餐，返回编号。
func newProvisionPackage(t *testing.T, ctx context.Context) string {
	t.Helper()
	code := fmt.Sprintf("prov_%d", snowflake.GenID())
	if err := NewTenantPackageService().Create(ctx, &model.TenantPackageCreateInput{Name: code, Code: code, MenuIds: []int64{restoreTestMenuID}, Status: 1}); err != nil {
		t.Fatal(err)
	}
	id, err := g.DB().GetValue(ctx, "SELECT id FROM public.tenant_package WHERE code=$1", code)
	if err != nil {
		t.Fatal(err)
	}
	return id.String()
}

func newProvisionTenantID(prefix string) string {
	return fmt.Sprintf("%s_%d", prefix, snowflake.GenID()%1_000_000_000)
}

func provisionInput(tenantID, packageID string) *model.TenantUpdateInput {
	return &model.TenantUpdateInput{Id: tenantID, TenantCreateInput: model.TenantCreateInput{Name: "后台建租户", ContactName: "联系人", PackageId: packageID, ExpireAt: time.Now().AddDate(1, 0, 0).Format(time.RFC3339), GraceDays: 7, Status: consts.TenantStatusEnabled}}
}

// queueProvision 把一个租户排进后台创建但不处理，测试结束时删掉还在排队的行。
func queueProvision(t *testing.T, ctx context.Context, input *model.TenantUpdateInput) *model.TenantWriteOutput {
	t.Helper()
	output, err := createAs(ctx, input)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_, _ = g.DB().Exec(context.Background(), "DELETE FROM public.tenant_provision WHERE tenant_id=$1", output.Id)
	})
	return output
}

type provisionRow struct {
	State    string `json:"state"`
	Attempts int    `json:"attempts"`
	Error    string `json:"error"`
	// WaitSeconds 是离下次可以领取还有几秒。
	WaitSeconds float64 `json:"wait_seconds"`
}

// readProvision 读排队的行，行不在了返回 nil。
func readProvision(t *testing.T, tenantID string) *provisionRow {
	t.Helper()
	record, err := g.DB().GetOne(context.Background(), `SELECT state, attempts, error,
		EXTRACT(EPOCH FROM next_attempt_at - NOW())::float8 AS wait_seconds FROM public.tenant_provision WHERE tenant_id=$1`, tenantID)
	if err != nil {
		t.Fatal(err)
	}
	if record.IsEmpty() {
		return nil
	}
	var row provisionRow
	if err = record.Struct(&row); err != nil {
		t.Fatal(err)
	}
	return &row
}

func provisionCount(t *testing.T, query string, args ...any) int {
	t.Helper()
	value, err := g.DB().GetValue(context.Background(), query, args...)
	if err != nil {
		t.Fatal(err)
	}
	return value.Int()
}

func requireReason(t *testing.T, err error, want string) {
	t.Helper()
	if message, ok := inputerror.Message(err); !ok || message.Key != want {
		t.Fatalf("want %s, got %v", want, err)
	}
}

// 新增租户只排进后台创建、返回只显示一次的管理员密码；后台处理后租户和它的全部初始数据在同一刻出现，排队的行删掉。
func TestTenantCreateQueuesAndTheProvisionerBuildsTheWholeTenantPostgres(t *testing.T) {
	pgtest.RequireDB(t)
	ctx := platformAdminContext()
	tenantID := newProvisionTenantID("prov")
	input := provisionInput(tenantID, newProvisionPackage(t, ctx))
	input.Domain = tenantID + ".provision.test"

	output := queueProvision(t, ctx, input)
	if output.Id != tenantID || !output.Provisioning || len(output.AdminPassword) != tenantAdminPasswordLength {
		t.Fatalf("creating a tenant must queue it and return the initial admin password once, got %+v", output)
	}
	if row := readProvision(t, tenantID); row == nil || row.State != tenantProvisionPending || row.Attempts != 0 {
		t.Fatalf("the tenant must wait in the queue, got %+v", row)
	}
	if n := provisionCount(t, "SELECT count(*) FROM public.tenant WHERE id=$1", tenantID); n != 0 {
		t.Fatal("the tenant must not exist before the provisioner builds it")
	}

	if err := Default().ProcessProvisions(ctx); err != nil {
		t.Fatal(err)
	}
	if row := readProvision(t, tenantID); row != nil {
		t.Fatalf("the queued row must be removed once the tenant is built, got %+v", row)
	}
	if n := provisionCount(t, "SELECT count(*) FROM public.tenant WHERE id=$1 AND name=$2 AND domain=$3 AND package_id=$4 AND created_by=1",
		tenantID, input.Name, input.Domain, input.PackageId); n != 1 {
		t.Fatal("the tenant row must carry the submitted profile and creator")
	}
	partitions := provisionCount(t, `SELECT count(*) FROM pg_inherits i JOIN pg_class child ON child.oid = i.inhrelid
		JOIN pg_class parent ON parent.oid = i.inhparent
		WHERE parent.relnamespace = 'shared'::regnamespace AND parent.relkind = 'p'
		  AND pg_get_expr(child.relpartbound, child.oid) = format('FOR VALUES IN (%L)', $1::text)`, tenantID)
	parents := provisionCount(t, "SELECT count(*) FROM pg_class WHERE relnamespace = 'shared'::regnamespace AND relkind = 'p'")
	if partitions != parents {
		t.Fatalf("every tenant business table must have a partition: %d of %d", partitions, parents)
	}
	admin, err := g.DB().GetOne(ctx, "SELECT id, password FROM shared.admin_user WHERE tenant_id=$1 AND username='admin'", tenantID)
	if err != nil {
		t.Fatal(err)
	}
	if bcrypt.CompareHashAndPassword([]byte(admin["password"].String()), []byte(output.AdminPassword)) != nil {
		t.Fatal("the returned initial password must log in as the tenant admin")
	}
	for name, query := range map[string]string{
		"employee":       "SELECT count(*) FROM shared.admin_employee WHERE tenant_id=$1 AND user_id=$2",
		"admin role":     "SELECT count(*) FROM shared.admin_user_role ur JOIN shared.admin_role r ON r.tenant_id=ur.tenant_id AND r.id=ur.role_id WHERE ur.tenant_id=$1 AND ur.user_id=$2 AND r.code='" + consts.RoleCodeTenantAdmin + "'",
		"role menus":     "SELECT count(*) > 0 FROM shared.admin_role_menu rm JOIN shared.admin_user_role ur ON ur.tenant_id=rm.tenant_id AND ur.role_id=rm.role_id WHERE rm.tenant_id=$1 AND ur.user_id=$2",
		"runtime":        "SELECT count(*) FROM shared.agent_runtime_environment WHERE tenant_id=$1 AND code='default' AND is_default AND $2::bigint > 0",
		"agent settings": "SELECT count(*) FROM shared.agent_configuration WHERE tenant_id=$1 AND agent_type='task' AND $2::bigint > 0",
		"package menu":   "SELECT count(*) FROM shared.admin_menu WHERE tenant_id=$1 AND auth_code='system:user:list' AND $2::bigint > 0",
	} {
		if n := provisionCount(t, query, tenantID, admin["id"].Int64()); n != 1 {
			t.Errorf("%s: got %d", name, n)
		}
	}
}

// 租户号、域名被租户或创建中的租户占着时新增直接报错；编辑租户也不能改成创建中的租户先占住的域名，创建中的租户用着的套餐不能删。
func TestTenantCreateRejectsIdsAndDomainsHeldByQueuedTenantsPostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		ctx = bizctx.WithValues(ctx, bizctx.Values{TenantID: consts.DefaultTenantId, UserID: f.Actor})
		pkg, err := insertGuardPackageTx(ctx, tx, consts.StatusEnabled)
		if err != nil {
			return err
		}
		queued := provisionInput(newProvisionTenantID("held"), pkg)
		queued.Domain = queued.Id + ".provision.test"
		if _, err = createAs(ctx, queued); err != nil {
			return err
		}
		sameID := provisionInput(queued.Id, pkg)
		if _, err = createAs(ctx, sameID); !hasReason(err, "tenant.id_generation_failed") {
			return fmt.Errorf("a tenant id held by a queued tenant must be rejected, got %v", err)
		}
		sameDomain := provisionInput(newProvisionTenantID("held"), pkg)
		sameDomain.Domain = strings.ToUpper(queued.Domain)
		if _, err = createAs(ctx, sameDomain); !hasReason(err, "tenant.domain_taken") {
			return fmt.Errorf("a domain held by a queued tenant must be rejected, got %v", err)
		}
		if err = NewTenantPackageService().Delete(ctx, []string{pkg}); !hasReason(err, "tenant.package_has_tenants") {
			return fmt.Errorf("a package used by a queued tenant must not be deleted, got %v", err)
		}
		existing, err := insertGuardTenantTx(ctx, tx, pkg, consts.TenantStatusEnabled)
		if err != nil {
			return err
		}
		if _, err = Default().Update(ctx, &model.TenantUpdateInput{Id: existing, TenantCreateInput: model.TenantCreateInput{Name: "改域名", ContactName: "联系人", PackageId: pkg, Domain: queued.Domain, GraceDays: 7}}); !hasReason(err, "tenant.domain_taken") {
			return fmt.Errorf("editing a tenant onto a queued tenant's domain must be rejected, got %v", err)
		}
		return nil
	})
}

// 生成的租户号撞上租户或创建中的租户时重新生成，用没被占用的那个；一直撞上时报「没能生成可用的租户编号」（管理员没有
// 选过编号，提示联系研发），不会排进去。
func TestTenantCreateRegeneratesTakenIdsPostgres(t *testing.T) {
	pgtest.RequireDB(t)
	ctx := platformAdminContext()
	pkg := newProvisionPackage(t, ctx)
	taken := queueProvision(t, ctx, provisionInput(newProvisionTenantID("gen"), pkg)).Id
	fresh := newProvisionTenantID("gen")
	output, err := createWithGeneratedIds(ctx, provisionInput("", pkg), taken, fresh)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_, _ = g.DB().Exec(context.Background(), "DELETE FROM public.tenant_provision WHERE tenant_id=$1", output.Id)
	})
	if output.Id != fresh {
		t.Fatalf("a taken generated id must be regenerated, got %q want %q", output.Id, fresh)
	}
	_, err = createWithGeneratedIds(ctx, provisionInput("", pkg), taken)
	requireReason(t, err, "tenant.id_generation_failed")
}

func hasReason(err error, want string) bool {
	message, ok := inputerror.Message(err)
	return ok && message.Key == want
}

// 两个人同时新增、生成到同一个租户号：两边开头的检查都查不到，后排队的一方等先排队的一方提交后撞上主键。管理员没有选过
// 编号，报「没能生成可用的租户编号」提示联系研发。
func TestConcurrentTenantCreateWithSameIdIsRejectedPostgres(t *testing.T) {
	pgtest.RequireDB(t)
	ctx := platformAdminContext()
	pkg := newProvisionPackage(t, ctx)
	tenantID := newProvisionTenantID("race")
	t.Cleanup(func() {
		_, _ = g.DB().Exec(context.Background(), "DELETE FROM public.tenant_provision WHERE tenant_id=$1", tenantID)
	})
	first, err := g.DB().Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = first.Exec(`INSERT INTO public.tenant_provision (tenant_id, name, package_id, expire_at, admin_user_id, admin_password_hash)
		VALUES ($1, $1, $2, NOW() + INTERVAL '1 year', 1, 'x')`, tenantID, pkg); err != nil {
		_ = first.Rollback()
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() {
		_, err := createAs(ctx, provisionInput(tenantID, pkg))
		done <- err
	}()
	select {
	case err = <-done:
		_ = first.Rollback()
		t.Fatalf("the second create must wait for the first one to be queued, returned %v", err)
	case <-time.After(300 * time.Millisecond):
	}
	if err = first.Commit(); err != nil {
		t.Fatal(err)
	}
	requireReason(t, <-done, "tenant.id_generation_failed")
}

// 排队之后、建好之前租户号或域名被用掉（比如已删除的租户恢复后用回原来的域名）：处理时撞上冲突直接标为创建失败，失败原因按查看人的语言显示。
func TestTenantProvisionFailsOnConflictsFoundWhileBuildingPostgres(t *testing.T) {
	pgtest.RequireDB(t)
	ctx := platformAdminContext()
	pkg := newProvisionPackage(t, ctx)
	idTaken := queueProvision(t, ctx, provisionInput(newProvisionTenantID("taken"), pkg)).Id
	domainInput := provisionInput(newProvisionTenantID("taken"), pkg)
	domainInput.Domain = domainInput.Id + ".provision.test"
	domainTaken := queueProvision(t, ctx, domainInput).Id
	t.Cleanup(func() {
		_, _ = g.DB().Exec(context.Background(), "DELETE FROM public.tenant WHERE id=$1", idTaken)
	})
	if _, err := g.DB().Exec(ctx, "INSERT INTO public.tenant (id, name, package_id, status, domain) VALUES ($1, $1, $2, 1, $3)",
		idTaken, pkg, strings.ToUpper(domainInput.Domain)); err != nil {
		t.Fatal(err)
	}

	if err := Default().ProcessProvisions(ctx); err == nil {
		t.Fatal("conflicting provisions must report their failures")
	}
	for tenantID, reason := range map[string]string{idTaken: "tenant.id_generation_failed", domainTaken: "tenant.domain_taken"} {
		if row := readProvision(t, tenantID); row == nil || row.State != tenantProvisionFailed || row.Attempts != 1 || row.Error != reason {
			t.Errorf("%s: a conflict is permanent and must fail at once with %s, got %+v", tenantID, reason, row)
		}
	}
	if n := provisionCount(t, "SELECT count(*) FROM shared.admin_user WHERE tenant_id=$1", idTaken); n != 0 {
		t.Fatal("a failed provision must not write any tenant data")
	}
	english := bizctx.WithValues(ctx, bizctx.Values{Language: "en-US"})
	list, err := Default().ListProvisions(english)
	if err != nil {
		t.Fatal(err)
	}
	found := 0
	for _, item := range list.Items {
		switch item.Id {
		case idTaken:
			found++
			if item.State != tenantProvisionFailed || item.Error != i18n.Text(i18n.EnUS, "tenant.id_generation_failed", nil) || item.CreatedAt == nil {
				t.Errorf("the failure reason must be shown in the viewer's language, got %+v", item)
			}
		case domainTaken:
			found++
		}
	}
	if found != 2 {
		t.Fatalf("the list must show both failed tenants, found %d", found)
	}
}

// 临时失败（锁等待超时等）回到排队，按 10 秒、30 秒推后；第 3 次仍失败标为创建失败。重试清零后能建好；重试、取消认状态。
func TestTenantProvisionRetriesTransientFailuresThenGivesUpPostgres(t *testing.T) {
	pgtest.RequireDB(t)
	ctx := platformAdminContext()
	pkg := newProvisionPackage(t, ctx)
	tenantID := queueProvision(t, ctx, provisionInput(newProvisionTenantID("retry"), pkg)).Id
	readyNow := func() {
		if _, err := g.DB().Exec(ctx, "UPDATE public.tenant_provision SET next_attempt_at=NOW() WHERE tenant_id=$1", tenantID); err != nil {
			t.Fatal(err)
		}
	}

	// 第 1 次：别的事务占着一张父表，挂分区等满 5 秒放弃。
	holder, err := g.DB().Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = holder.Exec("LOCK TABLE shared.admin_user IN SHARE UPDATE EXCLUSIVE MODE"); err != nil {
		_ = holder.Rollback()
		t.Fatal(err)
	}
	err = Default().ProcessProvisions(ctx)
	_ = holder.Rollback()
	requireReasonIn(t, err, "tenant.partition_busy")
	if row := readProvision(t, tenantID); row == nil || row.State != tenantProvisionPending || row.Attempts != 1 ||
		row.Error != "tenant.partition_busy" || row.WaitSeconds < 5 || row.WaitSeconds > 10 {
		t.Fatalf("a transient failure must go back to the queue for 10 seconds, got %+v", row)
	}

	// 第 2、3 次：套餐菜单读不出来。
	if _, err = g.DB().Exec(ctx, `UPDATE public.tenant_package SET menu_ids='"broken"'::jsonb WHERE id=$1`, pkg); err != nil {
		t.Fatal(err)
	}
	readyNow()
	if err = Default().ProcessProvisions(ctx); err == nil {
		t.Fatal("the second attempt must fail")
	}
	if row := readProvision(t, tenantID); row == nil || row.State != tenantProvisionPending || row.Attempts != 2 ||
		row.WaitSeconds < 25 || row.WaitSeconds > 30 {
		t.Fatalf("the second failure must wait 30 seconds, got %+v", row)
	}
	readyNow()
	if err = Default().ProcessProvisions(ctx); err == nil {
		t.Fatal("the third attempt must fail")
	}
	if row := readProvision(t, tenantID); row == nil || row.State != tenantProvisionFailed || row.Attempts != 3 || row.Error == "" {
		t.Fatalf("the third failure must give up, got %+v", row)
	}

	requireReason(t, Default().CancelProvision(ctx, "missing_"+tenantID), "tenant.provision_not_found")
	if err = Default().RetryProvision(ctx, tenantID); err != nil {
		t.Fatal(err)
	}
	if row := readProvision(t, tenantID); row == nil || row.State != tenantProvisionPending || row.Attempts != 0 || row.Error != "" {
		t.Fatalf("retrying must queue the tenant again from scratch, got %+v", row)
	}
	requireReason(t, Default().RetryProvision(ctx, tenantID), "tenant.provision_not_failed")
	if _, err = g.DB().Exec(ctx, "UPDATE public.tenant_package SET menu_ids=$2::jsonb WHERE id=$1", pkg, fmt.Sprintf("[%d]", restoreTestMenuID)); err != nil {
		t.Fatal(err)
	}
	if err = Default().ProcessProvisions(ctx); err != nil {
		t.Fatal(err)
	}
	if n := provisionCount(t, "SELECT count(*) FROM public.tenant WHERE id=$1", tenantID); n != 1 {
		t.Fatal("the retried tenant must be built")
	}
	requireReason(t, Default().RetryProvision(ctx, tenantID), "tenant.provision_not_found")
}

// requireReasonIn 要求汇总的报错里有一条是这个编码。
func requireReasonIn(t *testing.T, err error, want string) {
	t.Helper()
	var joined interface{ Unwrap() []error }
	if errors.As(err, &joined) {
		for _, item := range joined.Unwrap() {
			if hasReason(item, want) {
				return
			}
		}
	}
	if !hasReason(err, want) {
		t.Fatalf("want %s, got %v", want, err)
	}
}

// 排队和创建失败的可以取消（行删掉，租户号放开），正在创建的不能取消也不能重试；列表按提交时间排。
func TestTenantProvisionCancelAndListFollowTheStatePostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		ctx = bizctx.WithValues(ctx, bizctx.Values{TenantID: consts.DefaultTenantId, UserID: f.Actor})
		pkg, err := insertGuardPackageTx(ctx, tx, consts.StatusEnabled)
		if err != nil {
			return err
		}
		ids := map[string]string{}
		for i, state := range []string{tenantProvisionPending, tenantProvisionRunning, tenantProvisionFailed} {
			ids[state] = newProvisionTenantID(state)
			if _, err = tx.Exec(`INSERT INTO public.tenant_provision (tenant_id, name, package_id, expire_at, admin_user_id,
				admin_password_hash, state, lease_until, created_at) VALUES ($1, $1, $2, NOW() + INTERVAL '1 year', 1, 'x', $3::text,
				CASE WHEN $3::text = 'running' THEN NOW() + INTERVAL '10 minutes' END, NOW() - $4 * INTERVAL '1 second')`,
				ids[state], pkg, state, 30-i); err != nil {
				return err
			}
		}
		list, err := Default().ListProvisions(ctx)
		if err != nil {
			return err
		}
		var order []string
		for _, item := range list.Items {
			for state, id := range ids {
				if item.Id == id {
					order = append(order, state)
				}
			}
		}
		if strings.Join(order, ",") != "pending,running,failed" {
			return fmt.Errorf("the list must be in submission order, got %v", order)
		}
		if err = Default().CancelProvision(ctx, ids[tenantProvisionRunning]); !hasReason(err, "tenant.provision_running") {
			return fmt.Errorf("a tenant being built must not be cancelled, got %v", err)
		}
		if err = Default().RetryProvision(ctx, ids[tenantProvisionRunning]); !hasReason(err, "tenant.provision_running") {
			return fmt.Errorf("a tenant being built must not be retried, got %v", err)
		}
		for _, state := range []string{tenantProvisionPending, tenantProvisionFailed} {
			if err = Default().CancelProvision(ctx, ids[state]); err != nil {
				return err
			}
		}
		left, err := tx.GetValue("SELECT string_agg(state, ',') FROM public.tenant_provision WHERE tenant_id = ANY($1)",
			"{"+ids[tenantProvisionPending]+","+ids[tenantProvisionRunning]+","+ids[tenantProvisionFailed]+"}")
		if err != nil {
			return err
		}
		if left.String() != tenantProvisionRunning {
			return fmt.Errorf("only the running provision must be left, got %q", left.String())
		}
		// 取消后租户号放开，可以再新增。
		if _, err = createAs(ctx, provisionInput(ids[tenantProvisionPending], pkg)); err != nil {
			return fmt.Errorf("a cancelled tenant id must be usable again: %v", err)
		}
		return nil
	})
}

// 处理它的 Server 中途退出、租约过期的行能被重新领到；原来的处理者再来时发现租约已被接手，不会重复建。被中断 3 次的标为创建失败。
func TestTenantProvisionLeaseExpiryHandsTheTenantToAnotherProcessorPostgres(t *testing.T) {
	pgtest.RequireDB(t)
	ctx := platformAdminContext()
	pkg := newProvisionPackage(t, ctx)
	tenantID := queueProvision(t, ctx, provisionInput(newProvisionTenantID("lease"), pkg)).Id

	first := claimOwn(t, ctx, tenantID)
	if first.Attempts != 1 {
		t.Fatalf("the first claim must be attempt 1, got %d", first.Attempts)
	}
	if _, ok, err := claimTenantProvision(ctx); err != nil || ok {
		t.Fatalf("a running provision with a live lease must not be claimed again, ok=%v err=%v", ok, err)
	}
	if _, err := g.DB().Exec(ctx, "UPDATE public.tenant_provision SET lease_until=NOW() - INTERVAL '1 second' WHERE tenant_id=$1", tenantID); err != nil {
		t.Fatal(err)
	}
	second := claimOwn(t, ctx, tenantID)
	if second.Attempts != 2 {
		t.Fatalf("an expired lease must be claimed again as attempt 2, got %d", second.Attempts)
	}
	if err := Default().provisionTenant(ctx, first); !errors.Is(err, errTenantProvisionLeaseLost) {
		t.Fatalf("the processor whose lease expired must give up, got %v", err)
	}
	if n := provisionCount(t, "SELECT count(*) FROM public.tenant WHERE id=$1", tenantID); n != 0 {
		t.Fatal("the processor whose lease expired must not build the tenant")
	}
	if err := Default().runTenantProvision(ctx, second); err != nil {
		t.Fatal(err)
	}
	if n := provisionCount(t, "SELECT count(*) FROM public.tenant WHERE id=$1", tenantID); n != 1 || readProvision(t, tenantID) != nil {
		t.Fatal("the new owner must build the tenant and remove the queued row")
	}

	interrupted := queueProvision(t, ctx, provisionInput(newProvisionTenantID("lease"), pkg)).Id
	if _, err := g.DB().Exec(ctx, `UPDATE public.tenant_provision SET state='running', attempts=3,
		lease_until=NOW() - INTERVAL '1 second' WHERE tenant_id=$1`, interrupted); err != nil {
		t.Fatal(err)
	}
	if err := Default().ProcessProvisions(ctx); err != nil {
		t.Fatal(err)
	}
	if row := readProvision(t, interrupted); row == nil || row.State != tenantProvisionFailed || row.Error != "tenant.provision_interrupted" {
		t.Fatalf("a provision interrupted on its third attempt must fail, got %+v", row)
	}
}

// claimOwn 领一行，要求领到的是这个租户。
func claimOwn(t *testing.T, ctx context.Context, tenantID string) entity.TenantProvision {
	t.Helper()
	job, ok, err := claimTenantProvision(ctx)
	if err != nil || !ok || job.TenantId != tenantID {
		t.Fatalf("must claim %s, got %s ok=%v err=%v", tenantID, job.TenantId, ok, err)
	}
	return job
}

// 别的 Server 正在建租户时排队等它提交，不算失败（以前等满 5 秒就失败一次，三次以后要人工重试）。排队期间套餐照常能改，
// 轮到以后按改过的套餐建。
func TestTenantProvisionQueuesBehindAnotherTenantsPartitionsPostgres(t *testing.T) {
	pgtest.RequireDB(t)
	ctx := platformAdminContext()
	pkg := newProvisionPackage(t, ctx)
	tenantID := queueProvision(t, ctx, provisionInput(newProvisionTenantID("queue"), pkg)).Id

	const roleList = 2020

	// 另一个租户的分区都挂上了，事务还没提交。
	building := newProvisionTenantID("building")
	builder, err := g.DB().Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = builder.Rollback() }()
	if _, err = builder.Exec("INSERT INTO public.tenant (id, name, status) VALUES ($1, $1, 1)", building); err != nil {
		t.Fatal(err)
	}
	if err = tenancy.EnsureTenantPartitionsTx(ctx, builder, building); err != nil {
		t.Fatal(err)
	}

	done := make(chan error, 1)
	go func() { done <- Default().ProcessProvisions(ctx) }()
	select {
	case err = <-done:
		t.Fatalf("the tenant must wait in line while another one is being built, got %v", err)
	case <-time.After(6 * time.Second): // 超过分区函数自己等父表锁的 5 秒
	}
	if row := readProvision(t, tenantID); row == nil || row.State != tenantProvisionRunning || row.Attempts != 1 {
		t.Fatalf("waiting in line must not use up another attempt, got %+v", row)
	}
	editCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	if _, err = g.DB().Exec(editCtx, "UPDATE public.tenant_package SET menu_ids=$2::jsonb WHERE id=$1",
		pkg, fmt.Sprintf("[%d,%d]", restoreTestMenuID, roleList)); err != nil {
		t.Fatalf("the package must stay editable while the tenant waits in line: %v", err)
	}

	if err = builder.Rollback(); err != nil {
		t.Fatal(err)
	}
	if err = <-done; err != nil {
		t.Fatal(err)
	}
	if row := readProvision(t, tenantID); row != nil {
		t.Fatalf("the tenant must be built once the other one is done, got %+v", row)
	}
	if n := provisionCount(t, "SELECT count(*) FROM shared.admin_menu WHERE tenant_id=$1 AND auth_code='system:role:list'", tenantID); n != 1 {
		t.Fatalf("the tenant must be built from the package as it is after the wait, got %d", n)
	}
}

// 两个处理者同时领同一行：别人锁着的行直接跳过不等；同时处理时只有一个建成。
func TestTwoProcessorsBuildAQueuedTenantOncePostgres(t *testing.T) {
	pgtest.RequireDB(t)
	ctx := platformAdminContext()
	pkg := newProvisionPackage(t, ctx)
	tenantID := queueProvision(t, ctx, provisionInput(newProvisionTenantID("once"), pkg)).Id

	holder, err := g.DB().Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = holder.Exec("SELECT 1 FROM public.tenant_provision WHERE tenant_id=$1 FOR UPDATE", tenantID); err != nil {
		_ = holder.Rollback()
		t.Fatal(err)
	}
	_, ok, err := claimTenantProvision(ctx)
	_ = holder.Rollback()
	if err != nil || ok {
		t.Fatalf("a row locked by another processor must be skipped without waiting, ok=%v err=%v", ok, err)
	}

	var wg sync.WaitGroup
	start := make(chan struct{})
	errs := make([]error, 2)
	for i := range errs {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			errs[i] = Default().ProcessProvisions(ctx)
		}()
	}
	close(start)
	wg.Wait()
	if err = errors.Join(errs...); err != nil {
		t.Fatal(err)
	}
	if n := provisionCount(t, "SELECT count(*) FROM shared.admin_user WHERE tenant_id=$1 AND username='admin'", tenantID); n != 1 {
		t.Fatalf("the tenant must be built exactly once, got %d admins", n)
	}
	if readProvision(t, tenantID) != nil {
		t.Fatal("the queued row must be removed")
	}
}

// 新增时一起填的配额覆盖值随排队的行保存，建好的租户带着这些值；没填的项和不填配额的租户用默认值（列为空）。
func TestTenantCreateCarriesQuotaOverridesIntoTheTenantPostgres(t *testing.T) {
	pgtest.RequireDB(t)
	ctx := platformAdminContext()
	pkg := newProvisionPackage(t, ctx)
	users, scale := int64(50), int64(20)
	withQuotas := provisionInput(newProvisionTenantID("quota"), pkg)
	withQuotas.Quotas = []model.TenantQuotaParam{
		{Key: "max_users", Value: &users}, {Key: "max_storage"}, {Key: tenantruntime.RateLimitScaleQuotaKey, Value: &scale},
	}
	withQuotasID := queueProvision(t, ctx, withQuotas).Id
	withoutQuotasID := queueProvision(t, ctx, provisionInput(newProvisionTenantID("quota"), pkg)).Id

	if err := Default().ProcessProvisions(ctx); err != nil {
		t.Fatal(err)
	}
	quotas := func(tenantID string) string {
		value, err := g.DB().GetValue(ctx, `SELECT concat_ws(',', COALESCE(quota_max_users::text, '-'),
			COALESCE(quota_max_storage::text, '-'), COALESCE(quota_rate_limit_scale::text, '-')) FROM public.tenant WHERE id=$1`, tenantID)
		if err != nil {
			t.Fatal(err)
		}
		return value.String()
	}
	if got := quotas(withQuotasID); got != "50,-,20" {
		t.Fatalf("the built tenant must carry the quotas filled in when creating it, got %s", got)
	}
	if got := quotas(withoutQuotasID); got != "-,-,-" {
		t.Fatalf("a tenant created without quotas must use the defaults, got %s", got)
	}
}

// 新增时填配额的校验同配额接口：取值越界直接报错；填了值要有调整配额的权限码，只有新增权限的账号不能借新增设配额。
func TestTenantCreateQuotasAreValidatedLikeTheQuotaAPIPostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		pkg, err := insertGuardPackageTx(ctx, tx, consts.StatusEnabled)
		if err != nil {
			return err
		}
		negative, users := int64(-1), int64(5)
		input := provisionInput(newProvisionTenantID("quota"), pkg)
		input.Quotas = []model.TenantQuotaParam{{Key: "max_users", Value: &negative}}
		if _, err = createAs(ctx, input); !hasReason(err, "tenant.quota_negative") {
			return fmt.Errorf("a negative quota must be rejected, got %v", err)
		}
		if err = bizfixture.SetActorPermissions(ctx, tx, f, 1, []string{"tenant:edit"}); err != nil {
			return err
		}
		input.Quotas = []model.TenantQuotaParam{{Key: "max_users", Value: &users}}
		if _, err = createAs(ctx, input); !hasReason(err, "tenant.quota_forbidden") {
			return fmt.Errorf("setting quotas without tenant:quota must be rejected, got %v", err)
		}
		// 没填值的配额项用默认值，不算设置配额。
		input.Quotas = []model.TenantQuotaParam{{Key: "max_users"}}
		if _, err = createAs(ctx, input); err != nil {
			return fmt.Errorf("quota items left at their defaults need no quota permission: %v", err)
		}
		return nil
	})
}

// tenantPurgeBatchesMax 是测试里清除一个租户最多跑的批数：测试租户的数据远少于一批。
const tenantPurgeBatchesMax = 10

// purgeDeletedTenant 让已删除的租户到期，按真实的清除流程（认领、逐批清除）把它的数据清完。
func purgeDeletedTenant(t *testing.T, ctx context.Context, tenantID string) {
	t.Helper()
	if _, err := g.DB().Exec(ctx, "UPDATE public.tenant SET purge_after=NOW()-INTERVAL '1 minute' WHERE id=$1", tenantID); err != nil {
		t.Fatal(err)
	}
	if claimed, err := systemmaintenance.ClaimTenantPurge(ctx, tenantID); err != nil || !claimed {
		t.Fatalf("the purge must claim the deleted tenant, claimed=%v err=%v", claimed, err)
	}
	for range tenantPurgeBatchesMax {
		completed, err := systemmaintenance.PurgeTenantDataBatch(ctx, tenancy.ScopeInfo{Id: tenantID})
		if err != nil {
			t.Fatal(err)
		}
		if completed {
			return
		}
	}
	t.Fatalf("the purge did not finish within %d batches", tenantPurgeBatchesMax)
}

func purgedListed(t *testing.T, ctx context.Context, tenantID string) bool {
	t.Helper()
	list, err := Default().ListPurged(ctx, &model.TenantPurgedListInput{Page: 1, PageSize: 100, Keyword: tenantID})
	if err != nil {
		t.Fatal(err)
	}
	for _, item := range list.Items {
		if item.Id == tenantID {
			return item.ArchivedAt != nil
		}
	}
	return false
}

// 数据已清除的租户用原租户号重新开通：同一事务里删掉旧租户行再按新增从零建，旧数据一条不带；管理员和密码都是新的；
// 以前的备份（删除前的归档）不能恢复到新租户上，照样能下载。
func TestReprovisioningAPurgedTenantStartsFromScratchPostgres(t *testing.T) {
	pgtest.RequireDB(t)
	useLocalBackupDirectory(t)
	ctx := platformAdminContext()
	pkg := newProvisionPackage(t, ctx)
	tenantID := newProvisionTenantID("reprov")
	old := provisionInput(tenantID, pkg)
	old.Name = "旧租户"
	createTenantNow(t, ctx, old)
	oldAdmin := int64(provisionCount(t, "SELECT id FROM shared.admin_user WHERE tenant_id=$1 AND username='admin'", tenantID))
	memberID := snowflake.GenID()
	execTenantSQL(t, ctx, tenantID, `INSERT INTO tenant_member (id,tenant_id,user_id,username,local_login_enabled) VALUES ($1,$2,'ab12345678',$3,false)`,
		memberID, tenantID, fmt.Sprintf("old_member_%d", memberID))
	deleteTenantNow(t, ctx, tenantID)
	archive, err := g.DB().GetValue(ctx, "SELECT id FROM public.tenant_backup_record WHERE tenant_id=$1 AND type='archive' AND status='success'", tenantID)
	if err != nil || archive.IsEmpty() {
		t.Fatalf("deleting the tenant must leave a finished archive: %v", err)
	}
	purgeDeletedTenant(t, ctx, tenantID)
	if !purgedListed(t, ctx, tenantID) {
		t.Fatal("the purged tenant must be listed for reactivation")
	}

	reopened := provisionInput(tenantID, pkg)
	reopened.Name = "重新开通的租户"
	reopened.Reprovision = true
	output := createTenantNow(t, ctx, reopened)
	if output.Id != tenantID || !output.Provisioning || output.AdminPassword == "" {
		t.Fatalf("reactivating must queue the tenant and return a new initial password, got %+v", output)
	}

	state, err := g.DB().GetOne(ctx, `SELECT name, archive_status, deleted_at IS NULL AND archived_at IS NULL AND purge_after IS NULL AS live,
		created_at > (SELECT created_at FROM public.tenant_backup_record WHERE id=$2) AS reopened FROM public.tenant WHERE id=$1`, tenantID, archive.String())
	if err != nil {
		t.Fatal(err)
	}
	if state["name"].String() != reopened.Name || state["archive_status"].String() != "active" || !state["live"].Bool() || !state["reopened"].Bool() {
		t.Fatalf("the reactivated tenant must be a new live tenant row, got %v", state.Map())
	}
	if purgedListed(t, ctx, tenantID) {
		t.Fatal("a reactivated tenant must leave the purged list")
	}
	admin, err := g.DB().GetOne(ctx, "SELECT id, password FROM shared.admin_user WHERE tenant_id=$1 AND username='admin'", tenantID)
	if err != nil {
		t.Fatal(err)
	}
	if admin["id"].Int64() == oldAdmin || bcrypt.CompareHashAndPassword([]byte(admin["password"].String()), []byte(output.AdminPassword)) != nil {
		t.Fatal("the reactivated tenant must get a new administrator with the newly returned password")
	}
	if n := provisionCount(t, "SELECT count(*) FROM shared.tenant_member WHERE tenant_id=$1", tenantID); n != 0 {
		t.Fatalf("no old data may come back, found %d members", n)
	}
	partitions := provisionCount(t, `SELECT count(*) FROM pg_inherits i JOIN pg_class child ON child.oid = i.inhrelid
		JOIN pg_class parent ON parent.oid = i.inhparent
		WHERE parent.relnamespace = 'shared'::regnamespace AND parent.relkind = 'p'
		  AND pg_get_expr(child.relpartbound, child.oid) = format('FOR VALUES IN (%L)', $1::text)`, tenantID)
	if parents := provisionCount(t, "SELECT count(*) FROM pg_class WHERE relnamespace = 'shared'::regnamespace AND relkind = 'p'"); partitions != parents {
		t.Fatalf("the reactivated tenant must get every partition again: %d of %d", partitions, parents)
	}

	_, err = tenantbackup.Default().Restore(ctx, &model.TenantBackupRestoreInput{Id: archive.String()})
	requireReason(t, err, "tenant.backup_before_reprovision")
	if _, err = tenantbackup.Default().Download(ctx, archive.String()); err != nil {
		t.Fatalf("an old backup must still be downloadable: %v", err)
	}
}

// 只有数据已清除的租户能重新开通；排队之后旧租户行已不是已清除的（被别的路径改了），后台处理时直接标为创建失败、不动它。
func TestReprovisionOnlyAppliesToPurgedTenantsPostgres(t *testing.T) {
	pgtest.RequireDB(t)
	ctx := platformAdminContext()
	pkg := newProvisionPackage(t, ctx)
	insertPurged := func(id string) {
		t.Cleanup(func() { _, _ = g.DB().Exec(context.Background(), "DELETE FROM public.tenant WHERE id=$1", id) })
		if _, err := g.DB().Exec(ctx, `INSERT INTO public.tenant (id, name, package_id, status, deleted_at, archive_status, archived_at, purge_after)
			VALUES ($1, $1, $2, 1, NOW(), 'purged', NOW(), NOW())`, id, pkg); err != nil {
			t.Fatal(err)
		}
	}
	reprovision := func(id string) *model.TenantUpdateInput {
		input := provisionInput(id, pkg)
		input.Reprovision = true
		return input
	}
	_, err := Default().Update(ctx, reprovision(newProvisionTenantID("missing")))
	requireReason(t, err, "tenant.reprovision_not_purged")
	archived := newProvisionTenantID("archived")
	insertPurged(archived)
	if _, err = g.DB().Exec(ctx, "UPDATE public.tenant SET archive_status='archived' WHERE id=$1", archived); err != nil {
		t.Fatal(err)
	}
	_, err = Default().Update(ctx, reprovision(archived))
	requireReason(t, err, "tenant.reprovision_not_purged")

	changed := newProvisionTenantID("changed")
	insertPurged(changed)
	queueProvision(t, ctx, reprovision(changed))
	// 同一个已清除的租户已在重新开通中：管理员选的是这个原租户号，报「已被占用」。
	_, err = Default().Update(ctx, reprovision(changed))
	requireReason(t, err, "tenant.id_taken")
	if _, err = g.DB().Exec(ctx, `UPDATE public.tenant SET deleted_at=NULL, archive_status='active', archived_at=NULL, purge_after=NULL
		WHERE id=$1`, changed); err != nil {
		t.Fatal(err)
	}
	if err = Default().ProcessProvisions(ctx); err == nil {
		t.Fatal("reactivating a tenant that is no longer purged must fail")
	}
	if row := readProvision(t, changed); row == nil || row.State != tenantProvisionFailed || row.Error != "tenant.reprovision_not_purged" {
		t.Fatalf("the provision must fail at once, got %+v", row)
	}
	if n := provisionCount(t, "SELECT count(*) FROM public.tenant WHERE id=$1 AND deleted_at IS NULL AND name=$1", changed); n != 1 {
		t.Fatal("the existing tenant row must be left alone")
	}
}
