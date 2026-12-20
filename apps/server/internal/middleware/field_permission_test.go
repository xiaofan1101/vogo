package middleware

import (
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/gogf/gf/v2/errors/gerror"
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/net/ghttp"
	"github.com/gogf/gf/v2/os/gtime"
	"github.com/gogf/gf/v2/util/gconv"
	"github.com/gogf/gf/v2/util/guid"

	attachmentv1 "vogo/api/admin/common/attachment/v1"
	itemv1 "vogo/api/admin/configcenter/item/v1"
	inboxv1 "vogo/api/admin/system/inbox/v1"
	rolev1 "vogo/api/admin/system/role/v1"
	userv1 "vogo/api/admin/system/user/v1"
	"vogo/internal/consts"
	"vogo/internal/library/fieldpolicy"
	systemaccess "vogo/internal/service/system/access"
)

// 字段守卫按 GetRequestMap 判断请求提交了哪些受限字段；GoFrame 绑定 DTO 时还会合并重复的查询参数，
// 并按 Go 字段名做大小写折叠、去符号的模糊匹配。这里对已登记字段规则的路由穷举参数名写法和传参方式，
// 用真实的 ghttp 绑定逐个比对：守卫看到的值必须就是绑定进 DTO 的值，否则请求必须在进入接口前以参数错误拒绝。
var guardBindingRoutes = []struct {
	key string
	req any
}{
	{"POST /admin/user/status", userv1.StatusReq{}},
	{"POST /admin/role/status", rolev1.StatusReq{}},
	{"POST /admin/user/dept", userv1.DeptReq{}},
	{"POST /admin/user/create", userv1.CreateReq{Fields: userv1.Fields{}}},
	{"POST /admin/role/permissions/create", rolev1.CreateReq{Fields: rolev1.Fields{}}},
	{"POST /admin/config-center/items/create", itemv1.CreateReq{Fields: itemv1.Fields{}}},
	{"GET /admin/notice/inbox", inboxv1.GetListReq{}},
	{"GET /admin/attachment/download", attachmentv1.DownloadReq{}},
}

const guardViewCtxKey = "fieldGuardView"

type guardBindingCase struct {
	name, query, contentType, body string
	// legitimate 标记正常前端会用的写法，这类请求不能被拒绝。
	legitimate bool
}

func TestFieldGuardSeesExactlyWhatGoFrameBinds(t *testing.T) {
	baseURL := serveGuardBinding(t)
	client := &http.Client{Timeout: 5 * time.Second}
	consistent, rejected := 0, 0
	for _, route := range guardBindingRoutes {
		method, path, _ := strings.Cut(route.key, " ")
		policyRoute, ok := fieldpolicy.Catalog.Routes[route.key]
		if !ok {
			t.Fatalf("%s is not a registered field route", route.key)
		}
		reqType := reflect.TypeOf(route.req)
		for _, key := range declaredTopLevelKeys(policyRoute) {
			field, found := fieldByJSONName(reqType, key)
			if !found {
				t.Fatalf("%s: %T has no field bound to %q", route.key, route.req, key)
			}
			for _, tc := range guardBindingCases(method, key, field) {
				outcome, detail := sendGuardBindingCase(t, client, method, baseURL+"/api/v1"+path, tc)
				switch {
				case outcome == "consistent":
					consistent++
				case outcome == "rejected" && !tc.legitimate:
					rejected++
				default:
					t.Errorf("%s %s [%s]: %s", route.key, key, tc.name, detail)
				}
			}
		}
	}
	if consistent == 0 || rejected == 0 {
		t.Fatalf("expected both accepted and rejected requests, got consistent=%d rejected=%d", consistent, rejected)
	}
}

