package logforward

import (
	"bufio"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"vogo/internal/library/inputerror"
)

func sampleEvents() []Event {
	at := time.Date(2026, 12, 6, 10, 30, 0, 0, time.UTC)
	return []Event{
		{ID: "operation:1", Type: Operation, TenantID: "acme", Time: at, Fields: map[string]any{"title": "角色管理 - 保存"}},
		{ID: "operation:2", Type: Operation, TenantID: "acme", Time: at.Add(time.Second), Fields: map[string]any{"title": "角色管理 - 删除"}},
	}
}

type recorded struct {
	path, auth, header, contentType string
	body                            string
}

func recordingServer(t *testing.T, response string) (*httptest.Server, *[]recorded) {
	t.Helper()
	var requests []recorded
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		requests = append(requests, recorded{path: r.URL.Path, auth: r.Header.Get("Authorization"), header: r.Header.Get("X-Log-Token"), contentType: r.Header.Get("Content-Type"), body: string(body)})
		_, _ = w.Write([]byte(response))
	}))
	t.Cleanup(server.Close)
	return server, &requests
}

func lines(body string) []map[string]any {
	var out []map[string]any
	scanner := bufio.NewScanner(strings.NewReader(body))
	for scanner.Scan() {
		if strings.TrimSpace(scanner.Text()) == "" {
			continue
		}
		var item map[string]any
		_ = json.Unmarshal(scanner.Bytes(), &item)
		out = append(out, item)
	}
	return out
}

// Elasticsearch/OpenSearch 用批量写入接口：每条日志一个 index 动作，文档编号就是日志编号，重发会覆盖同一文档；
// 索引名里的 {yyyy.MM.dd} 按日志时间（UTC）展开；API Key 放在 Authorization 头。
func TestElasticsearchSendsABulkRequestKeyedByLogID(t *testing.T) {
	server, requests := recordingServer(t, `{"errors":false,"items":[]}`)
	sender, err := NewSender(Config{Kind: Elasticsearch, Settings: Settings{URL: server.URL, Index: "vogo-logs-{yyyy.MM.dd}", AuthMode: "apikey"}, Secret: "es-api-key"})
	if err != nil {
		t.Fatal(err)
	}
	if err := sender.Send(context.Background(), sampleEvents()); err != nil {
		t.Fatal(err)
	}
	got := (*requests)[0]
	if got.path != "/_bulk" || got.auth != "ApiKey es-api-key" || got.contentType != "application/x-ndjson" {
		t.Fatalf("request = %+v", got)
	}
	items := lines(got.body)
	if len(items) != 4 {
		t.Fatalf("bulk body = %s, want an action and a document per log", got.body)
	}
	action := items[0]["index"].(map[string]any)
	if action["_index"] != "vogo-logs-2026.12.06" || action["_id"] != "operation:1" || items[1]["title"] != "角色管理 - 保存" || items[1]["tenantId"] != "acme" {
		t.Fatalf("first action/document = %v / %v", items[0], items[1])
	}
}

// 批量写入返回 200 但有条目失败时整批算失败，按原进度重发（文档编号相同，不会重复）。
func TestElasticsearchTreatsItemErrorsAsFailure(t *testing.T) {
	server, _ := recordingServer(t, `{"errors":true,"items":[{"index":{"status":400,"error":{"type":"mapper_parsing_exception"}}}]}`)
	sender, err := NewSender(Config{Kind: Elasticsearch, Settings: Settings{URL: server.URL, Index: "vogo-logs"}})
	if err != nil {
		t.Fatal(err)
	}
	if err := sender.Send(context.Background(), sampleEvents()); err == nil || !strings.Contains(err.Error(), "mapper_parsing_exception") {
		t.Fatalf("err = %v, want the item error", err)
	}
}

// Splunk HEC：一批日志拼成连续的事件对象，带 index、sourcetype，时间用秒；令牌放在 Authorization: Splunk 头。
func TestSplunkSendsHECEvents(t *testing.T) {
	server, requests := recordingServer(t, `{"text":"Success","code":0}`)
	sender, err := NewSender(Config{Kind: Splunk, Settings: Settings{URL: server.URL + "/services/collector/event", Index: "main", SourceType: "vogo:log"}, Secret: "hec-token"})
	if err != nil {
		t.Fatal(err)
	}
	if err := sender.Send(context.Background(), sampleEvents()); err != nil {
		t.Fatal(err)
	}
	got := (*requests)[0]
	events := lines(strings.ReplaceAll(got.body, "}{", "}\n{"))
	if got.auth != "Splunk hec-token" || len(events) != 2 {
		t.Fatalf("request = %+v", got)
	}
	first := events[0]
	if first["index"] != "main" || first["sourcetype"] != "vogo:log" || first["time"] != float64(time.Date(2026, 12, 6, 10, 30, 0, 0, time.UTC).Unix()) || first["event"].(map[string]any)["id"] != "operation:1" {
		t.Fatalf("first event = %v", first)
	}
}

