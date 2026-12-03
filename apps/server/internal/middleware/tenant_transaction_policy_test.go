package middleware

import (
	"context"
	"io"
	"net"
	"net/http"
	"reflect"
	"testing"
	"time"

	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/net/ghttp"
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
)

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
		{"POST /admin/attachment/upload", commonAPI.AttachmentUploadReq{}},
		{"POST /admin/agent-manager/configurations/package", agentmanagerAPI.ConfigurationPackageReq{}},
		{"GET /admin/agent-manager/configurations/package-readiness", agentmanagerAPI.ConfigurationPackageReadinessReq{}},
		{"POST /admin/agent-manager/configurations/secrets/test", agentmanagerAPI.ConfigurationSecretTestReq{}},
		{"POST /admin/agent-manager/nodes/status", agentmanagerAPI.NodeStatusReq{}},
		{"POST /admin/agent-manager/nodes/delete", agentmanagerAPI.NodeDeleteReq{}},
		{"GET /admin/platform/agent-manager/gateway-certificate", agentmanagerAPI.PlatformGatewayCertificateStatusReq{}},
		{"POST /admin/platform/agent-manager/gateway-certificate/save", agentmanagerAPI.PlatformGatewayCertificateSaveReq{}},
		{"POST /admin/platform/commerce/refund/create", commerceAPI.CommerceRefundCreateReq{}},
		{"POST /admin/platform/commerce/payment/reconcile", commerceAPI.CommercePaymentReconcileReq{}},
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
