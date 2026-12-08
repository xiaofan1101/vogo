package middleware

import (
	"context"
	"errors"
	"io"
	"net"
	"net/http"
	"os"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/gogf/gf/v2/errors/gerror"
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/net/ghttp"
	"github.com/gogf/gf/v2/test/gtest"
	"github.com/gogf/gf/v2/util/guid"

	agentmanagerAPI "vogo/api/admin/agentmanager"
	commerceAPI "vogo/api/admin/commerce"
	commonAPI "vogo/api/admin/common"
	dashboardAPI "vogo/api/admin/dashboard"
	devtoolAPI "vogo/api/admin/devtool"
	jobcenterAPI "vogo/api/admin/jobcenter"
	memberAPI "vogo/api/admin/member"
	monitorAPI "vogo/api/admin/monitor"
	smsAPI "vogo/api/admin/sms"
	systemAPI "vogo/api/admin/system"
	tenantAPI "vogo/api/admin/tenant"
	"vogo/internal/consts"
)

func TestTenantIsolationLookupUsesDAOAndExcludesSoftDeletedTenant(t *testing.T) {
	source, err := os.ReadFile("tenant.go")
	if err != nil {
		t.Fatalf("read tenant middleware: %v", err)
	}
	content := string(source)
	if !strings.Contains(content, `pgmodel.Public(ctx, dao.Tenant)`) {
		t.Fatal("tenant lookup must use the generated Tenant DAO")
	}
	if !strings.Contains(content, "WhereNull(tenantColumns.DeletedAt)") {
		t.Fatal("tenant lookup must explicitly exclude soft-deleted rows")
	}
}

func TestTenantResolverErrorsUseSafeCodesAndMessages(t *testing.T) {
	internalCause := errors.New("password=database-secret host=database.internal")
	tests := []struct {
		name        string
		err         error
		wantCode    int
		wantMessage string
	}{
		{name: "missing", err: tenantAccessError("tenant.not_found"), wantCode: consts.CodeNoPermission, wantMessage: "租户不存在"},
		{name: "expired", err: tenantAccessError("tenancy.tenant_expired"), wantCode: consts.CodeNoPermission, wantMessage: "租户已过期，请续费后操作"},
		{name: "database", err: tenantResolverInternalError(context.Background(), "查询租户信息失败", internalCause), wantCode: consts.CodeDbError, wantMessage: "租户解析失败"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if code := gerror.Code(test.err).Code(); code != test.wantCode {
				t.Fatalf("error code = %d, want %d", code, test.wantCode)
			}
			if got := gerror.Current(test.err).Error(); got != test.wantMessage {
				t.Fatalf("client message = %q, want %q", got, test.wantMessage)
			}
			if strings.Contains(test.err.Error(), "database-secret") {
				t.Fatalf("client error leaked internal cause: %v", test.err)
			}
		})
	}
}

func TestResolveRequestTenantIdRequiresHeaderToMatchToken(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		tenantId, err := resolveRequestTenantId("saas", "tenant_a", "")
		t.AssertNil(err)
		t.Assert(tenantId, "tenant_a")

		tenantId, err = resolveRequestTenantId("saas", "tenant_a", "tenant_a")
		t.AssertNil(err)
		t.Assert(tenantId, "tenant_a")

		_, err = resolveRequestTenantId("saas", "tenant_a", "tenant_b")
		t.AssertNE(err, nil)
	})
}

func TestResolveRequestTenantIdPrivateModeUsesDefaultTenant(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		tenantId, err := resolveRequestTenantId("private", "tenant_a", "tenant_b")
		t.AssertNil(err)
		t.Assert(tenantId, "default")
	})
}

type tenantTransactionDefaultReq struct {
	g.Meta `path:"/default" method:"get"`
}
type tenantTransactionServiceReq struct {
	g.Meta `path:"/service" method:"get" transaction:"service"`
}
type tenantTransactionInvalidReq struct {
	g.Meta `path:"/invalid" method:"get" transaction:"typo"`
}
type tenantTransactionPolicyRes struct{}

func TestTenantTransactionPolicyUsesBoundHandlerMetadata(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	server := g.Server(guid.S())
	server.SetDumpRouterMap(false)
	if err := server.SetListener(listener); err != nil {
		t.Fatal(err)
	}
	server.Group("/policy", func(group *ghttp.RouterGroup) {
		group.Middleware(func(r *ghttp.Request) {
			owned, err := tenantRequestTransaction(r)
			if err != nil {
				r.Response.WriteStatus(http.StatusInternalServerError)
				return
			}
			r.Response.Write(owned)
		})
		group.Bind(func(context.Context, *tenantTransactionDefaultReq) (*tenantTransactionPolicyRes, error) {
			return nil, nil
		})
		group.Bind(func(context.Context, *tenantTransactionServiceReq) (*tenantTransactionPolicyRes, error) {
			return nil, nil
		})
		group.Bind(func(context.Context, *tenantTransactionInvalidReq) (*tenantTransactionPolicyRes, error) {
			return nil, nil
		})
	})
	if err := server.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = server.Shutdown() })
	client := &http.Client{Timeout: 3 * time.Second}
	for _, test := range []struct {
		path, want string
		status     int
	}{
		{"default", "true", http.StatusOK}, {"service", "false", http.StatusOK}, {"invalid", "", http.StatusInternalServerError},
	} {
		response, err := client.Get("http://" + listener.Addr().String() + "/policy/" + test.path)
		if err != nil {
			t.Fatal(err)
		}
		body, err := io.ReadAll(response.Body)
		_ = response.Body.Close()
		if err != nil {
			t.Fatal(err)
		}
		if response.StatusCode != test.status || (test.want != "" && string(body) != test.want) {
			t.Fatalf("%s: status=%d body=%q", test.path, response.StatusCode, body)
		}
	}
}

