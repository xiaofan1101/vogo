package sms

import (
	"context"
	"encoding/hex"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"testing"
	"time"
	"vogo/internal/library/i18n"
	"vogo/internal/library/safelog"
)

// 阿里云 V3 签名对照官方文档「固定参数示例」：
// https://help.aliyun.com/zh/sdk/product-overview/v3-request-structure-and-signature
func TestACS3SignatureMatchesAliyunOfficialExample(t *testing.T) {
	request := acs3Request{
		Method: "POST",
		Host:   "ecs.cn-shanghai.aliyuncs.com",
		Path:   "/",
		Query: map[string]string{
			"ImageId":  "win2019_1809_x64_dtc_zh-cn_40G_alibase_20230811.vhd",
			"RegionId": "cn-shanghai",
		},
		Headers: map[string]string{
			"x-acs-action":          "RunInstances",
			"x-acs-version":         "2014-05-26",
			"x-acs-date":            "2023-10-26T10:22:32Z",
			"x-acs-signature-nonce": "3156853299f313e23d1673dc12e1703d",
		},
	}.withContentHash()

	canonical, signedHeaders := acs3CanonicalRequest(request)
	wantCanonical := "POST\n" +
		"/\n" +
		"ImageId=win2019_1809_x64_dtc_zh-cn_40G_alibase_20230811.vhd&RegionId=cn-shanghai\n" +
		"host:ecs.cn-shanghai.aliyuncs.com\n" +
		"x-acs-action:RunInstances\n" +
		"x-acs-content-sha256:e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855\n" +
		"x-acs-date:2023-10-26T10:22:32Z\n" +
		"x-acs-signature-nonce:3156853299f313e23d1673dc12e1703d\n" +
		"x-acs-version:2014-05-26\n" +
		"\n" +
		"host;x-acs-action;x-acs-content-sha256;x-acs-date;x-acs-signature-nonce;x-acs-version\n" +
		"e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855"
	if canonical != wantCanonical {
		t.Fatalf("canonical request = %q, want %q", canonical, wantCanonical)
	}
	if signedHeaders != "host;x-acs-action;x-acs-content-sha256;x-acs-date;x-acs-signature-nonce;x-acs-version" {
		t.Fatalf("signed headers = %q", signedHeaders)
	}
	if hashed := sha256Hex([]byte(canonical)); hashed != "7ea06492da5221eba5297e897ce16e55f964061054b7695beedaac1145b1e259" {
		t.Fatalf("hashed canonical request = %s", hashed)
	}
	want := "ACS3-HMAC-SHA256 Credential=YourAccessKeyId," +
		"SignedHeaders=host;x-acs-action;x-acs-content-sha256;x-acs-date;x-acs-signature-nonce;x-acs-version," +
		"Signature=06563a9e1b43f5dfe96b81484da74bceab24a1d853912eee15083a6f0f3283c0"
	if got := acs3Authorization("YourAccessKeyId", "YourAccessKeySecret", request); got != want {
		t.Fatalf("authorization = %q, want %q", got, want)
	}
}

// 规范查询串按 RFC 3986 编码：空格为 %20、星号为 %2A、波浪号不编码，中文按 UTF-8 字节编码；参数按名称升序。
func TestACS3CanonicalQueryEncodingAndOrder(t *testing.T) {
	got := acs3CanonicalQuery(map[string]string{"b": "a b*c~d", "A": "中/+", "a": ""})
	want := "A=%E4%B8%AD%2F%2B&a=&b=a%20b%2Ac~d"
	if got != want {
		t.Fatalf("canonical query = %q, want %q", got, want)
	}
}

const (
	aliyunTestAccessKeyID     = "LTAIfixtureAccessKey"
	aliyunTestAccessKeySecret = "fixture-aliyun-secret-never-sent"
)

func aliyunTestPrepared() Message {
	return Message{RequestID: "sys:notification:42:1", TemplateCode: "notice", ProviderTemplateID: "SMS_154950909",
		Signature: "Vogo", Content: "您好 张三，验证码 123456", Variables: map[string]string{"name": "张三", "code": "123456"},
		VariableOrder: []string{"name", "code"}}
}

