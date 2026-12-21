package middleware

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"testing"
	"time"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/net/ghttp"
	"github.com/gogf/gf/v2/util/guid"

	"vogo/internal/consts"
	"vogo/internal/library/tenancy"
	"vogo/internal/test/pgtest"
)

// serveRestoreGuard 起一个经过业务上下文、统一响应、租户解析的测试服务：GET、POST 同一个地址，外加恢复期间放行的解锁接口。
func serveRestoreGuard(t *testing.T) string {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	server := g.Server(guid.S())
	server.SetDumpRouterMap(false)
	if err := server.SetListener(listener); err != nil {
		t.Fatal(err)
	}
	ok := func(r *ghttp.Request) { r.Response.Write("ok") }
	server.Group("/api/v1/admin", func(group *ghttp.RouterGroup) {
		group.Middleware(BusinessContext, ResponseHandler, TenantResolver)
		group.GET("/record", ok)
		group.POST("/record", ok)
		group.POST("/auth/unlock", ok)
	})
	if err := server.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = server.Shutdown() })
	return fmt.Sprintf("http://127.0.0.1:%d/api/v1/admin", server.GetListenedPort())
}

func restoreGuardRequest(t *testing.T, method, url, tenantID string) middlewareResponse {
	t.Helper()
	result, err := sendRestoreGuardRequest(method, url, tenantID)
	if err != nil {
		t.Fatal(err)
	}
	return result
}

// sendRestoreGuardRequest 同 restoreGuardRequest，出错时返回错误，可以在别的协程里调用。
func sendRestoreGuardRequest(method, url, tenantID string) (middlewareResponse, error) {
	request, err := http.NewRequest(method, url, nil)
	if err != nil {
		return middlewareResponse{}, err
	}
	request.Header.Set("X-Tenant-Id", tenantID)
	response, err := (&http.Client{Timeout: 5 * time.Second}).Do(request)
	if err != nil {
		return middlewareResponse{}, err
	}
	defer response.Body.Close()
	body, err := io.ReadAll(response.Body)
	if err != nil {
		return middlewareResponse{}, err
	}
	result := middlewareResponse{status: response.StatusCode, body: string(body)}
	_ = json.Unmarshal(body, &result)
	return result, nil
}

// 租户在维护中时后台只能看、不能改：这个租户的写请求按 tenancy.tenant_in_maintenance 拒绝，读请求和解锁这类放行的接口照常，
// 别的租户不受影响；解除维护后写请求马上恢复（每个请求读租户信息时一起带出维护状态，不缓存）。
func TestTenantResolverRejectsWritesWhileInMaintenancePostgres(t *testing.T) {
	configureAdminAuth(t)
	inMaintenance, other := pgtest.NewTenant(t), pgtest.NewTenant(t)
	ctx := context.Background()
	if _, err := g.DB().Exec(ctx, `INSERT INTO public.tenant_maintenance (tenant_id, started_by_name) VALUES ($1, 'admin')`, inMaintenance); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_, _ = g.DB().Exec(context.Background(), "DELETE FROM public.tenant_maintenance WHERE tenant_id=$1", inMaintenance)
	})
	url := serveRestoreGuard(t)

	if got := restoreGuardRequest(t, http.MethodGet, url+"/record", inMaintenance); got.status != http.StatusOK || got.body != "ok" {
		t.Fatalf("reads must go on while the tenant is in maintenance: %d %q", got.status, got.body)
	}
	if got := restoreGuardRequest(t, http.MethodPost, url+"/record", inMaintenance); got.Code != consts.CodeNoPermission || got.Reason != "tenancy.tenant_in_maintenance" {
		t.Fatalf("a write must be rejected while the tenant is in maintenance: %d %q", got.status, got.body)
	}
	if got := restoreGuardRequest(t, http.MethodPost, url+"/auth/unlock", inMaintenance); got.body != "ok" {
		t.Fatalf("unlocking the screen must go on while the tenant is in maintenance: %d %q", got.status, got.body)
	}
	if got := restoreGuardRequest(t, http.MethodPost, url+"/record", other); got.body != "ok" {
		t.Fatalf("another tenant's writes must not be affected: %d %q", got.status, got.body)
	}

	if _, err := g.DB().Exec(ctx, "DELETE FROM public.tenant_maintenance WHERE tenant_id=$1", inMaintenance); err != nil {
		t.Fatal(err)
	}
	if got := restoreGuardRequest(t, http.MethodPost, url+"/record", inMaintenance); got.body != "ok" {
		t.Fatalf("writes must work again as soon as the maintenance ends: %d %q", got.status, got.body)
	}
}