// Keep the existing long I/O boundaries when moving ownership next to each API.
func TestExternalSideEffectAPIsDeclareServiceTransactions(t *testing.T) {
	for _, test := range []struct {
		route   string
		request any
	}{
		{"GET /admin/notice/inbox/stream", systemAPI.NoticeInboxStreamReq{}},
		{"GET /admin/job-center/executions/logs/stream", jobcenterAPI.ExecutionLogStreamReq{}},
		{"GET /admin/attachment/sign-url", commonAPI.AttachmentSignUrlReq{}},
		{"GET /admin/attachment/list", commonAPI.AttachmentListReq{}},
		{"GET /admin/attachment/download", commonAPI.AttachmentDownloadReq{}},
		{"POST /admin/storage-config/edit", systemAPI.StorageConfigEditReq{}},
		{"POST /admin/storage-config/default", systemAPI.StorageConfigDefaultReq{}},
		{"GET /admin/storage-config/usage", systemAPI.StorageConfigUsageReq{}},
		{"POST /admin/storage-config/migrate", systemAPI.StorageConfigMigrateReq{}},
		{"POST /admin/user/edit", systemAPI.UserEditReq{}},
		{"POST /admin/user/delete", systemAPI.UserDeleteReq{}},
		{"POST /admin/user/status", systemAPI.UserStatusReq{}},
		{"POST /admin/identity-source/test", systemAPI.IdentityTestReq{}},
		{"POST /admin/user/reset-password", systemAPI.UserResetPasswordReq{}},
		{"POST /admin/user/change-password", systemAPI.UserChangePasswordReq{}},
		{"POST /admin/user/import", systemAPI.UserCSVImportReq{}},
		{"GET /admin/deleted-data/list", systemAPI.DeletedDataListReq{}},
		{"POST /admin/deleted-data/preview", systemAPI.DeletedDataPreviewReq{}},
		{"POST /admin/deleted-data/restore", systemAPI.DeletedDataRestoreReq{}},
		{"POST /admin/deleted-data/purge", systemAPI.DeletedDataPurgeReq{}},
		{"GET /admin/member/list", memberAPI.TenantMemberListReq{}},
		{"POST /admin/member/edit", memberAPI.TenantMemberEditReq{}},
		{"POST /admin/member/delete", memberAPI.TenantMemberDeleteReq{}},
		{"POST /admin/member/status", memberAPI.TenantMemberStatusReq{}},
		{"POST /admin/member/reset-password", memberAPI.TenantMemberResetPasswordReq{}},
		{"POST /admin/member/import", memberAPI.TenantMemberCSVImportReq{}},
		{"POST /admin/member/avatar/upload", memberAPI.TenantMemberAvatarUploadReq{}},
		{"POST /admin/user/avatar/upload", systemAPI.UserAvatarUploadReq{}},
		{"POST /admin/attachment/upload", commonAPI.AttachmentUploadReq{}},
		{"POST /admin/agent-manager/configurations/package", agentmanagerAPI.ConfigurationPackageReq{}},
		{"GET /admin/agent-manager/configurations/package-readiness", agentmanagerAPI.ConfigurationPackageReadinessReq{}},
		{"POST /admin/agent-manager/configurations/secrets/test", agentmanagerAPI.ConfigurationSecretTestReq{}},
		{"POST /admin/agent-manager/nodes/status", agentmanagerAPI.NodeStatusReq{}},
		{"POST /admin/agent-manager/nodes/delete", agentmanagerAPI.NodeDeleteReq{}},
		{"GET /admin/platform/agent-manager/gateway-certificate", agentmanagerAPI.PlatformGatewayCertificateStatusReq{}},
		{"POST /admin/platform/agent-manager/gateway-certificate/save", agentmanagerAPI.PlatformGatewayCertificateSaveReq{}},
		{"POST /admin/platform/commerce/refund/create", commerceAPI.CommerceRefundCreateReq{}},
		{"GET /admin/dashboard/stats", dashboardAPI.DashboardStatsReq{}},
		{"GET /admin/monitor/info", monitorAPI.ServerInfoReq{}},
		{"GET /admin/platform/backup/download", tenantAPI.TenantBackupDownloadReq{}},
		{"GET /admin/export-task/download", systemAPI.ExportTaskDownloadReq{}},
		{"POST /admin/platform/backup/restore", tenantAPI.TenantBackupRestoreReq{}},
		{"POST /admin/platform/gen/execute", devtoolAPI.GenExecuteReq{}},
		{"GET /admin/online/list", monitorAPI.OnlineListReq{}},
		{"POST /admin/online/kick", monitorAPI.OnlineKickReq{}},
		{"POST /admin/auth/logout", commonAPI.LogoutReq{}},
		{"POST /admin/auth/unlock", commonAPI.UnlockScreenReq{}},
		{"POST /admin/cron/run", monitorAPI.CronRunReq{}},
		{"POST /admin/cron/log/retry", monitorAPI.CronLogRetryReq{}},
		{"POST /admin/sms/send", smsAPI.SendReq{}},
		{"POST /admin/platform/backup/export", tenantAPI.TenantBackupExportReq{}},
		{"POST /admin/data-export/create", tenantAPI.TenantDataExportCreateReq{}},
		{"GET /admin/data-export/download", tenantAPI.TenantDataExportDownloadReq{}},
		{"POST /admin/platform/tenant/delete", tenantAPI.TenantDeleteReq{}},
	} {
		t.Run(test.route, func(t *testing.T) {
			field, ok := reflect.TypeOf(test.request).FieldByName("Meta")
			if !ok || field.Tag.Get("transaction") != "service" {
				t.Fatal("service-owned transaction declaration is missing")
			}
		})
	}
}
