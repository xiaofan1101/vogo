package middleware

import (
	"context"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"os"
	"strconv"
	"testing"
	"time"

	_ "github.com/gogf/gf/contrib/drivers/pgsql/v2"
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/net/ghttp"
	"github.com/gogf/gf/v2/os/gcfg"
	"github.com/gogf/gf/v2/util/guid"

	"vogo/internal/consts"
	"vogo/internal/test/pgtest"
	"vogo/utility/snowflake"
)

func TestMissingRecordsFailClosedWithBusinessCodesPostgres(t *testing.T) {
	if os.Getenv(pgtest.RunDBTestsEnv) != "1" {
		t.Skip("set VOGO_RUN_DB_TESTS=1 and VOGO_PG_INTEGRATION_DSN to run PostgreSQL regression tests")
	}
	restore, err := pgtest.ConfigureGoFrameDefaultFromEnv()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := restore(); err != nil {
			t.Error(err)
		}
	})
	adapter, err := gcfg.NewAdapterContent(`{"tenant":{"mode":"saas"}}`)
	if err != nil {
		t.Fatal(err)
	}
	previousAdapter := g.Cfg().GetAdapter()
	g.Cfg().SetAdapter(adapter)
	t.Cleanup(func() { g.Cfg().SetAdapter(previousAdapter) })
	tenantID := "guard_scan_" + strconv.FormatInt(snowflake.GenID(), 10)
	if _, err := g.DB().Exec(context.Background(), "INSERT INTO public.tenant (id, name) VALUES ($1, $2)", tenantID, "empty result regression"); err != nil {
		t.Fatal(err)
	}
	pgtest.UseTenantPartitions(t, tenantID)
	t.Cleanup(func() {
		if _, err := g.DB().Exec(context.Background(), "DELETE FROM public.tenant WHERE id=$1", tenantID); err != nil {
			t.Error(err)
		}
	})
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	server := g.Server(guid.S())
	server.SetDumpRouterMap(false)
	if err := server.SetListener(listener); err != nil {
		t.Fatal(err)
	}
	server.Group("/tenant", func(group *ghttp.RouterGroup) {
		group.Middleware(ResponseHandler, TenantResolver)
		group.GET("/", func(r *ghttp.Request) { r.Response.Write("unexpected access") })
	})
	server.Group("/account", func(group *ghttp.RouterGroup) {
		group.Middleware(ResponseHandler, func(r *ghttp.Request) {
			r.SetCtxVar(consts.CtxKeyTenantId, tenantID)
			r.SetCtxVar(consts.CtxKeyUserId, snowflake.GenID())
			r.SetCtxVar(consts.CtxKeySessionVersion, 1)
			r.Middleware.Next()
		}, AccountGuard)
		group.GET("/", func(r *ghttp.Request) { r.Response.Write("unexpected access") })
	})
	if err := server.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = server.Shutdown() })
	client := http.Client{Timeout: 5 * time.Second}
	for _, test := range []struct {
		path   string
		code   int
		status int
	}{
		{"/tenant/", consts.CodeNoPermission, http.StatusForbidden},
		{"/account/", consts.CodeNotLoggedIn, http.StatusUnauthorized},
	} {
		t.Run(test.path, func(t *testing.T) {
			request, err := http.NewRequest(http.MethodGet, fmt.Sprintf("http://127.0.0.1:%d%s", server.GetListenedPort(), test.path), nil)
			if err != nil {
				t.Fatal(err)
			}
			request.Header.Set("X-Tenant-Id", "missing_scan_tenant")
			response, err := client.Do(request)
			if err != nil {
				t.Fatal(err)
			}
			defer response.Body.Close()
			var body struct {
				Code int `json:"code"`
			}
			if err := json.NewDecoder(response.Body).Decode(&body); err != nil {
				t.Fatal(err)
			}
			if body.Code != test.code || response.StatusCode != test.status {
				t.Errorf("missing record: code=%d status=%d, want code=%d status=%d", body.Code, response.StatusCode, test.code, test.status)
			}
		})
	}
}
