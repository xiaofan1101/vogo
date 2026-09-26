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
	"vogo/internal/testutil/pgtest"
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
	if _, err = g.DB().Exec(ctx, "INSERT INTO public.tenant (id,name,schema_mode,status) VALUES ($1,$1,'shared',1)", tenant); err != nil {
		t.Fatal(err)
	}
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
	}{{"success", 1}, {"business_error", 2}, {"commit_error", 2}, {"permission_denied", 2}, {"finalize_timeout", 3}, {"reserve_failure", 0}} {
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
			var held gdb.TX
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

				if test.name == "business_error" {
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
				row, e = g.DB().GetOne(ctx, "SELECT status,request_body,response_body FROM shared.sys_log WHERE tenant_id=$1 AND url=$2", tenant, path)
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
		})
	}
}
