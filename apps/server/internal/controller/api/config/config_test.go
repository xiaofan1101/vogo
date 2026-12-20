package config

import (
	"encoding/json"
	"fmt"
	"io"
	"maps"
	"net"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/gogf/gf/v2/errors/gerror"
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/net/ghttp"
	"github.com/gogf/gf/v2/util/guid"

	configv1 "vogo/api/api/config/v1"
	"vogo/internal/consts"
	"vogo/internal/model"
)

func TestClientQueryJSONValidationUsesClientSafeCode(t *testing.T) {
	if _, err := parseClientLabels("{"); gerror.Code(err).Code() != consts.CodeParamInvalid {
		t.Fatalf("invalid labels must use parameter error code, got %v", err)
	}
	if _, err := parseClientNotifications("{"); gerror.Code(err).Code() != consts.CodeParamInvalid {
		t.Fatalf("invalid notifications must use parameter error code, got %v", err)
	}
}

func notificationsQuery(t *testing.T, items []configv1.ClientNotification) string {
	t.Helper()
	data, err := json.Marshal(items)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

// 同一命名空间重复订阅只保留一项，并保留最小的通知 ID，保证任何一个旧版本都能收到变更。
func TestParseClientNotificationsDeduplicatesByNamespace(t *testing.T) {
	got, err := parseClientNotifications(notificationsQuery(t, []configv1.ClientNotification{
		{NamespaceName: "application", NotificationId: 5},
		{NamespaceName: "application", NotificationId: 3},
		{NamespaceName: "db", NotificationId: -1},
		{NamespaceName: "application", NotificationId: 9},
	}))
	if err != nil {
		t.Fatal(err)
	}
	want := []configv1.ClientNotification{{NamespaceName: "application", NotificationId: 3}, {NamespaceName: "db", NotificationId: -1}}
	if fmt.Sprint(got) != fmt.Sprint(want) {
		t.Fatalf("deduplicated notifications = %v, want %v", got, want)
	}
}

// 一次长轮询最多订阅 100 个不同命名空间，超出返回参数错误；重复项去重后再计数。
func TestParseClientNotificationsLimitsNamespaceCount(t *testing.T) {
	items := make([]configv1.ClientNotification, 0, maxClientNotifications+1)
	for i := 0; i < maxClientNotifications; i++ {
		items = append(items, configv1.ClientNotification{NamespaceName: fmt.Sprintf("ns-%d", i), NotificationId: -1})
	}
	if got, err := parseClientNotifications(notificationsQuery(t, items)); err != nil || len(got) != maxClientNotifications {
		t.Fatalf("%d namespaces must be accepted, got %d err=%v", maxClientNotifications, len(got), err)
	}
	items = append(items, configv1.ClientNotification{NamespaceName: "one-too-many", NotificationId: -1})
	if _, err := parseClientNotifications(notificationsQuery(t, items)); gerror.Code(err).Code() != consts.CodeParamInvalid {
		t.Fatalf("%d namespaces must be rejected as a parameter error, got %v", len(items), err)
	}
	duplicates := make([]configv1.ClientNotification, 0, 3*maxClientNotifications)
	for i := 0; i < 3*maxClientNotifications; i++ {
		duplicates = append(duplicates, configv1.ClientNotification{NamespaceName: "application", NotificationId: int64(i)})
	}
	if got, err := parseClientNotifications(notificationsQuery(t, duplicates)); err != nil || len(got) != 1 {
		t.Fatalf("duplicated namespace must collapse to one item, got %d err=%v", len(got), err)
	}
}

// 实例登记会持久化 labels，键数、键长和值长都有上限，超出返回参数错误。
func TestParseClientLabelsLimitsSize(t *testing.T) {
	labelsQuery := func(labels map[string]string) string {
		data, err := json.Marshal(labels)
		if err != nil {
			t.Fatal(err)
		}
		return string(data)
	}
	full := map[string]string{}
	for i := 0; i < maxClientLabels; i++ {
		full[fmt.Sprintf("k%d", i)] = "v"
	}
	accepted := []map[string]string{
		full,
		{strings.Repeat("键", maxClientLabelKeyLength): strings.Repeat("值", maxClientLabelValueLength)},
	}
	for _, labels := range accepted {
		if got, err := parseClientLabels(labelsQuery(labels)); err != nil || len(got) != len(labels) {
			t.Fatalf("labels within limits must be accepted, got %d err=%v", len(got), err)
		}
	}
	tooMany := map[string]string{"extra": "v"}
	for key, value := range full {
		tooMany[key] = value
	}
	rejected := map[string]map[string]string{
		"too many keys":      tooMany,
		"key too long":       {strings.Repeat("k", maxClientLabelKeyLength+1): "v"},
		"value too long":     {"region": strings.Repeat("v", maxClientLabelValueLength+1)},
		"multibyte too long": {"region": strings.Repeat("值", maxClientLabelValueLength+1)},
	}
	for name, labels := range rejected {
		if _, err := parseClientLabels(labelsQuery(labels)); gerror.Code(err).Code() != consts.CodeParamInvalid {
			t.Errorf("%s: labels must be rejected as a parameter error, got %v", name, err)
		}
	}
}

// 原始配置按命名空间格式返回 Content-Type，任何响应都禁止浏览器嗅探内容类型。
func TestRawConfigResponsesDisableContentSniffing(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	server := g.Server(guid.S())
	server.SetDumpRouterMap(false)
	if err = server.SetListener(listener); err != nil {
		t.Fatal(err)
	}
	server.BindHandler("/raw", func(r *ghttp.Request) {
		if _, err := NewV1().RawConfig(r.Context(), &configv1.RawConfigReq{Format: "json"}); err == nil {
			r.Response.WriteStatus(http.StatusInternalServerError, "request without credential must fail")
		}
	})
	if err = server.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = server.Shutdown() })

	client := http.Client{Timeout: 3 * time.Second}
	response, err := client.Get(fmt.Sprintf("http://127.0.0.1:%d/raw", server.GetListenedPort()))
	if err != nil {
		t.Fatal(err)
	}
	_ = response.Body.Close()
	if response.StatusCode == http.StatusInternalServerError {
		t.Fatal("raw config request without credential did not fail")
	}
	if got := response.Header.Get("X-Content-Type-Options"); got != "nosniff" {
		t.Fatalf("X-Content-Type-Options = %q, want nosniff", got)
	}
}

