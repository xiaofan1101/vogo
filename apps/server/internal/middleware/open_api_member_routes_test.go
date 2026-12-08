package middleware

import (
	"encoding/json"
	"os"
	"strings"
	"testing"
)

// 会员接口都由官网前端直接调用，不走开放接口门禁：接口契约里每个 /api/v1/member/ 路由都必须登记为一方路由
// （第三方登录回调按正则匹配）。新增会员接口漏登记时，官网调用会被门禁拒绝（403「API 未开放」）。
func TestEveryMemberRouteIsFirstParty(t *testing.T) {
	raw, err := os.ReadFile("../router/admin-openapi.json")
	if err != nil {
		t.Fatal(err)
	}
	var spec struct {
		Paths map[string]map[string]json.RawMessage `json:"paths"`
	}
	if err := json.Unmarshal(raw, &spec); err != nil {
		t.Fatal(err)
	}
	// 用合法样例替换路径参数，回调路由才能按真实请求的形式匹配。
	sample := strings.NewReplacer("{provider}", "github", "{appRef}", "1", "{scope}", "notify")
	checked := 0
	for path, operations := range spec.Paths {
		if !strings.HasPrefix(path, "/api/v1/member/") {
			continue
		}
		for method := range operations {
			method = strings.ToUpper(method)
			if method != "GET" && method != "POST" {
				continue
			}
			checked++
			concrete := sample.Replace(path)
			if !firstPartyAPIRoutes[method+" "+path] && !memberOAuthCallbackRoute(method, concrete) {
				t.Errorf("%s %s is a member route but is not registered as first-party", method, path)
			}
		}
	}
	if checked == 0 {
		t.Fatal("no member routes found in the contract")
	}
}
