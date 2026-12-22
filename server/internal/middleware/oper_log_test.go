package middleware

import (
	"context"
	"reflect"
	"strings"
	"testing"

	systemauditlog "vogo/internal/service/system/auditlog"
	systemconfig "vogo/internal/service/system/config"
)

func TestNotificationChannelAuditRedactsCredentialURLs(t *testing.T) {
	for _, key := range []string{"endpoint", "Endpoint", "ENDPOINT", "end_point"} {
		body := strings.ReplaceAll(`{"channel":"lark","$KEY":"https://open.feishu.cn/open-apis/bot/v2/hook/private-hook","token":"private-token","secret":"private-sign","targetName":"Operations"}`, "$KEY", key)
		got := sanitizeOperationBody("/api/v1/admin/notification-center/channels/update", body)
		if strings.Contains(got, "private-") || !strings.Contains(got, "Operations") {
			t.Fatalf("notification audit leaked credentials or lost safe metadata: %s", got)
		}
	}
}

// 操作日志模块按 /admin/ 后的第一段路由匹配；默认值必须对得上真实路由，否则这些模块的查看操作不记日志。
func TestDefaultAuditModulesMatchAdminRoutes(t *testing.T) {
	def, ok := systemconfig.DefinitionFor("sys.log.module")
	if !ok {
		t.Fatal("sys.log.module is not defined")
	}
	modules := map[string]bool{}
	for _, module := range strings.Split(def.Default, ",") {
		modules[strings.TrimSpace(module)] = true
	}
	// 平台管理（跨租户的租户资料、订单、支付）、登录日志和在线用户（登录 IP、设备）看到的是敏感数据，查看量小，默认也记查看。
	for _, required := range []string{"job-center", "agent-manager", "attachment", "dict-type", "dict-data", "export-task", "storage-config", "identity-source", "platform", "login-log", "online"} {
		if !modules[required] {
			t.Fatalf("default audit modules must include %s", required)
		}
	}
	// 登录相关、锁屏图片和偏好的路由免权限（IsPermissionExemptRoute），不在权限表里。
	routes := map[string]bool{"auth": true, "lock-screen": true}
	for route := range permissionRules {
		path := strings.TrimPrefix(strings.SplitN(route, " ", 2)[1], "/admin/")
		routes[strings.Split(path, "/")[0]] = true
	}
	for module := range modules {
		if !routes[module] {
			t.Fatalf("default audit module %q matches no admin route", module)
		}
	}
	// 页面上可勾选的模块与真实路由一一对应：新增的路由分组要加进列表（并在前端补上名称），始终记录的模块不列出。
	options := map[string]bool{}
	for _, option := range def.Options {
		options[option] = true
		if !routes[option] {
			t.Errorf("audit module option %q matches no admin route", option)
		}
	}
	for route := range routes {
		if !options[route] && !alwaysAuditedModule(route) {
			t.Errorf("admin route group %q is missing from the audit module options", route)
		}
	}
}

// 下载文件可能带走业务数据，无论模块配置如何都记操作日志。
func TestDownloadsAreAuditedWhateverTheModuleSettings(t *testing.T) {
	for _, path := range []string{"/admin/export-task/download", "/admin/platform/backup/download", "/admin/data-export/download"} {
		if !alwaysAuditedRead(path) {
			t.Fatalf("%s must always be audited", path)
		}
	}
	if alwaysAuditedRead("/admin/export-task/list") {
		t.Fatal("ordinary reads follow the module settings")
	}
}

