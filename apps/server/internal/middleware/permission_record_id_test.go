package middleware

import (
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/net/ghttp"
	"github.com/gogf/gf/v2/util/guid"
)

// GoFrame 绑定请求参数时不区分大小写并忽略 _ - 空格，权限判断必须按同样的规则识别记录编号，
// 否则只有「新增」权限的人可以把参数写成 Id 来修改已有数据。
func TestRecordIDIsRecognisedHoweverTheKeyIsSpelled(t *testing.T) {
	for _, key := range []string{"id", "Id", "ID", "i_d", "I-D", " id"} {
		if !requestCarriesRecordID(map[string]any{key: "123"}) {
			t.Fatalf("key %q must count as a record id", key)
		}
	}
	// 服务按 id > 0 判断编辑，"00"、负数、非数字都会被当成新建，权限也必须按新增要求。
	for _, params := range []map[string]any{{}, {"id": "0"}, {"id": ""}, {"ids": "1"}, {"pid": "5"},
		{"id": "00"}, {"id": "-1"}, {"id": -1}, {"id": "0.0"}, {"id": "abc"}} {
		if requestCarriesRecordID(params) {
			t.Fatalf("%v must not count as editing an existing record", params)
		}
	}
}

// 请求参数的值按 JSON 解码后的原始类型判断：绑定到 int64 时 true 会变成 1、1.5 会变成 1，
// 它们都在修改已有记录，必须按编辑要求权限。
func TestRecordIDFollowsBindingConversionOfRawValues(t *testing.T) {
	cases := []struct {
		name  string
		value any
		want  bool
	}{
		{name: "json true", value: true, want: true},
		{name: "json false", value: false, want: false},
		{name: "json number", value: json.Number("1"), want: true},
		{name: "json fraction", value: json.Number("1.5"), want: true},
		{name: "json fraction below one", value: json.Number("0.5"), want: false},
		{name: "json exponent", value: json.Number("1e3"), want: true},
		{name: "hex string", value: "0x10", want: true},
		{name: "plus sign", value: "+5", want: true},
		{name: "padded string binds to zero", value: " 5 ", want: false},
		{name: "json null", value: nil, want: false},
		{name: "array", value: []any{"1"}, want: false},
		{name: "object", value: map[string]any{"id": "3"}, want: false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := requestCarriesRecordID(map[string]any{"id": tc.value}); got != tc.want {
				t.Fatalf("requestCarriesRecordID(id=%#v) = %v, want %v", tc.value, got, tc.want)
			}
		})
	}
}

type recordIDBindingReq struct {
	Id int64 `json:"id"`
}

// 权限判断与真实的请求绑定必须一致：绑定后 id > 0（服务按编辑处理）时一定要求编辑权限，
// 绑定后 id <= 0（服务按新增处理）时只要求新增权限。
func TestRecordIDDetectionMatchesRequestBinding(t *testing.T) {
	baseURL := serveRecordIDBinding(t)
	client := http.Client{Timeout: 3 * time.Second}
	jsonBodies := []string{
		`{"id":true}`, `{"Id":true}`, `{"i_d":true}`, `{"id":false}`, `{"id":null}`, `{}`,
		`{"id":1}`, `{"id":1.5}`, `{"id":0.5}`, `{"id":-0.5}`, `{"id":1e3}`, `{"id":1e400}`,
		`{"id":"1.5"}`, `{"id":"0x10"}`, `{"id":"+5"}`, `{"id":" 5 "}`, `{"id":"1_000"}`,
		`{"id":"Infinity"}`, `{"id":"NaN"}`, `{"id":"true"}`, `{"id":"abc"}`, `{"id":"00"}`,
		`{"id":-1}`, `{"id":[1]}`, `{"id":[]}`, `{"id":{"id":3}}`, `{"id":9223372036854775808}`,
		// GoFrame 只去掉 ASCII 符号，非 ASCII 的空白、软连字符、全角字母都保留，这些写法不会绑定到 id。
		`{"i­d":5}`, `{"i d":5}`, `{"ｉd":5}`, `{"ıd":5}`, `{"I-d":5}`,
	}
	for _, body := range jsonBodies {
		assertRecordIDMatchesBinding(t, client, baseURL, "application/json", body)
	}
	formBodies := []string{"id=true", "id=1.5", "id=0x10", "id[]=3", "id=%205", "id=0&id=7", "id=7&id=0"}
	for _, body := range formBodies {
		assertRecordIDMatchesBinding(t, client, baseURL, "application/x-www-form-urlencoded", body)
	}
}

func serveRecordIDBinding(t *testing.T) string {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	server := g.Server(guid.S())
	server.SetDumpRouterMap(false)
	if err = server.SetListener(listener); err != nil {
		t.Fatal(err)
	}
	server.BindHandler("POST:/record-id", func(r *ghttp.Request) {
		var req recordIDBindingReq
		if parseErr := r.Parse(&req); parseErr != nil {
			r.Response.Write("parse error: ", parseErr.Error())
			return
		}
		r.Response.Write(fmt.Sprintf("bound=%t carries=%t", req.Id > 0, isUpdatePermissionRequest(r)))
	})
	if err = server.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = server.Shutdown() })
	return fmt.Sprintf("http://127.0.0.1:%d/record-id", server.GetListenedPort())
}

func assertRecordIDMatchesBinding(t *testing.T, client http.Client, url, contentType, body string) {
	t.Helper()
	response, err := client.Post(url, contentType, strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	data, err := io.ReadAll(response.Body)
	if err != nil {
		t.Fatal(err)
	}
	var bound, carries bool
	if _, err = fmt.Sscanf(string(data), "bound=%t carries=%t", &bound, &carries); err != nil {
		t.Fatalf("%s body %s: unexpected response %q", contentType, body, data)
	}
	if bound != carries {
		t.Fatalf("%s body %s: bound id > 0 is %v but permission treats it as editing = %v", contentType, body, bound, carries)
	}
}
