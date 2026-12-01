package middleware

import (
	"context"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"strings"
	"testing"

	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/net/ghttp"
	"github.com/gogf/gf/v2/util/guid"

	"vogo/internal/bizctx"
	"vogo/internal/testutil/pgtest"
)

type operLogProbeReq struct {
	g.Meta   `path:"/api/v1/admin/oper-probe/unlock" method:"post"`
	Ids      []int64 `json:"ids"`
	Password string  `json:"password"`
}

type operLogProbeRes struct{}

// 修复前操作日志只记原始 JSON 请求体：参数放进查询串、改用表单提交，或在请求体里塞超过 64KiB 的填充，
// 业务照常执行，操作日志里却看不到操作对象。现在记录业务绑定实际用到的参数。
func TestOperationLogRecordsTheBoundParametersPostgres(t *testing.T) {
	if os.Getenv(pgtest.RunDBTestsEnv) != "1" {
		t.Skip("requires isolated PostgreSQL")
	}
	restore, err := pgtest.ConfigureGoFrameDefaultFromEnv()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = restore() })
	tenant := "audit_" + guid.S()[:15]
	ctx := context.Background()
	if _, err = g.DB().Exec(ctx, "INSERT INTO public.tenant (id,name,schema_mode,status) VALUES ($1,$1,'shared',1)", tenant); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_, _ = g.DB().Exec(ctx, "DELETE FROM shared.sys_log WHERE tenant_id=$1", tenant)
		_, _ = g.DB().Exec(ctx, "DELETE FROM public.tenant WHERE id=$1", tenant)
	})
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	server := g.Server(guid.S())
	server.SetDumpRouterMap(false)
	if err = server.SetListener(listener); err != nil {
		t.Fatal(err)
	}
	server.Group("/", func(group *ghttp.RouterGroup) {
		group.Middleware(ResponseHandler, func(r *ghttp.Request) {
			r.SetCtx(bizctx.WithValues(r.GetCtx(), bizctx.Values{TenantID: tenant, UserID: 1, Username: "audit-test"}))
			r.Middleware.Next()
		}, OperLog)
		group.Bind(func(context.Context, *operLogProbeReq) (*operLogProbeRes, error) { return &operLogProbeRes{}, nil })
	})
	if err = server.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = server.Shutdown() })
	base := fmt.Sprintf("http://127.0.0.1:%d/api/v1/admin/oper-probe/unlock", server.GetListenedPort())

	for index, test := range []struct {
		name, query, contentType, body string
		want                           []string
	}{
		{name: "query string", query: "?ids=5101", contentType: "application/json", want: []string{`"ids"`, "5101"}},
		{name: "form body", contentType: "application/x-www-form-urlencoded", body: "ids=5102", want: []string{`"ids"`, "5102"}},
		{name: "padded json", contentType: "application/json",
			body: `{"pad":"` + strings.Repeat("x", 70*1024) + `","ids":[5103],"password":"must-redact"}`, want: []string{`"ids"`, "5103"}},
	} {
		response, err := http.Post(base+test.query, test.contentType, strings.NewReader(test.body))
		if err != nil {
			t.Fatal(err)
		}
		_, _ = io.Copy(io.Discard, response.Body)
		_ = response.Body.Close()
		if response.StatusCode != http.StatusOK {
			t.Fatalf("%s: HTTP %d", test.name, response.StatusCode)
		}
		rows, err := g.DB().GetAll(ctx, "SELECT request_body FROM shared.sys_log WHERE tenant_id=$1 ORDER BY created_at,id", tenant)
		if err != nil {
			t.Fatal(err)
		}
		if len(rows) != index+1 {
			t.Fatalf("%s: audit rows=%d, want %d", test.name, len(rows), index+1)
		}
		recorded := rows[index]["request_body"].String()
		for _, want := range test.want {
			if !strings.Contains(recorded, want) {
				t.Fatalf("%s: the audit record must contain %s, got %.200q", test.name, want, recorded)
			}
		}
		for _, leaked := range []string{"must-redact", `"pad"`} {
			if strings.Contains(recorded, leaked) {
				t.Fatalf("%s: the audit record must not contain %s, got %.200q", test.name, leaked, recorded)
			}
		}
		if len(recorded) > operationLogStoreLimitBytes {
			t.Fatalf("%s: the audit record has %d bytes, limit %d", test.name, len(recorded), operationLogStoreLimitBytes)
		}
	}
}
