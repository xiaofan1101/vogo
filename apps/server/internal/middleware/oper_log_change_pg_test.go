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

	"vogo/internal/bizctx"
	systemservice "vogo/internal/service/system"
	"vogo/internal/tenancy"
	"vogo/internal/testutil/pgtest"
)

// 业务在修改的同一事务里记下改前、改后状态时，写进本次请求开始时预留的那一行操作日志：一次请求只有一条日志，
// 带着 IP、User-Agent 和耗时；业务失败回滚时改前改后一起撤销，这一行标成失败。
func TestOperationLogChangeIsWrittenIntoTheRequestRowPostgres(t *testing.T) {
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
		name       string
		wantStatus int
		wantChange bool
	}{{"saved", 1, true}, {"rolled_back", 2, false}} {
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
			path := "/api/v1/admin/role/" + test.name
			var current gdb.TX
			server.BindMiddleware("/*", ResponseHandler, func(r *ghttp.Request) {
				r.SetCtx(bizctx.WithValues(r.GetCtx(), bizctx.Values{TenantID: tenant, UserID: 1, Username: "change-test", ClientIP: "203.0.113.7", UserAgent: "change-agent"}))
				r.Middleware.Next()
			}, OperLog, func(r *ghttp.Request) {
				// 与真实请求一样在租户事务里执行业务。
				e := tenancy.Service().WithTenantContext(r.GetCtx(), tenant, func(ctx context.Context, tx gdb.TX) error {
					current = tx
					r.SetCtx(ctx)
					r.Middleware.Next()
					return r.GetError()
				})
				if e != nil {
					r.SetError(e)
				}
			})
			server.BindHandler(path, func(r *ghttp.Request) {
				if e := systemservice.RecordOperationLogChangeTx(r.GetCtx(), current, g.Map{"grants": "old"}, g.Map{"grants": "new"}); e != nil {
					r.SetError(e)
					return
				}
				if test.name == "rolled_back" {
					r.SetError(errors.New("fixture business failure after recording the change"))
					return
				}
				r.Response.WriteJson(g.Map{"code": 0})
			})
			if e = server.Start(); e != nil {
				t.Fatal(e)
			}
			t.Cleanup(func() { _ = server.Shutdown() })
			response, e := http.Post(fmt.Sprintf("http://127.0.0.1:%d%s", server.GetListenedPort(), path), "application/json", strings.NewReader(`{}`))
			if e != nil {
				t.Fatal(e)
			}
			_, _ = io.Copy(io.Discard, response.Body)
			_ = response.Body.Close()

			var rows gdb.Result
			for deadline := time.Now().Add(3 * time.Second); time.Now().Before(deadline); time.Sleep(10 * time.Millisecond) {
				rows, e = g.DB().GetAll(ctx, "SELECT status,ip,user_agent,change_detail FROM shared.sys_log WHERE tenant_id=$1 AND url=$2", tenant, path)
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
			if row["status"].Int() != test.wantStatus || row["ip"].String() != "203.0.113.7" || row["user_agent"].String() != "change-agent" {
				t.Fatalf("request row = %v, want status %d with the caller's IP and User-Agent", row, test.wantStatus)
			}
			change := row["change_detail"].String()
			if hasChange := change != ""; hasChange != test.wantChange {
				t.Fatalf("change_detail = %q, want recorded=%v", change, test.wantChange)
			}
			if test.wantChange && (!strings.Contains(change, `"before":{"grants":"old"}`) || !strings.Contains(change, `"after":{"grants":"new"}`)) {
				t.Fatalf("change_detail = %s, want the states before and after the change", change)
			}
		})
	}
}