func TestSanitizeOperationBodyRedactsAgentManagerPrivateKeysAndSettings(t *testing.T) {
	body := `{
		"environmentId":"42",
		"certificatePem":"public-ca-certificate",
		"privateKeyPem":"-----BEGIN PRIVATE KEY----- secret -----END PRIVATE KEY-----",
		"settings":{"endpoint":"https://example.test","accessKey":"agent-setting-secret"},
		"secretSettings":[{"key":"runtime.token","provider":"gcp","value":"runtime-secret","ciphertext":"safe-kms-ciphertext","authConfig":{"credentialsJson":"cloud-credential-json","accessKeyId":"cloud-access-id"}}]
	}`
	got := sanitizeOperationBody("/api/v1/admin/agent-manager/certificate-authorities/create", body)
	for _, secret := range []string{"BEGIN PRIVATE KEY", "agent-setting-secret", "runtime-secret", "cloud-credential-json", "cloud-access-id"} {
		if strings.Contains(got, secret) {
			t.Fatalf("Agent Manager operation log leaked %q: %s", secret, got)
		}
	}
	if !strings.Contains(got, "public-ca-certificate") || !strings.Contains(got, `"environmentId":"42"`) {
		t.Fatalf("non-secret Agent Manager metadata should remain auditable: %s", got)
	}
	if !strings.Contains(got, `"secretSettings":"***"`) {
		t.Fatalf("Agent sensitive settings must be redacted as one write-only unit: %s", got)
	}
}

func TestOperationLogStoredBodyRedactsPlatformPrivateKeysRecursively(t *testing.T) {
	tests := []struct {
		name       string
		path       string
		body       string
		secrets    []string
		observable []string
	}{
		{
			name: "agent gateway certificate",
			path: "/api/v1/admin/platform/agent-manager/gateway-certificate/update",
			body: `{
				"certificatePem":"public-server-certificate",
				"privateKeyPem":"gateway-private-key",
				"nested":{"privateKey":"nested-private-key"},
				"settings":{"accessKey":"setting-access-key"}
			}`,
			secrets:    []string{"gateway-private-key", "nested-private-key", "setting-access-key"},
			observable: []string{"public-server-certificate"},
		},
		{
			name: "payment provider",
			path: "/api/v1/admin/platform/commerce/payment/config/update",
			body: `{
				"code":"wechat",
				"privateKey":"provider-private-key",
				"credentials":{"merchantPrivateKey":"merchant-private-key","apiV3Key":"api-v3-key"},
				"platformPublicKey":"public-platform-key"
			}`,
			secrets:    []string{"provider-private-key", "merchant-private-key", "api-v3-key"},
			observable: []string{`"code":"wechat"`, "public-platform-key"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := operationLogStoredBody(tt.path, tt.body)
			for _, secret := range tt.secrets {
				if strings.Contains(got, secret) {
					t.Fatalf("operation request_body leaked %q: %s", secret, got)
				}
			}
			for _, value := range tt.observable {
				if !strings.Contains(got, value) {
					t.Fatalf("non-sensitive audit metadata %q was removed: %s", value, got)
				}
			}
		})
	}
}

func TestSanitizeOperationBodyFailsClosedForMalformedAgentManagerPayload(t *testing.T) {
	body := `{"privateKeyPem":"-----BEGIN PRIVATE KEY----- secret"`
	if got := sanitizeOperationBody("/api/v1/admin/agent-manager/certificate-authorities/create", body); got != "***" {
		t.Fatalf("malformed Agent Manager body must fail closed, got %q", got)
	}
}

func TestSanitizeOperationBodyDoesNotLogPackagedAgentBinary(t *testing.T) {
	body := "\x7fELFbinary-content-vge_one-time-secret"
	got := sanitizeOperationBody("/api/v1/admin/agent-manager/configurations/package", body)
	if got != "***" {
		t.Fatalf("packaged Agent binary must not enter operation logs, got %q", got)
	}
}

func TestSanitizeOperationBodyRedactsNestedSecretsAndTokens(t *testing.T) {
	body := `{"items":[{"name":"db","password":"plain-text"}],"token":"api_secret","rule":{"labels":{"region":["sg"]}}}`
	got := sanitizeOperationBody("/api/v1/admin/example/import", body)
	if strings.Contains(got, "plain-text") || strings.Contains(got, "api_secret") {
		t.Fatalf("sensitive data leaked: %s", got)
	}
	if !strings.Contains(got, "region") {
		t.Fatalf("non-sensitive metadata should remain auditable: %s", got)
	}
}

func TestSanitizeOperationBodyKeepsOrdinaryValueFields(t *testing.T) {
	body := `{"value":"visible","password":"hidden"}`
	got := sanitizeOperationBody("/api/v1/admin/example/edit", body)
	if !strings.Contains(got, "visible") || strings.Contains(got, "hidden") {
		t.Fatalf("unexpected sanitization result: %s", got)
	}
}

