package middleware

import (
	"context"
	"errors"
	"io"
	"net"
	"net/http"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/gogf/gf/v2/errors/gerror"
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/net/ghttp"
	"github.com/gogf/gf/v2/test/gtest"
	"github.com/gogf/gf/v2/util/guid"

	configurationv1 "vogo/api/admin/agentmanager/configuration/v1"
	nodev1 "vogo/api/admin/agentmanager/node/v1"
	platformgatewaycertificatev1 "vogo/api/admin/agentmanager/platformgatewaycertificate/v1"
	refundv1 "vogo/api/admin/commerce/refund/v1"
	attachmentv1 "vogo/api/admin/common/attachment/v1"
	authv1 "vogo/api/admin/common/auth/v1"
	sessionv1 "vogo/api/admin/common/session/v1"
	dashboardv1 "vogo/api/admin/dashboard/dashboard/v1"
	genv1 "vogo/api/admin/devtool/gen/v1"
	executionv1 "vogo/api/admin/jobcenter/execution/v1"
	memberv1 "vogo/api/admin/member/member/v1"
	cronv1 "vogo/api/admin/monitor/cron/v1"
	cronlogv1 "vogo/api/admin/monitor/cronlog/v1"
	monitorv1 "vogo/api/admin/monitor/monitor/v1"
	onlinev1 "vogo/api/admin/monitor/online/v1"
	smsv1 "vogo/api/admin/sms/sms/v1"
	deleteddatav1 "vogo/api/admin/system/deleteddata/v1"
	exporttaskv1 "vogo/api/admin/system/exporttask/v1"
	identitysourcev1 "vogo/api/admin/system/identitysource/v1"
	inboxv1 "vogo/api/admin/system/inbox/v1"
	referencev1 "vogo/api/admin/system/reference/v1"
	storageconfigv1 "vogo/api/admin/system/storageconfig/v1"
	userv1 "vogo/api/admin/system/user/v1"
	backupv1 "vogo/api/admin/tenant/backup/v1"
	dataexportv1 "vogo/api/admin/tenant/dataexport/v1"
	memberrestorev1 "vogo/api/admin/tenant/memberrestore/v1"
	tenantv1 "vogo/api/admin/tenant/tenant/v1"
	"vogo/internal/consts"
)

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
		{"GET /admin/notice/inbox/stream", inboxv1.StreamReq{}},
		{"GET /admin/job-center/executions/logs/stream", executionv1.LogStreamReq{}},
		{"GET /admin/attachment/sign-url", attachmentv1.SignUrlReq{}},
		{"GET /admin/attachment/list", attachmentv1.GetListReq{}},
		{"GET /admin/attachment/download", attachmentv1.DownloadReq{}},
		{"POST /admin/storage-config/create", storageconfigv1.CreateReq{Fields: storageconfigv1.Fields{}}},
		{"POST /admin/storage-config/default", storageconfigv1.DefaultReq{}},
		{"GET /admin/storage-config/usage", storageconfigv1.UsageReq{}},
		{"POST /admin/storage-config/migrate", storageconfigv1.MigrateReq{}},
		{"POST /admin/user/create", userv1.CreateReq{Fields: userv1.Fields{}}},
		{"POST /admin/user/delete", userv1.DeleteReq{}},
		{"POST /admin/user/status", userv1.StatusReq{}},
		{"POST /admin/identity-source/test", identitysourcev1.TestConnectionReq{}},
		{"POST /admin/user/reset-password", userv1.ResetPasswordReq{}},
		{"POST /admin/user/change-password", userv1.ChangePasswordReq{}},
		{"POST /admin/user/import", userv1.CSVImportReq{}},
		{"GET /admin/reference/options", referencev1.OptionsReq{}},
		{"GET /admin/deleted-data/list", deleteddatav1.GetListReq{}},
		{"POST /admin/deleted-data/preview", deleteddatav1.PreviewReq{}},
		{"POST /admin/deleted-data/restore", deleteddatav1.RestoreReq{}},
		{"POST /admin/deleted-data/purge", deleteddatav1.PurgeReq{}},
		{"GET /admin/member/list", memberv1.GetListReq{}},
		{"POST /admin/member/create", memberv1.CreateReq{Fields: memberv1.Fields{}}},
		{"POST /admin/member/delete", memberv1.DeleteReq{}},
		{"POST /admin/member/status", memberv1.StatusReq{}},
		{"POST /admin/member/reset-password", memberv1.ResetPasswordReq{}},
		{"POST /admin/member/import", memberv1.CSVImportReq{}},
		{"POST /admin/member/avatar/upload", memberv1.AvatarUploadReq{}},
		{"POST /admin/user/avatar/upload", userv1.AvatarUploadReq{}},
		{"POST /admin/attachment/upload", attachmentv1.UploadReq{}},
		{"POST /admin/agent-manager/configurations/package", configurationv1.PackageReq{}},
		{"GET /admin/agent-manager/configurations/package-readiness", configurationv1.PackageReadinessReq{}},
		{"POST /admin/agent-manager/nodes/status", nodev1.StatusReq{}},
		{"POST /admin/agent-manager/nodes/delete", nodev1.DeleteReq{}},
		{"GET /admin/platform/agent-manager/gateway-certificate", platformgatewaycertificatev1.StatusReq{}},
		{"POST /admin/platform/agent-manager/gateway-certificate/update", platformgatewaycertificatev1.UpdateReq{}},
		{"POST /admin/platform/commerce/refund/create", refundv1.CreateReq{}},
		{"GET /admin/dashboard/stats", dashboardv1.StatsReq{}},
		{"GET /admin/monitor/info", monitorv1.ServerInfoReq{}},
		{"GET /admin/platform/backup/download", backupv1.DownloadReq{}},
		{"GET /admin/export-task/download", exporttaskv1.DownloadReq{}},
		{"POST /admin/platform/backup/restore", backupv1.RestoreReq{}},
		{"POST /admin/platform/gen/execute", genv1.ExecuteReq{}},
		{"GET /admin/online/list", onlinev1.GetListReq{}},
		{"POST /admin/online/kick", onlinev1.KickReq{}},
		{"POST /admin/auth/logout", authv1.LogoutReq{}},
		{"POST /admin/auth/unlock", sessionv1.UnlockScreenReq{}},
		{"POST /admin/cron/run", cronv1.RunReq{}},
		{"POST /admin/cron/log/retry", cronlogv1.RetryReq{}},
		{"POST /admin/sms/send", smsv1.SendReq{}},
		{"POST /admin/platform/backup/export", backupv1.ExportReq{}},
		{"POST /admin/platform/backup/member-restore/create", memberrestorev1.CreateReq{}},
		{"POST /admin/data-export/create", dataexportv1.CreateReq{}},
		{"GET /admin/data-export/download", dataexportv1.DownloadReq{}},
		{"POST /admin/platform/tenant/delete", tenantv1.DeleteReq{}},
	} {
		t.Run(test.route, func(t *testing.T) {
			field, ok := reflect.TypeOf(test.request).FieldByName("Meta")
			if !ok || field.Tag.Get("transaction") != "service" {
				t.Fatal("service-owned transaction declaration is missing")
			}
		})
	}
}
