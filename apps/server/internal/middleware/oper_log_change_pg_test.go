package middleware

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/net/ghttp"
	"github.com/gogf/gf/v2/util/guid"

	"vogo/internal/library/bizctx"
	"vogo/internal/library/operlog"
	"vogo/internal/library/tenancy"
	"vogo/internal/test/pgtest"
)

// 操作日志只由中间件写：业务把改了哪些对象交给本次请求，请求成功结束时中间件把对象、变更、结果和耗时一次写进
// 这一行；业务失败时只记失败，不写没有生效的变更。下载请求和修改请求一样，先占位再执行。
func TestOperationLogWritesTheRequestChangesWhenItEndsPostgres(t *testing.T) {
	if os.Getenv(pgtest.RunDBTestsEnv) != "1" {
		t.Skip("requires isolated PostgreSQL")
	}
	restore, err := pgtest.ConfigureGoFrameDefaultFromEnv()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = restore() })
	tenant := "change_" + guid.S()[:15]
	ctx := context.Background()
	if _, err = g.DB().Exec(ctx, "INSERT INTO public.tenant (id,name,status) VALUES ($1,$1,1)", tenant); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_, _ = g.DB().Exec(ctx, "DELETE FROM shared.sys_log WHERE tenant_id=$1", tenant)
		_, _ = g.DB().Exec(ctx, "DELETE FROM public.tenant WHERE id=$1", tenant)
	})
	for _, test := range []struct {
		name, method, path string
		wantStatus         int
		wantTargets        string
	}{
		{"saved", http.MethodPost, "/api/v1/admin/platform/saved/edit", 1, `["t1", "t2"]`},
		{"rolled_back", http.MethodPost, "/api/v1/admin/platform/rolled_back/edit", 2, `[]`},
		{"download", http.MethodGet, "/api/v1/admin/platform/backup/download", 1, `["t1"]`},
	} {
		t.Run(test.name, func(t *testing.T) {
			listener, e := net.Listen("tcp", "127.0.0.1:0")
			if e != nil {
				t.Fatal(e)
			}
			server := g.Server(guid.S())
			server.SetDumpRouterMap(false)
			if e = server.SetListener(listener); e != nil {
				t.Fatal(e)
			}
			server.BindMiddleware("/*", ResponseHandler, func(r *ghttp.Request) {
				r.SetCtx(bizctx.WithValues(r.GetCtx(), bizctx.Values{TenantID: tenant, UserID: 1, Username: "change-test", ClientIP: "203.0.113.7", UserAgent: "change-agent"}))
				r.Middleware.Next()
			}, OperLog, func(r *ghttp.Request) {
				// 与真实请求一样在租户事务里执行业务。
				e := tenancy.Service().WithTenantContext(r.GetCtx(), tenant, func(ctx context.Context, tx gdb.TX) error {
					r.SetCtx(ctx)
					r.Middleware.Next()
					return r.GetError()
				})
				if e != nil {
					r.SetError(e)
				}
			})
			reservedBeforeHandler := false
			server.BindHandler(test.path, func(r *ghttp.Request) {
				pending, e := g.DB().GetCount(ctx, "SELECT count(*) FROM shared.sys_log WHERE tenant_id=$1 AND url=$2 AND status=3", tenant, test.path)
				reservedBeforeHandler = e == nil && pending == 1
				if e := operlog.Require(r.GetCtx()); e != nil {
					r.SetError(e)
					return
				}
				if test.name == "download" {
					operlog.Record(r.GetCtx(), "tenant_backup", "download", "t1", nil, g.Map{"backupId": "b1"})
					return
				}
				for _, id := range []string{"t1", "t2"} {
					operlog.Record(r.GetCtx(), "tenant", "create", id, nil, g.Map{"name": id})
				}
				if test.name == "rolled_back" {
					r.SetError(errors.New("fixture business failure after the changes were handed over"))
					return
				}
				r.Response.WriteJson(g.Map{"code": 0})
			})
			if e = server.Start(); e != nil {
				t.Fatal(e)
			}
			t.Cleanup(func() { _ = server.Shutdown() })
			request, e := http.NewRequest(test.method, fmt.Sprintf("http://127.0.0.1:%d%s", server.GetListenedPort(), test.path), strings.NewReader(`{}`))
			if e != nil {
				t.Fatal(e)
			}
			request.Header.Set("Content-Type", "application/json")
			response, e := http.DefaultClient.Do(request)
			if e != nil {
				t.Fatal(e)
			}
			_, _ = io.Copy(io.Discard, response.Body)
			_ = response.Body.Close()

			if !reservedBeforeHandler {
				t.Fatalf("the request row must be reserved before the business runs")
			}
			var rows gdb.Result
			for deadline := time.Now().Add(3 * time.Second); time.Now().Before(deadline); time.Sleep(10 * time.Millisecond) {
				rows, e = g.DB().GetAll(ctx, "SELECT status,ip,user_agent,trace_id,target_type,target_ids::text AS targets,change_detail::text AS changes,text_params->'action'->>'key' AS action FROM shared.sys_log WHERE tenant_id=$1 AND url=$2", tenant, test.path)
				if e != nil {
					t.Fatal(e)
				}
				if len(rows) == 1 && rows[0]["status"].Int() != 3 {
					break
				}
			}
			if len(rows) != 1 {
				t.Fatalf("operation log rows = %d, want exactly the request row (HTTP %d)", len(rows), response.StatusCode)
			}
			row := rows[0]
			if row["status"].Int() != test.wantStatus || row["ip"].String() != "203.0.113.7" || row["user_agent"].String() != "change-agent" || row["trace_id"].String() == "" {
				t.Fatalf("request row = %v, want status %d with the caller's IP, User-Agent and trace id", row, test.wantStatus)
			}
			if row["targets"].String() != test.wantTargets {
				t.Fatalf("target ids = %s, want %s", row["targets"].String(), test.wantTargets)
			}
			switch test.name {
			case "saved":
				changes := row["changes"].String()
				if row["target_type"].String() != "tenant" || !strings.Contains(changes, `"id": "t1"`) || !strings.Contains(changes, `"id": "t2"`) || !strings.Contains(changes, `"after": {"name": "t2"}`) {
					t.Fatalf("saved row = %v, want both tenants and their states", row)
				}
				// 同一个接口既能新建又能修改：标题里的动作写成实际做的「新增」。
				if row["action"].String() != "operlog.actions.create" {
					t.Fatalf("title action = %q, want the action the business reported", row["action"].String())
				}
			case "rolled_back":
				if row["target_type"].String() != "" || row["changes"].String() != "[]" {
					t.Fatalf("failed request = %v, want no target and no changes", row)
				}
			}
		})
	}
}
