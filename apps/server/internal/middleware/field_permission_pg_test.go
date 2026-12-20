package middleware

import (
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/net/ghttp"
	"github.com/gogf/gf/v2/util/guid"

	noticev1 "vogo/api/admin/system/notice/v1"
	"vogo/internal/consts"
	"vogo/internal/library/bizctx"
	"vogo/internal/library/fieldpolicy"
	systemaccess "vogo/internal/service/system/access"
	"vogo/internal/test/pgtest"
)

const noticeCreateRouteKey = "POST /admin/notice/create"

// 新建通知时把投递设置写成 JSON 字符串、里面用 Channels 这类别名键：GoFrame 会把字符串反序列化进
// NoticeDeliverySettingsInput 并按大小写折叠匹配字段，守卫必须按同样的嵌套结构检查，否则只读或隐藏的
// 渠道、短信模板和变量会被任意指定。这里用通知新建的真实路由、真实 DTO 和 ghttp 绑定逐个验证。
func TestFieldGuardChecksNestedJSONStringsLikeGoFrameBindsPostgres(t *testing.T) {
	if os.Getenv(pgtest.RunDBTestsEnv) != "1" {
		t.Skip("set VOGO_RUN_DB_TESTS=1 and VOGO_PG_INTEGRATION_DSN to run PostgreSQL regression tests")
	}
	restore, err := pgtest.ConfigureGoFrameDefaultFromEnv()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = restore() })

	settings := func(content string) string {
		data, _ := json.Marshal(map[string]any{"title": "t", "content": "c", "status": 1, "targetType": "all", "deliverySettings": content})
		return string(data)
	}
	aliased := `{"Channels":["inbox","sms","email"],"SmsTemplateId":5,"SmsVariables":{"a":"b"}}`
	invalid := fmt.Sprintf("error %d:", consts.CodeParamInvalid)
	denied := fmt.Sprintf("error %d:", consts.CodeNoPermission)
	for _, tc := range []struct {
		name, mode, body, want string
	}{
		{"hidden, aliased keys inside a JSON string", "hidden", settings(aliased), invalid},
		{"read-only, aliased keys inside a JSON string", "readonly", settings(aliased), invalid},
		{"hidden, aliased keys after leading spaces", "hidden", settings("  " + aliased), invalid},
		{"hidden, exact keys inside a JSON string", "hidden", settings(`{"channels":["sms"]}`), denied},
		{"hidden, repeated keys inside a JSON string", "hidden", settings(`{"smsVariables":{"a":"1"},"smsVariables":{"b":"2"}}`), invalid},
		{"read-only, exact keys inside a JSON object", "readonly", `{"title":"t","content":"c","deliverySettings":{"channels":["sms"]}}`, denied},
		{"hidden, settings omitted", "hidden", `{"title":"t","content":"c"}`, "bound channels=[] smsTemplateId=0 smsVariables=map[]"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			policy := fieldpolicy.New([]string{
				"system:notice.deliverySettings.channels:" + tc.mode,
				"system:notice.deliverySettings.smsTemplateId:" + tc.mode,
				"system:notice.deliverySettings.smsVariables:" + tc.mode,
			})
			got := postNoticeEdit(t, serveNoticeEditGuard(t, policy), tc.body)
			if !strings.HasPrefix(got, tc.want) {
				t.Fatalf("got %s, want prefix %s", got, tc.want)
			}
		})
	}
}

// serveNoticeEditGuard 与 FieldPermission 在查到字段策略之后的步骤相同：拒绝有歧义的参数，按守卫检查并回填，
// 再交给绑定 NoticeEditReq 的处理器，处理器输出实际绑定的投递设置。
func serveNoticeEditGuard(t *testing.T, policy fieldpolicy.Policy) string {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	server := g.Server(guid.S())
	server.SetDumpRouterMap(false)
	server.SetErrorLogEnabled(false)
	if err = server.SetListener(listener); err != nil {
		t.Fatal(err)
	}
	route := fieldpolicy.Catalog.Routes[noticeCreateRouteKey]
	server.BindMiddleware("/*", writeGuardBindingError, func(r *ghttp.Request) {
		if err := ambiguousRequestParams(r); err != nil {
			r.SetError(err)
			return
		}
		ctx := bizctx.WithValues(r.GetCtx(), bizctx.Values{TenantID: consts.DefaultTenantId})
		r.SetCtx(fieldpolicy.With(ctx, policy, route.Resource))
		restored, err := systemaccess.PrepareFieldParams(r.GetCtx(), route, r.GetRequestMap())
		if err != nil {
			r.SetError(err)
			return
		}
		for key, value := range restored {
			r.SetParam(key, value)
		}
		r.Middleware.Next()
	})
	server.BindHandler("POST:/api/v1/admin/notice/create", func(r *ghttp.Request) {
		var req noticev1.UpdateReq
		if err := r.GetRequestStruct(&req); err != nil {
			r.Response.Write("bind error: " + err.Error())
			return
		}
		bound := noticev1.DeliverySettingsInput{}
		if req.DeliverySettings != nil {
			bound = *req.DeliverySettings
		}
		r.Response.Writef("bound channels=%v smsTemplateId=%d smsVariables=%v", bound.Channels, bound.SMSTemplateId, bound.SMSVariables)
	})
	if err = server.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = server.Shutdown() })
	return fmt.Sprintf("http://127.0.0.1:%d/api/v1/admin/notice/create", server.GetListenedPort())
}

func postNoticeEdit(t *testing.T, target, body string) string {
	t.Helper()
	client := &http.Client{Timeout: 5 * time.Second}
	response, err := client.Post(target, "application/json", strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	data, err := io.ReadAll(response.Body)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}