// 阿里云请求：参数按官方 SendSms 示例放在查询串、请求体为空；签名覆盖实际发出的 host、查询串和 x-acs-* 请求头，
// 密钥本身不出现在请求里。
func TestAliyunSendSmsRequestIsSignedAsSent(t *testing.T) {
	var checked bool
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		checked = true
		if r.Method != http.MethodPost || r.URL.Path != "/" || r.ContentLength > 0 {
			t.Errorf("request = %s %s (body %d bytes), want POST / with an empty body", r.Method, r.URL.Path, r.ContentLength)
		}
		query := r.URL.Query()
		want := map[string]string{"PhoneNumbers": "8613800000000", "SignName": "Vogo", "TemplateCode": "SMS_154950909",
			"TemplateParam": `{"code":"123456","name":"张三"}`, "OutId": "sys:notification:42:1"}
		for key, value := range want {
			if query.Get(key) != value {
				t.Errorf("query %s = %q, want %q", key, query.Get(key), value)
			}
		}
		if len(query) != len(want) {
			t.Errorf("query has %d parameters, want %d", len(query), len(want))
		}
		params := map[string]string{}
		for key := range query {
			params[key] = query.Get(key)
		}
		if r.URL.RawQuery != acs3CanonicalQuery(params) {
			t.Errorf("sent query %q differs from the signed canonical query", r.URL.RawQuery)
		}
		headers := map[string]string{}
		for _, name := range []string{"x-acs-action", "x-acs-version", "x-acs-date", "x-acs-signature-nonce", "x-acs-content-sha256"} {
			headers[name] = r.Header.Get(name)
		}
		if headers["x-acs-action"] != "SendSms" || headers["x-acs-version"] != "2017-05-25" ||
			headers["x-acs-content-sha256"] != sha256Hex(nil) {
			t.Errorf("unexpected x-acs headers: %v", headers)
		}
		if _, err := time.Parse(acs3DateLayout, headers["x-acs-date"]); err != nil {
			t.Errorf("x-acs-date %q is not ISO 8601 UTC", headers["x-acs-date"])
		}
		if !regexp.MustCompile(`^[0-9a-f]{32}$`).MatchString(headers["x-acs-signature-nonce"]) {
			t.Errorf("nonce %q is not 32 hex characters", headers["x-acs-signature-nonce"])
		}
		expected := acs3Authorization(aliyunTestAccessKeyID, aliyunTestAccessKeySecret,
			acs3Request{Method: r.Method, Host: r.Host, Path: "/", Query: params, Headers: headers})
		if r.Header.Get("Authorization") != expected {
			t.Errorf("authorization = %q, want %q", r.Header.Get("Authorization"), expected)
		}
		if strings.Contains(r.URL.String()+strings.Join(r.Header.Values("Authorization"), ""), aliyunTestAccessKeySecret) {
			t.Error("access key secret was sent in the request")
		}
		_, _ = w.Write([]byte(`{"Code":"OK","Message":"OK","BizId":"9006197469364984400","RequestId":"F655A8D5-B967-440B-8683-DAD6FF8DE990"}`))
	}))
	defer server.Close()

	id, err := sendAliyunSMSRequest(context.Background(), server.Client(), server.URL+"/", aliyunTestAccessKeyID, aliyunTestAccessKeySecret,
		aliyunTestPrepared(), "+86 138-0000-0000")
	if err != nil || id != "9006197469364984400" || !checked {
		t.Fatalf("send = (%q, %v), handler called = %v", id, err, checked)
	}
}

