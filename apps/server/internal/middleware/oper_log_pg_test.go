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

func TestOperationAuditFinalOutcomePostgres(t *testing.T) {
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
	if _, err = g.DB().Exec(ctx, "INSERT INTO public.tenant (id,name,status) VALUES ($1,$1,1)", tenant); err != nil {
		t.Fatal(err)
	}
	pgtest.UseTenantPartitions(t, tenant)
	t.Cleanup(func() {
		_, _ = g.DB().Exec(ctx, "DELETE FROM shared.sys_log WHERE tenant_id=$1", tenant)
		_, _ = g.DB().Exec(ctx, "DELETE FROM public.tenant WHERE id=$1", tenant)
	})
	// A deferred unique constraint produces a real commit failure without a foreign key.
	table := "audit_commit_" + guid.S()[:12]
	if _, err = g.DB().Exec(ctx, "CREATE TABLE public."+table+" (value int UNIQUE DEFERRABLE INITIALLY DEFERRED)"); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _, _ = g.DB().Exec(ctx, "DROP TABLE public."+table) })
	for _, test := range []struct {
		name string
		want int
	}{{"success", 1}, {"business_error", 2}, {"commit_error", 2}, {"permission_denied", 2}, {"finalize_timeout", 3}, {"reserve_failure", 0},
		{"deferred_success", 3}, {"deferred_failure", 2}, {"reported_action", 1}} {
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
			path := "/api/v1/admin/deleted-data/" + test.name
			server.BindMiddleware("/*", ResponseHandler, func(r *ghttp.Request) {
				auditTenant := tenant
				if test.name == "reserve_failure" {
					auditTenant = "missing_audit_tenant"
				}
				r.SetCtx(bizctx.WithValues(r.GetCtx(), bizctx.Values{TenantID: auditTenant, UserID: 1, Username: "audit-test"}))
				r.Middleware.Next()
			}, OperLog, func(r *ghttp.Request) {
				e := g.DB().Transaction(r.GetCtx(), func(ctx context.Context, tx gdb.TX) error {
					r.SetCtx(ctx)
					if test.name == "permission_denied" {
						r.Response.WriteStatus(http.StatusForbidden)
						return nil
					}
					if test.name == "commit_error" {
						if _, e := tx.Exec("INSERT INTO public." + table + " VALUES (1),(1)"); e != nil {
							return e
						}
					}
					r.Middleware.Next()
					return r.GetError()
				})
				if e != nil {
					r.SetError(e)
				}
			})
			var (
				held     gdb.TX
				reserved int64
			)
			t.Cleanup(func() {
				if held != nil {
					_ = held.Rollback()
				}
			})
			server.BindHandler(path, func(r *ghttp.Request) {
				if test.name == "reserve_failure" {
					t.Error("business executed without durable audit")
				}
				if test.name == "finalize_timeout" {
					held, e = g.DB().Begin(context.Background())
					if e != nil {
						r.SetError(e)
						return
					}
					if _, e = held.GetValue("SELECT id FROM shared.sys_log WHERE tenant_id=$1 AND url=$2 AND status=3 FOR UPDATE", tenant, path); e != nil {
						r.SetError(e)
						return
					}
				}

				// 结果延后的操作：业务拿到执行前写下的日志编号并让日志保持「结果待确认」；请求失败时照常记失败。
				if strings.HasPrefix(test.name, "deferred") {
					if reserved, e = operlog.Reserved(r.GetCtx()); e != nil {
						r.SetError(e)
						return
					}
					operlog.Defer(r.GetCtx())
				}
				// 业务交来实际做的动作：结束时标题改成它。
				if test.name == "reported_action" {
					operlog.ReportAction(r.GetCtx(), "resume")
				}
				if test.name == "business_error" || test.name == "deferred_failure" {
					r.SetError(errors.New("fixture business failure"))
					return
				}
				r.Response.WriteJson(g.Map{"code": 0, "password": "must-redact"})
			})
			if e = server.Start(); e != nil {
				t.Fatal(e)
			}
			t.Cleanup(func() { _ = server.Shutdown() })
			response, e := http.Post(fmt.Sprintf("http://127.0.0.1:%d%s", server.GetListenedPort(), path), "application/json", strings.NewReader(`{"password":"must-redact"}`))
			if e != nil {
				t.Fatal(e)
			}
			_, _ = io.Copy(io.Discard, response.Body)
			_ = response.Body.Close()
			if test.name == "reserve_failure" {
				if response.StatusCode != http.StatusServiceUnavailable {
					t.Fatalf("reserve failure HTTP=%d", response.StatusCode)
				}
				return
			}
			var row gdb.Record
			for deadline := time.Now().Add(3 * time.Second); time.Now().Before(deadline); {
				row, e = g.DB().GetOne(ctx, "SELECT status,request_body,response_body,text_params->'action'->>'key' AS action FROM shared.sys_log WHERE tenant_id=$1 AND url=$2", tenant, path)
				if e != nil {
					t.Fatal(e)
				}
				if len(row) > 0 {
					break
				}
				time.Sleep(10 * time.Millisecond)
			}
			if len(row) == 0 || row["status"].Int() != test.want {
				t.Fatalf("audit outcome=%v, want %d (HTTP %d)", row, test.want, response.StatusCode)
			}
			if strings.Contains(row["request_body"].String()+row["response_body"].String(), "must-redact") {
				t.Fatal("audit leaked password")
			}
			if test.name == "deferred_success" {
				assertDeferredAuditFinishes(t, tenant, path, reserved)
			}
			if test.name == "reported_action" && row["action"].String() != "operlog.actions.resume" {
				t.Fatalf("reported action must rename the stored title, got %q", row["action"].String())
			}
		})
	}
}