func serveGuardBinding(t *testing.T) string {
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
	// 与 FieldPermission 在查询角色字段策略之前的步骤相同：先拒绝有歧义的参数，再做守卫的参数名检查；
	// 没有字段策略时守卫不读库，这里只比对参数可见性。
	server.BindMiddleware("/*", writeGuardBindingError, func(r *ghttp.Request) {
		if err := ambiguousRequestParams(r); err != nil {
			r.SetError(err)
			return
		}
		route := fieldpolicy.Catalog.Routes[r.Method+" "+normalizePermissionPath(r.URL.Path)]
		params := r.GetRequestMap()
		if _, err := systemaccess.PrepareFieldParams(r.GetCtx(), route, params); err != nil {
			r.SetError(err)
			return
		}
		r.SetCtxVar(guardViewCtxKey, params)
		r.Middleware.Next()
	})
	for _, route := range guardBindingRoutes {
		method, path, _ := strings.Cut(route.key, " ")
		policyRoute := fieldpolicy.Catalog.Routes[route.key]
		reqType := reflect.TypeOf(route.req)
		server.BindHandler(method+":/api/v1"+path, func(r *ghttp.Request) {
			r.Response.Write(compareGuardWithBinding(r, policyRoute, reqType))
		})
	}
	if err = server.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = server.Shutdown() })
	return fmt.Sprintf("http://127.0.0.1:%d", server.GetListenedPort())
}

// writeGuardBindingError 只输出错误码，不经过 ResponseHandler，避免数千条预期的参数错误刷屏日志。
func writeGuardBindingError(r *ghttp.Request) {
	r.Middleware.Next()
	if err := r.GetError(); err != nil {
		r.Response.ClearBuffer()
		r.Response.Status = http.StatusOK
		r.Response.Write(fmt.Sprintf("error %d: %s", gerror.Code(err).Code(), err.Error()))
	}
}

func compareGuardWithBinding(r *ghttp.Request, route fieldpolicy.Route, reqType reflect.Type) string {
	view, _ := r.GetCtxVar(guardViewCtxKey).Val().(map[string]any)
	bound := reflect.New(reqType)
	if err := r.GetRequestStruct(bound.Interface()); err != nil {
		return "bind error: " + err.Error()
	}
	for _, key := range declaredTopLevelKeys(route) {
		field, _ := fieldByJSONName(reqType, key)
		expected := reflect.New(reqType)
		if value, present := view[key]; present {
			_ = gconv.Struct(map[string]any{key: value}, expected.Interface())
		} else if def := field.Tag.Get("d"); def != "" {
			_ = gconv.Struct(map[string]any{key: def}, expected.Interface())
		}
		got := bound.Elem().FieldByIndex(field.Index).Interface()
		want := expected.Elem().FieldByIndex(field.Index).Interface()
		if !reflect.DeepEqual(got, want) {
			return fmt.Sprintf("mismatch: %s guard sees %#v but binding got %#v", key, want, got)
		}
	}
	return "consistent"
}

// declaredTopLevelKeys 是字段守卫按名称读取的顶层参数：记录键、受限输入和筛选条件。
func declaredTopLevelKeys(route fieldpolicy.Route) []string {
	seen := map[string]bool{}
	keys := []string{}
	add := func(path string) {
		root, _, _ := strings.Cut(path, ".")
		root = strings.TrimSuffix(root, "[]")
		if root != "" && !seen[root] {
			seen[root] = true
			keys = append(keys, root)
		}
	}
	add(route.RecordKey)
	for input := range route.Inputs {
		add(input)
	}
	for query := range route.Queries {
		add(query)
	}
	if route.Resource == "config-center:item" && route.Inputs["value"] != "" {
		add("keepSecret")
	}
	return keys
}

func fieldByJSONName(reqType reflect.Type, name string) (reflect.StructField, bool) {
	for _, field := range reflect.VisibleFields(reqType) {
		if field.Anonymous || !field.IsExported() {
			continue
		}
		tag, _, _ := strings.Cut(field.Tag.Get("json"), ",")
		if tag == name {
			return field, true
		}
	}
	return reflect.StructField{}, false
}