func TestSanitizeOperationBodyRedactsJobCenterExecutableAndResultPayloads(t *testing.T) {
	body := `{
		"id":"42",
		"handlerParams":{"headers":{"Authorization":"Bearer secret"},"script":"echo secret"},
		"definitionSnapshot":{"handlerParams":{"env":{"API_KEY":"secret-key"}}},
		"triggerParams":{"customerSecret":"trigger-secret"},
		"result":{"output":"command output","error":"private failure"},
		"content":"raw execution log",
		"status":"failed"
	}`
	got := sanitizeOperationBody("/api/v1/admin/job-center/executions/detail", body)
	for _, secret := range []string{"Bearer secret", "echo secret", "secret-key", "trigger-secret", "command output", "private failure", "raw execution log"} {
		if strings.Contains(got, secret) {
			t.Fatalf("job-center operation log leaked %q: %s", secret, got)
		}
	}
	if !strings.Contains(got, `"id":"42"`) || !strings.Contains(got, `"status":"failed"`) {
		t.Fatalf("non-sensitive job-center audit metadata should remain: %s", got)
	}
}

func TestSanitizeOperationBodyDoesNotLogMalformedJobCenterPayload(t *testing.T) {
	body := `{"handlerParams":{"Authorization":"Bearer secret"}`
	if got := sanitizeOperationBody("/api/v1/admin/job-center/jobs/create", body); got != "***" {
		t.Fatalf("malformed job-center body must fail closed, got %q", got)
	}
}

func TestSanitizeOperationBodyFailsClosedForEveryMalformedJSONPayload(t *testing.T) {
	body := `{"password":"must-not-enter-log"`
	if got := sanitizeOperationBody("/api/v1/admin/user/create", body); got != "***" {
		t.Fatalf("malformed JSON must fail closed, got %q", got)
	}
}

// 记录的参数逐值截断：超长的值和超长的数组不会把其他参数挤出 4KiB 的记录，密码仍然脱敏。
func TestOperationLogParamsAreShortenedPerValue(t *testing.T) {
	ids := make([]any, 0, 300)
	for index := range 300 {
		ids = append(ids, index)
	}
	got := operationLogParamsBody("/api/v1/admin/user/create", map[string]any{
		"aaa": strings.Repeat("x", 3*operationLogReadLimitBytes), "ids": ids, "password": "must-not-enter-log", "username": "kept",
	})
	if len(got) > operationLogStoreLimitBytes || strings.Contains(got, "must-not-enter-log") {
		t.Fatalf("the record must be bounded and redacted, got %d bytes: %.200q", len(got), got)
	}
	for _, want := range []string{`"username":"kept"`, "…[300]", "…[196608 B]"} {
		if !strings.Contains(got, want) {
			t.Fatalf("the record must keep %s, got %q", want, got)
		}
	}
}

func TestOperationLogQueueRejectsWhenFull(t *testing.T) {
	queue := make(chan operationLogEntry, 1)
	if !tryQueueOperationLog(queue, operationLogEntry{Id: 1}) {
		t.Fatal("first operation log entry was not queued")
	}
	if tryQueueOperationLog(queue, operationLogEntry{Id: 2}) {
		t.Fatal("full operation log queue accepted another entry")
	}
}

func TestSanitizeOperationBodyRedactsAlertReceivers(t *testing.T) {
	body := `{"data":{"items":[{"receiver":"https://example.com/hook?token=secret","receivers":["ops@example.com"]}]}}`
	got := sanitizeOperationBody("/api/v1/admin/job-center/alert-rules", body)
	for _, secret := range []string{"token=secret", "ops@example.com"} {
		if strings.Contains(got, secret) {
			t.Fatalf("operation log leaked alert receiver %q: %s", secret, got)
		}
	}
}