// 读取请求的响应是查看者本人有权看到的数据（他人收件箱、个人资料等），看日志的人不一定有这些模块和字段权限：
// GET/HEAD 只记状态和耗时，不保存响应体。
func TestOperationAuditDoesNotStoreReadResponsesPostgres(t *testing.T) {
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
	if _, err = g.DB().Exec(ctx, "INSERT INTO public.tenant (id,name,status) VALUES ($1,$1,1)", tenant); err != nil {
		t.Fatal(err)
	}
	pgtest.UseTenantPartitions(t, tenant)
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
	// deleted-data 模块不受可选模块开关影响，读取请求一定进入审计。
	path := "/api/v1/admin/deleted-data/detail"
	server.BindMiddleware("/*", ResponseHandler, func(r *ghttp.Request) {
		r.SetCtx(bizctx.WithValues(r.GetCtx(), bizctx.Values{TenantID: tenant, UserID: 1, Username: "audit-test"}))
		r.Middleware.Next()
	}, OperLog)
	server.BindHandler(path, func(r *ghttp.Request) {
		r.Response.WriteJson(g.Map{"code": 0, "data": g.Map{"content": "private-inbox-content"}})
	})
	if err = server.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = server.Shutdown() })
	for _, method := range []string{http.MethodGet, http.MethodHead} {
		t.Run(method, func(t *testing.T) {
			request, err := http.NewRequest(method, fmt.Sprintf("http://127.0.0.1:%d%s?method=%s", server.GetListenedPort(), path, method), nil)
			if err != nil {
				t.Fatal(err)
			}
			response, err := http.DefaultClient.Do(request)
			if err != nil {
				t.Fatal(err)
			}
			_, _ = io.Copy(io.Discard, response.Body)
			_ = response.Body.Close()
			var row gdb.Record
			for deadline := time.Now().Add(3 * time.Second); time.Now().Before(deadline); {
				row, err = g.DB().GetOne(ctx, "SELECT status,response_body FROM shared.sys_log WHERE tenant_id=$1 AND method=$2", tenant, method)
				if err != nil {
					t.Fatal(err)
				}
				if len(row) > 0 {
					break
				}
				time.Sleep(10 * time.Millisecond)
			}
			if len(row) == 0 || row["status"].Int() != 1 {
				t.Fatalf("read request must still be audited with its outcome, got %v (HTTP %d)", row, response.StatusCode)
			}
			if row["response_body"].String() != "" {
				t.Fatalf("read request audit must not store the response body, got %q", row["response_body"].String())
			}
		})
	}
}

// 延后的结果由业务在操作结束时写进执行前写下的那一条：状态、脱敏后的结果和结束时间；已有结果后再写不改变它。
func assertDeferredAuditFinishes(t *testing.T, tenant, path string, reserved int64) {
	t.Helper()
	ctx := context.Background()
	id, err := g.DB().GetValue(ctx, "SELECT id FROM shared.sys_log WHERE tenant_id=$1 AND url=$2", tenant, path)
	if err != nil || reserved == 0 || id.Int64() != reserved {
		t.Fatalf("reserved id=%d, audit row id=%v (%v)", reserved, id, err)
	}
	finish := func(outcome operlog.Outcome) {
		err := tenancy.Service().WithTenantContext(ctx, tenant, func(ctx context.Context, tx gdb.TX) error {
			return operlog.FinishTx(ctx, tx, tenant, reserved, outcome)
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	finish(operlog.Outcome{Succeeded: true, Result: g.Map{"attachmentId": "42", "password": "must-redact"}})
	finish(operlog.Outcome{Result: g.Map{"error": "a second outcome must not overwrite the first"}})
	row, err := g.DB().GetOne(ctx, "SELECT status,response_body,finished_at FROM shared.sys_log WHERE id=$1", reserved)
	if err != nil {
		t.Fatal(err)
	}
	body := row["response_body"].String()
	if row["status"].Int() != 1 || row["finished_at"].IsEmpty() || !strings.Contains(body, `"attachmentId":"42"`) || strings.Contains(body, "must-redact") || strings.Contains(body, "second outcome") {
		t.Fatalf("deferred audit after finish = %v", row)
	}
}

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
	pgtest.UseTenantPartitions(t, tenant)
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
	if _, err = g.DB().Exec(ctx, "INSERT INTO public.tenant (id,name,status) VALUES ($1,$1,1)", tenant); err != nil {
		t.Fatal(err)
	}
	pgtest.UseTenantPartitions(t, tenant)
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
