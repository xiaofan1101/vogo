package sqlrecord

import (
	"runtime"
	"testing"
)

func TestNormalizeGroupsStatementsThatDifferOnlyInListsAndPaging(t *testing.T) {
	cases := [][2]string{
		{`SELECT * FROM "a" WHERE "id" IN ($1,$2,$3) LIMIT 20 OFFSET 40`, `SELECT * FROM "a" WHERE "id" IN ($4) LIMIT 10 OFFSET 0`},
		{`INSERT INTO "a"("x","y") VALUES($1,$2),($3,$4)`, "INSERT INTO \"a\"(\"x\",\"y\")\n VALUES($1,$2)"},
		{`INSERT INTO "a"("x") VALUES($1),($2)`, `INSERT INTO "a"("x") VALUES($7)`},
		{`SET LOCAL search_path TO "tenant_default", shared, public, pg_temp`, `SET LOCAL search_path TO "tenant_vogo_test", shared, public, pg_temp`},
	}
	for _, c := range cases {
		if a, b := Normalize(c[0]), Normalize(c[1]); a != b {
			t.Errorf("expected one shape:\n%s\n%s", a, b)
		}
	}
	if Normalize(`SELECT * FROM "a" WHERE "x"=$1`) == Normalize(`SELECT * FROM "a" WHERE "y"=$1`) {
		t.Error("statements on different columns must stay different shapes")
	}
	// 表名也以 tenant_ 开头，只有 search_path 里的租户 schema 名归一，表名不动。
	if Normalize(`SELECT "tenant_member"."id" FROM "tenant_member"`) == Normalize(`SELECT "tenant_order"."id" FROM "tenant_order"`) {
		t.Error("tables whose names start with tenant_ must stay different shapes")
	}
}

func TestFunctionNameMatchesStaticNames(t *testing.T) {
	cases := map[string]string{
		"vogo/internal/service/member.(*sMember).List.func1.2": "vogo/internal/service/member.sMember.List",
		"vogo/internal/service/member.listTx":                  "vogo/internal/service/member.listTx",
		"vogo/internal/library/x.Map[...].Get.gowrap1":         "vogo/internal/library/x.Map.Get",
	}
	for in, want := range cases {
		if got := FunctionName(in); got != want {
			t.Errorf("FunctionName(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestOriginOfTreatsStatementsIssuedInsideTestCallbacksAsTestStatements(t *testing.T) {
	driver := runtime.Frame{Function: "vogo/internal/library/pgmodel.(*postgresMetadataDriver).DoCommit", File: "driver.go"}
	scope := runtime.Frame{Function: "vogo/internal/library/tenancy.(*sTenantScope).WithTenantContext", File: "scope.go"}
	testFunc := runtime.Frame{Function: "vogo/internal/middleware.TestOperLog", File: "oper_log_pg_test.go"}
	testCallback := runtime.Frame{Function: "vogo/internal/middleware.TestOperLog.func1", File: "oper_log_pg_test.go"}
	helper := runtime.Frame{Function: "vogo/internal/test/bizfixture.With", File: "fixture.go"}
	service := runtime.Frame{Function: "vogo/internal/service/member.(*sMember).List.func2", File: "member.go"}
	handler := runtime.Frame{Function: "vogo/internal/middleware.ResponseHandler", File: "response.go"}
	controller := runtime.Frame{Function: "vogo/internal/controller/admin/member.(*cMember).List", File: "member.go"}
	operLog := runtime.Frame{Function: "vogo/internal/middleware.OperLog", File: "oper_log.go"}
	router := runtime.Frame{Function: "vogo/internal/router.Bind.BlockListedPages.func1", File: "routes.go"}
	netHTTP := runtime.Frame{Function: "net/http.serverHandler.ServeHTTP", File: "server.go"}

	cases := []struct {
		name                string
		frames              []runtime.Frame
		caller, entry, test string
	}{
		{"test callback inside tenant scope", []runtime.Frame{driver, testCallback, scope, testFunc}, "", "", "vogo/internal/middleware.TestOperLog"},
		{"fixture helper inside tenant scope", []runtime.Frame{driver, helper, scope, testFunc}, "", "", "vogo/internal/middleware.TestOperLog"},
		{"service called from a test", []runtime.Frame{driver, service, scope, handler, testFunc},
			"vogo/internal/service/member.sMember.List", "vogo/internal/library/tenancy.sTenantScope.WithTenantContext", "vogo/internal/middleware.TestOperLog"},
		// 接口巡检的请求：路由和中间件包在控制器外面，入口取控制器。
		{"HTTP request through router and middleware", []runtime.Frame{driver, service, controller, handler, router, netHTTP},
			"vogo/internal/service/member.sMember.List", "vogo/internal/controller/admin/member.cMember.List", ""},
		// 中间件自己发的语句（操作日志）：调用方和入口都是中间件。
		{"statement issued by middleware", []runtime.Frame{driver, operLog, handler, router, netHTTP},
			"vogo/internal/middleware.OperLog", "vogo/internal/middleware.OperLog", ""},
	}
	for _, c := range cases {
		caller, entry, test := originOf(c.frames)
		if caller != c.caller || entry != c.entry || test != c.test {
			t.Errorf("%s: got (%q, %q, %q), want (%q, %q, %q)", c.name, caller, entry, test, c.caller, c.entry, c.test)
		}
	}
}
