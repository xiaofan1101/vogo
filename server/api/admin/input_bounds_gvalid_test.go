package admin_test

import (
	"fmt"
	"io"
	"net"
	"net/http"
	"strings"
	"testing"

	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/net/ghttp"
	"github.com/gogf/gf/v2/util/guid"
)

type boundsProbeItem struct {
	Name string `json:"name" v:"max-length:3#名称过长"`
}

type boundsProbeReq struct {
	Ids      []int64           `json:"ids" v:"max-length:2#编号过多"`
	Tags     []string          `json:"tags" v:"max-length:2|foreach|max-length:3#条数过多||元素过长"`
	Codes    []string          `json:"codes" v:"max-length:2|foreach|length:0,3#代码过多||代码过长"`
	Items    []boundsProbeItem `json:"items" v:"max-length:2#明细过多"`
	Labels   map[string]string `json:"labels" v:"max-length:2|foreach|max-length:3#标签过多||标签过长"`
	Note     string            `json:"note" v:"max-length:3#备注过长"`
	Optional *boundsProbeItem  `json:"optional"`
}

// startBoundsProbeServer 用真实的 ghttp 服务解析请求，与业务路由一样走 r.Parse（Bail + Assoc 请求参数）。
func startBoundsProbeServer(t *testing.T) string {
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
	server.BindHandler("/probe", func(r *ghttp.Request) {
		var req boundsProbeReq
		if err := r.Parse(&req); err != nil {
			r.Response.Write("rejected:" + err.Error())
			return
		}
		r.Response.Write("ok")
	})
	if err = server.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = server.Shutdown() })
	return fmt.Sprintf("http://127.0.0.1:%d/probe", server.GetListenedPort())
}

// TestGoFrameEnforcesInputBoundsAsTheContractAssumes 固定 GoFrame v2.10.4 的实际校验行为，
// TestRequestFieldsDeclareInputBounds 的判定以此为依据：
//   - 切片的 max-length 按元素个数计，不按 JSON 文本长度：两个九位数编号满足 max-length:2；
//     GET 查询串用 ids[]=1&ids[]=2（前端 paramsSerializer: 'brackets'）传数组时同样按个数计。
//   - foreach 只作用于其后第一条规则，并逐个元素校验：max-length:2|foreach|max-length:3 既限条数又限每个元素。
//   - 结构体切片和结构体指针会递归校验，元素结构体字段的 v 标签生效。
//   - 映射的 max-length 按键值对个数计；foreach 对映射不逐项校验，键和值的长度都无法用标签限制。
//   - 提示语按规则名登记，同一字段写两条 max-length 时后一条提示会覆盖前一条：条数超限也显示「元素过长」。
//     需要分别提示时，元素改用 length:0,N（如 max-length:100|foreach|length:0,64#数量过多||单个过长），
//     或者两条规则共用一句同时说明两种上限的提示。
func TestGoFrameEnforcesInputBoundsAsTheContractAssumes(t *testing.T) {
	url := startBoundsProbeServer(t)
	for _, testCase := range []struct {
		body string
		want string
	}{
		{body: `{"ids":[100000001,100000002]}`, want: "ok"},
		{body: `{"ids":[1,2,3]}`, want: "rejected:编号过多"},
		{body: `{"tags":["abc","de"]}`, want: "ok"},
		{body: `{"tags":["abcd"]}`, want: "rejected:元素过长"},
		{body: `{"tags":["a","b","c"]}`, want: "rejected:元素过长"},
		{body: `{"codes":["abc"]}`, want: "ok"},
		{body: `{"codes":["abcd"]}`, want: "rejected:代码过长"},
		{body: `{"codes":["a","b","c"]}`, want: "rejected:代码过多"},
		{body: `{"items":[{"name":"abc"},{"name":"de"}]}`, want: "ok"},
		{body: `{"items":[{"name":"abcd"}]}`, want: "rejected:名称过长"},
		{body: `{"items":[{},{},{}]}`, want: "rejected:明细过多"},
		{body: `{"optional":{"name":"abcd"}}`, want: "rejected:名称过长"},
		{body: `{"labels":{"k":"abcd"}}`, want: "ok"},
		{body: `{"labels":{"abcdef":"v"}}`, want: "ok"},
		{body: `{"labels":{"a":"1","b":"2","c":"3"}}`, want: "rejected:标签过长"},
		{body: `{"note":"字字字"}`, want: "ok"},
		{body: `{"note":"字字字字"}`, want: "rejected:备注过长"},
	} {
		got := postBoundsProbe(t, url, testCase.body)
		if !strings.HasPrefix(got, testCase.want) {
			t.Errorf("%s => %q, want prefix %q", testCase.body, got, testCase.want)
		}
	}
	for query, want := range map[string]string{
		"ids[]=100000001&ids[]=100000002":   "ok",
		"ids[]=1&ids[]=2&ids[]=3":           "rejected:编号过多",
		"tags[]=abc&tags[]=de":              "ok",
		"tags[]=abcd":                       "rejected:元素过长",
		"note=%E5%AD%97%E5%AD%97%E5%AD%97":  "ok",
		"note=%E5%AD%97%E5%AD%97%E5%AD%97x": "rejected:备注过长",
	} {
		if got := getBoundsProbe(t, url+"?"+query); !strings.HasPrefix(got, want) {
			t.Errorf("GET ?%s => %q, want prefix %q", query, got, want)
		}
	}
}

func postBoundsProbe(t *testing.T, url, body string) string {
	t.Helper()
	response, err := http.Post(url, "application/json", strings.NewReader(body))
	return readBoundsProbe(t, response, err)
}

func getBoundsProbe(t *testing.T, url string) string {
	t.Helper()
	response, err := http.Get(url)
	return readBoundsProbe(t, response, err)
}

func readBoundsProbe(t *testing.T, response *http.Response, err error) string {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = response.Body.Close() }()
	content, err := io.ReadAll(response.Body)
	if err != nil {
		t.Fatal(err)
	}
	return string(content)
}