// Splunk 返回非 0 的 code 时算失败。
func TestSplunkTreatsErrorCodesAsFailure(t *testing.T) {
	server, _ := recordingServer(t, `{"text":"Invalid token","code":4}`)
	sender, _ := NewSender(Config{Kind: Splunk, Settings: Settings{URL: server.URL}, Secret: "bad"})
	if err := sender.Send(context.Background(), sampleEvents()); err == nil || !strings.Contains(err.Error(), "Invalid token") {
		t.Fatalf("err = %v", err)
	}
}

// 通用 HTTP：一批一次 POST，每行一条 JSON；可选的认证请求头原样带上。
func TestHTTPSendsNDJSONWithTheConfiguredHeader(t *testing.T) {
	server, requests := recordingServer(t, `ok`)
	sender, err := NewSender(Config{Kind: HTTP, Settings: Settings{URL: server.URL + "/ingest", HeaderName: "X-Log-Token"}, Secret: "s3cret"})
	if err != nil {
		t.Fatal(err)
	}
	if err := sender.Send(context.Background(), sampleEvents()); err != nil {
		t.Fatal(err)
	}
	got := (*requests)[0]
	if got.path != "/ingest" || got.header != "s3cret" || got.contentType != "application/x-ndjson" || len(lines(got.body)) != 2 {
		t.Fatalf("request = %+v", got)
	}
}

// 租户的外发目标只能连公网：内网和本机地址在连接前被拒绝，防止借外发探测平台内网。
func TestRestrictedTargetsCannotReachPrivateAddresses(t *testing.T) {
	server, requests := recordingServer(t, `ok`)
	sender, err := NewSender(Config{Kind: HTTP, Settings: Settings{URL: server.URL}, Restricted: true})
	if err != nil {
		t.Fatal(err)
	}
	if err := sender.Send(context.Background(), sampleEvents()); err == nil {
		t.Fatal("a tenant target must not reach a loopback address")
	}
	if len(*requests) != 0 {
		t.Fatal("no request may reach the private address")
	}
}

// 配置校验：缺地址、缺 topic、缺密钥、地址不是 http(s)、租户目标用明文 http 都在保存时拒绝。
func TestConfigValidation(t *testing.T) {
	cases := map[string]struct {
		config Config
		key    string
	}{
		"unknown kind":       {Config{Kind: "syslog"}, "logforward.kind_invalid"},
		"kafka without host": {Config{Kind: Kafka, Settings: Settings{Topic: "logs"}}, "logforward.brokers_required"},
		"kafka bad broker":   {Config{Kind: Kafka, Settings: Settings{Brokers: []string{"no-port"}, Topic: "logs"}}, "logforward.broker_invalid"},
		"kafka no topic":     {Config{Kind: Kafka, Settings: Settings{Brokers: []string{"kafka:9092"}}}, "logforward.topic_required"},
		"kafka sasl no user": {Config{Kind: Kafka, Settings: Settings{Brokers: []string{"kafka:9092"}, Topic: "logs", SASLMechanism: "PLAIN"}}, "logforward.username_required"},
		"bad sasl":           {Config{Kind: Kafka, Settings: Settings{Brokers: []string{"kafka:9092"}, Topic: "logs", SASLMechanism: "GSSAPI", Username: "u"}, Secret: "p"}, "logforward.sasl_invalid"},
		"es bad url":         {Config{Kind: Elasticsearch, Settings: Settings{URL: "ftp://es", Index: "logs"}}, "logforward.url_invalid"},
		"es no index":        {Config{Kind: Elasticsearch, Settings: Settings{URL: "http://es:9200"}}, "logforward.index_invalid"},
		"es apikey missing":  {Config{Kind: Elasticsearch, Settings: Settings{URL: "http://es:9200", Index: "logs", AuthMode: "apikey"}}, "logforward.secret_required"},
		"splunk no token":    {Config{Kind: Splunk, Settings: Settings{URL: "https://splunk:8088/services/collector/event"}}, "logforward.secret_required"},
		"http bad header":    {Config{Kind: HTTP, Settings: Settings{URL: "https://logs.example.com", HeaderName: "Bad Header"}, Secret: "x"}, "logforward.header_name_invalid"},
		"tenant plain http":  {Config{Kind: HTTP, Settings: Settings{URL: "http://logs.example.com"}, Restricted: true}, "logforward.https_required"},
	}
	for name, test := range cases {
		message, ok := inputerror.Message(test.config.Validate())
		if !ok || message.Key != test.key {
			t.Errorf("%s: err = %v, want %s", name, message, test.key)
		}
	}
	if err := (Config{Kind: Kafka, Settings: Settings{Brokers: []string{"kafka:9092"}, Topic: "logs", SASLMechanism: "SCRAM-SHA-512", Username: "u"}, Secret: "p"}).Validate(); err != nil {
		t.Fatalf("a complete Kafka config must pass: %v", err)
	}
}