// guardBindingCases 给一个参数生成各种写法：大小写、Unicode 折叠（ſ、K）、ASCII 与非 ASCII 符号、Go 字段名，
// 再分别放进 JSON 请求体、查询参数（单个、重复、数组、下标）、表单，以及查询与请求体混用。
func guardBindingCases(method, key string, field reflect.StructField) []guardBindingCase {
	jsonA, jsonB, queryA, queryB := sampleValues(field.Type)
	spellings := []string{key}
	addSpelling := func(spelling string) {
		for _, existing := range spellings {
			if existing == spelling {
				return
			}
		}
		spellings = append(spellings, spelling)
	}
	upperFirst := strings.ToUpper(key[:1]) + key[1:]
	for _, spelling := range []string{
		strings.ToUpper(key), upperFirst, strings.ToLower(key), field.Name, strings.ToLower(field.Name[:1]) + field.Name[1:],
		key[:1] + "_" + key[1:], key[:1] + "-" + key[1:], key[:1] + " " + key[1:], key[:1] + "." + key[1:], "_" + key,
		strings.NewReplacer("s", "ſ", "S", "ſ").Replace(key), strings.NewReplacer("k", "K", "K", "K").Replace(key),
		strings.NewReplacer("s", "ſ").Replace(strings.ToUpper(key[:1]) + key[1:]),
		key[:1] + " " + key[1:], key[:1] + "\u200b" + key[1:], key[:1] + "\u00ad" + key[1:],
	} {
		addSpelling(spelling)
	}
	marshal := func(value map[string]any) string {
		data, _ := json.Marshal(value)
		return string(data)
	}
	isSlice := field.Type.Kind() == reflect.Slice
	cases := []guardBindingCase{}
	for _, spelling := range spellings {
		exact := spelling == key
		q := url.QueryEscape(spelling)
		cases = append(cases,
			guardBindingCase{name: "json " + spelling, contentType: "application/json", body: marshal(map[string]any{spelling: jsonA}), legitimate: exact},
			guardBindingCase{name: "query " + spelling, query: q + "=" + url.QueryEscape(queryA), legitimate: exact && !isSlice},
			guardBindingCase{name: "repeated query " + spelling, query: q + "=" + url.QueryEscape(queryA) + "&" + q + "=" + url.QueryEscape(queryB)},
			guardBindingCase{name: "query array " + spelling, query: q + "[]=" + url.QueryEscape(queryA) + "&" + q + "[]=" + url.QueryEscape(queryB), legitimate: exact && isSlice && method == http.MethodGet},
			guardBindingCase{name: "query index " + spelling, query: q + "[0]=" + url.QueryEscape(queryA) + "&" + q + "[1]=" + url.QueryEscape(queryB)},
			guardBindingCase{name: "query array then plain " + spelling, query: q + "[]=" + url.QueryEscape(queryA) + "&" + url.QueryEscape(key) + "=" + url.QueryEscape(queryB)},
			guardBindingCase{name: "query and json " + spelling, query: url.QueryEscape(key) + "=" + url.QueryEscape(queryA), contentType: "application/json", body: marshal(map[string]any{spelling: jsonB})},
		)
		if method != http.MethodGet {
			cases = append(cases, guardBindingCase{name: "repeated form " + spelling, contentType: "application/x-www-form-urlencoded", body: q + "=" + url.QueryEscape(queryA) + "&" + q + "=" + url.QueryEscape(queryB)})
		}
		if !exact {
			cases = append(cases,
				guardBindingCase{name: "json with alias " + spelling, contentType: "application/json", body: marshal(map[string]any{key: jsonA, spelling: jsonB})},
				guardBindingCase{name: "query alias and json " + spelling, query: q + "=" + url.QueryEscape(queryA), contentType: "application/json", body: marshal(map[string]any{key: jsonB})},
				guardBindingCase{name: "query with alias " + spelling, query: url.QueryEscape(key) + "=" + url.QueryEscape(queryA) + "&" + q + "=" + url.QueryEscape(queryB)},
			)
		}
	}
	return cases
}