// 平台整体维护时平台租户以外的全部租户只能看、不能改，平台租户照常写（平台管理员要能解除维护）；解除后写请求马上恢复。
func TestTenantResolverRejectsWritesDuringPlatformMaintenancePostgres(t *testing.T) {
	configureAdminAuth(t)
	tenantID := pgtest.NewTenant(t)
	ctx := context.Background()
	if _, err := g.DB().Exec(ctx, `INSERT INTO public.platform_maintenance (id, started_by_name) VALUES (true, 'admin')`); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _, _ = g.DB().Exec(context.Background(), "DELETE FROM public.platform_maintenance") })
	url := serveRestoreGuard(t)

	if got := restoreGuardRequest(t, http.MethodGet, url+"/record", tenantID); got.body != "ok" {
		t.Fatalf("reads must go on during platform maintenance: %d %q", got.status, got.body)
	}
	if got := restoreGuardRequest(t, http.MethodPost, url+"/record", tenantID); got.Reason != "tenancy.tenant_in_maintenance" {
		t.Fatalf("a tenant's write must be rejected during platform maintenance: %d %q", got.status, got.body)
	}
	if got := restoreGuardRequest(t, http.MethodPost, url+"/record", consts.DefaultTenantId); got.body != "ok" {
		t.Fatalf("the platform tenant must stay writable during platform maintenance: %d %q", got.status, got.body)
	}
	if _, err := g.DB().Exec(ctx, "DELETE FROM public.platform_maintenance"); err != nil {
		t.Fatal(err)
	}
	if got := restoreGuardRequest(t, http.MethodPost, url+"/record", tenantID); got.body != "ok" {
		t.Fatalf("writes must work again as soon as the platform maintenance ends: %d %q", got.status, got.body)
	}
}

// 写请求读租户信息时维护还没开始、开请求事务时维护正在开启：请求排在开启维护的事务后面，等维护提交后按维护拒绝
// （tenancy.tenant_in_maintenance，不是租户解析失败），不会在维护开始之后写入。读请求不排队，照常返回。
func TestTenantResolverRejectsAWriteThatWaitedForMaintenanceToStartPostgres(t *testing.T) {
	configureAdminAuth(t)
	tenantID := pgtest.NewTenant(t)
	url := serveRestoreGuard(t)
	t.Cleanup(func() {
		_, _ = g.DB().Exec(context.Background(), "DELETE FROM public.tenant_maintenance WHERE tenant_id=$1", tenantID)
	})
	var write middlewareResponse
	writeErr, err := pgtest.ContendWithHeldLocks(context.Background(), func(ctx context.Context, tx gdb.TX) error {
		if err := tenancy.LockTenantWritesTx(ctx, tx, tenantID, time.Second); err != nil {
			return err
		}
		if read := restoreGuardRequest(t, http.MethodGet, url+"/record", tenantID); read.body != "ok" {
			t.Errorf("a read must not wait while maintenance is starting: %d %q", read.status, read.body)
		}
		_, err := tx.ExecContext(ctx, `INSERT INTO public.tenant_maintenance (tenant_id, started_by_name) VALUES ($1, 'admin')`, tenantID)
		return err
	}, func() error {
		var err error
		write, err = sendRestoreGuardRequest(http.MethodPost, url+"/record", tenantID)
		return err
	})
	if err != nil || writeErr != nil {
		t.Fatalf("hold=%v write=%v", err, writeErr)
	}
	if write.Code != consts.CodeNoPermission || write.Reason != "tenancy.tenant_in_maintenance" {
		t.Fatalf("a write that waited for maintenance to start must be rejected as in maintenance: %d %q", write.status, write.body)
	}
}