// 结果判定与 HTTP 网关一致：只有 Code=OK 算成功；服务商明确的失败码记为失败并只记错误码；
// 5xx、无法解析的响应、服务端内部错误码、连接失败和超时记为结果未确认。
func TestAliyunSendSmsOutcomes(t *testing.T) {
	for _, test := range []struct {
		name      string
		status    int
		body      string
		unknown   bool
		wantError string
	}{
		{"business-limit", 200, `{"Code":"isv.BUSINESS_LIMIT_CONTROL","Message":"触发号码天级流控 13800000000","RequestId":"x"}`, false, "isv.BUSINESS_LIMIT_CONTROL"},
		{"bad-signature", 400, `{"Code":"SignatureDoesNotMatch","Message":"Specified signature does not match. StringToSign: secret"}`, false, "SignatureDoesNotMatch"},
		{"forbidden-without-json", 403, `forbidden`, false, "HTTP 403"},
		{"system-error", 200, `{"Code":"isp.SYSTEM_ERROR","Message":"system error"}`, true, "isp.SYSTEM_ERROR"},
		{"server-failure", 503, `{"Code":"ServiceUnavailable"}`, true, "HTTP 503"},
		{"malformed-ack", 200, `broken`, true, "无法解析"},
		{"missing-code", 200, `{"BizId":"1"}`, true, "无法解析"},
	} {
		t.Run(test.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				w.WriteHeader(test.status)
				_, _ = w.Write([]byte(test.body))
			}))
			defer server.Close()
			_, err := sendAliyunSMSRequest(context.Background(), server.Client(), server.URL+"/", aliyunTestAccessKeyID, aliyunTestAccessKeySecret,
				aliyunTestPrepared(), "13800000000")
			if err == nil {
				t.Fatal("failure reported as success")
			}
			if DeliveryOutcomeUnknown(err) != test.unknown {
				t.Fatalf("unknown = %v, want %v (%v)", DeliveryOutcomeUnknown(err), test.unknown, err)
			}
			public := renderedText(safelog.PublicMessage(err, 500), i18n.ZhCN)
			if !strings.Contains(public, test.wantError) {
				t.Fatalf("recorded error %q does not contain %q", public, test.wantError)
			}
			for _, leaked := range []string{"13800000000", "StringToSign", "流控", aliyunTestAccessKeySecret} {
				if strings.Contains(public, leaked) {
					t.Fatalf("recorded error %q leaks provider message text %q", public, leaked)
				}
			}
		})
	}

	t.Run("connection-lost", func(t *testing.T) {
		server := httptest.NewServer(http.NotFoundHandler())
		client := server.Client()
		baseURL := server.URL + "/"
		server.Close()
		if _, err := sendAliyunSMSRequest(context.Background(), client, baseURL, aliyunTestAccessKeyID, aliyunTestAccessKeySecret,
			aliyunTestPrepared(), "13800000000"); !DeliveryOutcomeUnknown(err) {
			t.Fatalf("connection failure = %v, want unknown outcome", err)
		}
	})
	t.Run("timeout", func(t *testing.T) {
		release := make(chan struct{})
		server := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { <-release }))
		defer server.Close()
		defer close(release)
		client := server.Client()
		client.Timeout = 50 * time.Millisecond
		if _, err := sendAliyunSMSRequest(context.Background(), client, server.URL+"/", aliyunTestAccessKeyID, aliyunTestAccessKeySecret,
			aliyunTestPrepared(), "13800000000"); !DeliveryOutcomeUnknown(err) {
			t.Fatalf("timeout = %v, want unknown outcome", err)
		}
	})
}

// 模板没有变量时不传 TemplateParam；签名用的随机数每次不同。
func TestAliyunSendSmsQueryOmitsEmptyTemplateParam(t *testing.T) {
	prepared := aliyunTestPrepared()
	prepared.Variables, prepared.VariableOrder = map[string]string{}, nil
	query, err := aliyunSendSmsQuery(prepared, "+85212345678")
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := query["TemplateParam"]; ok || query["PhoneNumbers"] != "85212345678" {
		t.Fatalf("query = %v", query)
	}
	first, _ := smsSignatureNonce()
	second, _ := smsSignatureNonce()
	if first == second || len(first) != 32 {
		t.Fatalf("nonces %q and %q must be distinct 32-character values", first, second)
	}
	if _, err := hex.DecodeString(first); err != nil {
		t.Fatalf("nonce %q is not hex", first)
	}
}