// 签名访问链接在有效期内可以免登录下载文件，操作日志不能保存；普通链接照常记录。
func TestOperationLogRedactsSignedURLs(t *testing.T) {
	body := `{"data":{"url":"/api/v1/attachment/download?token=abc.def","expiresAt":1,` +
		`"presigned":"https://bucket.s3.amazonaws.com/a.pdf?X-Amz-Credential=AK&X-Amz-Signature=deadbeef",` +
		`"plain":"https://example.com/docs?page=2"}}`

	got := sanitizeOperationBody("/admin/attachment/sign-url", body)

	if strings.Contains(got, "abc.def") || strings.Contains(got, "deadbeef") {
		t.Fatalf("signed URLs must be redacted: %s", got)
	}
	if !strings.Contains(got, "page=2") || !strings.Contains(got, `"expiresAt":1`) {
		t.Fatalf("ordinary values must be kept: %s", got)
	}
}

// 监控告警把 Webhook 地址写在 receivers/receiver 里，监控服务自己加密保存；操作日志在任何路径都不能留明文。
func TestSanitizeOperationBodyRedactsWebhookReceiversOnEveryPath(t *testing.T) {
	tests := []struct {
		path string
		body string
	}{
		{"/api/v1/admin/monitor/alert-rules/create", `{"name":"CPU","channels":["webhook","email"],"receivers":["https://hooks.example.com/services/private-path","ops@example.com"]}`},
		{"/api/v1/admin/monitor/alert-rules/test-channel", `{"channel":"webhook","receiver":"https://hooks.example.com/services/private-path"}`},
		{"/api/v1/admin/job-center/alert-rules/create", `{"name":"CPU","channel":"webhook","receivers":["https://hooks.example.com/services/private-path"]}`},
		{"/api/v1/admin/example/save", `{"name":"CPU","channel":"webhook","webhookUrl":"https://hooks.example.com/services/private-path","nested":{"Webhook_Endpoint":"https://hooks.example.com/services/private-path"}}`},
	}
	for _, tt := range tests {
		got := sanitizeOperationBody(tt.path, tt.body)
		if strings.Contains(got, "private-path") || strings.Contains(got, "ops@example.com") {
			t.Fatalf("%s operation log leaked an alert receiver: %s", tt.path, got)
		}
		if !strings.Contains(got, `"webhook"`) {
			t.Fatalf("%s operation log must keep the channel name: %s", tt.path, got)
		}
	}
}

// 本人收件箱的查看（列表、详情、实时订阅）不记操作日志：页面每 30 秒自动刷新，记下来全是无用记录；
// 消息通知模块的其他查看照常按模块配置，收件箱里的已读、移除、清空等修改照常记录。
func TestPersonalInboxReadsAreNotAudited(t *testing.T) {
	for _, path := range []string{"/api/v1/admin/notice/inbox", "/api/v1/admin/notice/inbox/detail", "/api/v1/admin/notice/inbox/stream/"} {
		if !skipsOperationLog(context.Background(), false, path, "notice") {
			t.Errorf("reading %s must not be audited", path)
		}
	}
	for _, path := range []string{"/api/v1/admin/notice/list", "/api/v1/admin/notice/inbox/read"} {
		if isPersonalInboxRead(path) {
			t.Errorf("%s is not a personal inbox read", path)
		}
	}
	if skipsOperationLog(context.Background(), true, "/api/v1/admin/notice/inbox/read", "notice") {
		t.Error("marking inbox messages as read is a change and must be audited")
	}
}

// 大文件上传只记「开始上传」那一条：传分片、合并、查询进度是浏览器自动发出的步骤，不另记；
// 开始上传和用户点的取消照常记录。
func TestChunkUploadStepsAreCoveredByTheUploadLog(t *testing.T) {
	for _, path := range []string{"/api/v1/admin/attachment/chunk/upload", "/api/v1/admin/attachment/chunk/merge", "/api/v1/admin/attachment/chunk/progress"} {
		if !skipsOperationLog(context.Background(), true, path, "attachment") {
			t.Errorf("%s is an automatic step of one upload and must not be audited separately", path)
		}
	}
	for _, path := range []string{"/api/v1/admin/attachment/chunk/begin", "/api/v1/admin/attachment/chunk/cancel", "/api/v1/admin/attachment/upload"} {
		if skipsOperationLog(context.Background(), true, path, "attachment") {
			t.Errorf("%s is a user action and must be audited", path)
		}
	}
}