func sampleValues(fieldType reflect.Type) (jsonA, jsonB any, queryA, queryB string) {
	for fieldType.Kind() == reflect.Pointer {
		fieldType = fieldType.Elem()
	}
	switch {
	case fieldType == reflect.TypeOf(gtime.Time{}):
		return "2030-01-02 03:04:05", "2031-01-02 03:04:05", "2030-01-02 03:04:05", "2031-01-02 03:04:05"
	case fieldType.Kind() == reflect.Slice:
		return []any{"101", "102"}, []any{"201"}, "101", "201"
	case fieldType.Kind() == reflect.Bool:
		return true, false, "true", "false"
	case fieldType.Kind() == reflect.String:
		return "alpha", "beta", "alpha", "beta"
	default:
		return 2, 1, "2", "1"
	}
}

// sendGuardBindingCase 返回 consistent（守卫与绑定一致）、rejected（以参数错误拒绝）或其他（失败）。
func sendGuardBindingCase(t *testing.T, client *http.Client, method, target string, tc guardBindingCase) (string, string) {
	t.Helper()
	if tc.query != "" {
		target += "?" + tc.query
	}
	var body io.Reader
	if tc.body != "" {
		body = strings.NewReader(tc.body)
	}
	request, err := http.NewRequest(method, target, body)
	if err != nil {
		t.Fatal(err)
	}
	if tc.contentType != "" {
		request.Header.Set("Content-Type", tc.contentType)
	}
	response, err := client.Do(request)
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	data, err := io.ReadAll(response.Body)
	if err != nil {
		t.Fatal(err)
	}
	text := string(data)
	switch {
	case text == "consistent":
		return "consistent", text
	case strings.HasPrefix(text, "bind error:"):
		return "rejected", text
	case strings.HasPrefix(text, "mismatch:"):
		return "mismatch", text
	}
	if strings.HasPrefix(text, fmt.Sprintf("error %d:", consts.CodeParamInvalid)) {
		return "rejected", text
	}
	return "unexpected", fmt.Sprintf("status %d body %s", response.StatusCode, text)
}

// 未登录的 /admin/auth 分组不经过 FieldPermission，RejectAmbiguousParams 让整个后台前缀使用同一规则；
// 后台以外的地址不受影响。
func TestRejectAmbiguousParamsCoversOnlyTheAdminPrefix(t *testing.T) {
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
	server.BindMiddleware("/*", writeGuardBindingError, RejectAmbiguousParams)
	server.BindHandler("POST:/api/v1/admin/auth/login", func(r *ghttp.Request) { r.Response.Write("handled") })
	server.BindHandler("GET:/api/v1/health", func(r *ghttp.Request) { r.Response.Write("handled") })
	if err = server.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = server.Shutdown() })
	base := fmt.Sprintf("http://127.0.0.1:%d", server.GetListenedPort())
	client := &http.Client{Timeout: 5 * time.Second}
	rejected := fmt.Sprintf("error %d:", consts.CodeParamInvalid)
	for _, tc := range []struct{ method, target, body, want string }{
		{http.MethodPost, "/api/v1/admin/auth/login?tenant=a&tenant=b", `{}`, rejected},
		{http.MethodPost, "/api/v1/admin/auth/login?tenant=a", `{"Tenant":"b"}`, rejected},
		{http.MethodPost, "/api/v1/admin/auth/login?tenant=a", `{"username":"u"}`, "handled"},
		{http.MethodGet, "/api/v1/health?x=1&x=2", "", "handled"},
	} {
		request, err := http.NewRequest(tc.method, base+tc.target, strings.NewReader(tc.body))
		if err != nil {
			t.Fatal(err)
		}
		request.Header.Set("Content-Type", "application/json")
		response, err := client.Do(request)
		if err != nil {
			t.Fatal(err)
		}
		data, _ := io.ReadAll(response.Body)
		_ = response.Body.Close()
		if !strings.HasPrefix(string(data), tc.want) {
			t.Fatalf("%s %s %s: got %s, want prefix %s", tc.method, tc.target, tc.body, data, tc.want)
		}
	}
}