// If-None-Match 按原有规则去掉首尾空白和引号后交给 service。
func TestParseIfNoneMatchTrimsSpacesAndQuotes(t *testing.T) {
	for header, want := range map[string]string{
		`"rel-1"`:     "rel-1",
		`  "rel-1"  `: "rel-1",
		"rel-1":       "rel-1",
		`""`:          "",
		"   ":         "",
		"":            "",
	} {
		if got := parseIfNoneMatch(header); got != want {
			t.Errorf("parseIfNoneMatch(%q) = %q, want %q", header, got, want)
		}
	}
}

// 是否返回 304 只看 service 的 NotModified：版本比较只在 service 里做一次，controller 不再自己比较 releaseKey 和 If-None-Match。
func TestClientConfigResponsesFollowNotModifiedOnly(t *testing.T) {
	outputs := map[string]*model.ConfigCenterClientConfigOutput{
		"modified":     {AppId: "app", Cluster: "default", NamespaceName: "application", Format: "json", ReleaseKey: "rel-1", Configurations: map[string]string{"content": `{"a":1}`}},
		"not-modified": {AppId: "app", Cluster: "default", NamespaceName: "application", Format: "json", ReleaseKey: "rel-1", NotModified: true},
	}
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	server := g.Server(guid.S())
	server.SetDumpRouterMap(false)
	if err = server.SetListener(listener); err != nil {
		t.Fatal(err)
	}
	server.BindHandler("/config/{case}", func(r *ghttp.Request) {
		writeClientConfig(r, outputs[r.Get("case").String()])
	})
	server.BindHandler("/raw/{case}", func(r *ghttp.Request) {
		if err := writeClientRawConfig(r, outputs[r.Get("case").String()], "json"); err != nil {
			r.Response.WriteStatus(http.StatusInternalServerError, err.Error())
		}
	})
	if err = server.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = server.Shutdown() })

	client := http.Client{Timeout: 3 * time.Second}
	get := func(path, ifNoneMatch string) (int, http.Header, string) {
		t.Helper()
		request, err := http.NewRequest(http.MethodGet, fmt.Sprintf("http://127.0.0.1:%d%s", server.GetListenedPort(), path), nil)
		if err != nil {
			t.Fatal(err)
		}
		if ifNoneMatch != "" {
			request.Header.Set("If-None-Match", ifNoneMatch)
		}
		response, err := client.Do(request)
		if err != nil {
			t.Fatal(err)
		}
		defer response.Body.Close()
		body, err := io.ReadAll(response.Body)
		if err != nil {
			t.Fatal(err)
		}
		return response.StatusCode, response.Header, string(body)
	}
	for _, step := range []struct {
		name, path, ifNoneMatch string
	}{
		{"modified with the current releaseKey", "/config/modified?releaseKey=rel-1", ""},
		{"modified with the current If-None-Match", "/config/modified", `"rel-1"`},
	} {
		status, header, body := get(step.path, step.ifNoneMatch)
		var res configv1.ConfigRes
		if status != http.StatusOK || json.Unmarshal([]byte(body), &res) != nil || !maps.Equal(res.Configurations, outputs["modified"].Configurations) || res.ReleaseKey != "rel-1" {
			t.Errorf("%s: status=%d body=%q, want 200 with the full configuration", step.name, status, body)
		}
		if header.Get("ETag") != `"rel-1"` {
			t.Errorf("%s: ETag = %q", step.name, header.Get("ETag"))
		}
	}
	if status, _, body := get("/raw/modified", `"rel-1"`); status != http.StatusOK || body != `{"a":1}` {
		t.Errorf("raw modified: status=%d body=%q, want 200 with the file content", status, body)
	}
	for _, path := range []string{"/config/not-modified", "/raw/not-modified"} {
		status, header, body := get(path, "")
		if status != http.StatusNotModified || body != "" || header.Get("ETag") != `"rel-1"` {
			t.Errorf("%s: status=%d body=%q etag=%q, want 304 without body", path, status, body, header.Get("ETag"))
		}
	}
}