// 业务交来实际做的动作时只改标题（开始上传其实是继续上传）；没有翻译的动作不改标题。
func TestReportedActionOnlyRenamesTheTitle(t *testing.T) {
	entry := operationLogEntry{Module: "attachment", RouteAction: "begin"}
	entry.Title, entry.TextParams = systemauditlog.OperationLogTitle("attachment", "begin")
	_, resumeParams := systemauditlog.OperationLogTitle("attachment", "resume")
	if resumed := entry.withAction("resume"); !reflect.DeepEqual(resumed.TextParams, resumeParams) || len(resumed.Changes) != 0 {
		t.Fatalf("title params = %v, want %v without changes", resumed.TextParams, resumeParams)
	}
	for _, action := range []string{"", "no-such-action"} {
		if kept := entry.withAction(action); !reflect.DeepEqual(kept.TextParams, entry.TextParams) {
			t.Fatalf("action %q must keep the route title, got %v", action, kept.TextParams)
		}
	}
}

func TestSecurityContactAuditNeverStoresCodeOrPassword(t *testing.T) {
	got := sanitizeOperationBody("/api/v1/admin/user/verify-contact", `{"channel":"sms","code":"121728","password":"private-password"}`)
	if strings.Contains(got, "121728") || strings.Contains(got, "private-password") || !strings.Contains(got, "sms") {
		t.Fatal("verification audit must keep only non-secret fields")
	}
}

func TestOperatorCodeNeverAppearsInOperationBody(t *testing.T) {
	for _, path := range []string{"/admin/user/create", "/admin/role/permissions/create", "/admin/menu/status", "/admin/identity-source/status", "/admin/identity-source/revoke", "/admin/platform/tenant/admin-password/reset"} {
		got := sanitizeOperationBody(path, `{"operatorCode":"private-confirmation","id":"42","nested":{"operator_code":"nested-confirmation"}}`)
		if strings.Contains(got, "confirmation") || !strings.Contains(got, "42") {
			t.Fatalf("password not redacted on %s", path)
		}
	}
}

func TestSecuritySettingsAuditKeepsSectionWithoutExposingPolicyValues(t *testing.T) {
	body := `{"section":"ip-allowlist","values":{"security.login.adminIpAllowlist":"203.0.113.5 # office"},"reset":["security.login.adminIpAllowlist"]}`
	got := sanitizeOperationBody("/api/v1/admin/config/security/settings", body)
	if strings.Contains(got, "203.0.113.5") || strings.Contains(got, "office") || strings.Contains(got, "adminIpAllowlist") || !strings.Contains(got, "ip-allowlist") {
		t.Fatalf("expected the section, but no policy values, in the audit log: %s", got)
	}
}

func TestLoginAlertExportAuditHidesReasonFilter(t *testing.T) {
	for _, action := range []string{"preview", "create"} {
		got := sanitizeOperationBody("/api/v1/admin/export-task/"+action, `{"exportType":"login_log","query":{"alertReason":"device","status":1}}`)
		if strings.Contains(got, "device") || !strings.Contains(got, "login_log") {
			t.Errorf("incorrect export audit: %s", got)
		}
	}
}

// 机器人配置表单里的群机器人地址、应用密钥都是凭据，操作日志只留平台、群这类内容。
func TestBotConfigurationAuditRedactsCredentials(t *testing.T) {
	body := `{"owner":"alert","config":{"platform":"feishu","webhook":{"enabled":true,"webhookUrl":"https://open.feishu.cn/open-apis/bot/v2/hook/hook-credential","secret":"sign-credential"},"app":{"appId":"cli_visible","secret":"app-credential"}}}`
	for _, path := range []string{"/api/v1/admin/bot/config/test", "/api/v1/admin/alert/bot/update", "/api/v1/admin/flow-center/bot/update", "/api/v1/admin/notification-center/channels/update-bot"} {
		got := sanitizeOperationBody(path, body)
		if strings.Contains(got, "credential") || !strings.Contains(got, "cli_visible") {
			t.Fatalf("%s: %s", path, got)
		}
	}
}
