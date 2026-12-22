package sms

import (
	"context"
	"encoding/hex"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"
	"vogo/internal/library/i18n"
	"vogo/internal/library/safelog"
)

// 腾讯云签名方法 v3 对照官方文档示例（文档把 SecretKey 写成 32 个星号，示例结果就是用它算出的）：
// https://cloud.tencent.com/document/api/382/52072
func TestTC3SignatureMatchesTencentOfficialExample(t *testing.T) {
	const secretID = "AKID********************************"
	const secretKey = "********************************"
	request := tc3Request{
		Service:     "cvm",
		Host:        "cvm.tencentcloudapi.com",
		Action:      "DescribeInstances",
		ContentType: "application/json; charset=utf-8",
		// 请求体与文档逐字节一致：中文以 JSON 转义形式出现，反引号字符串不解释转义。
		Payload:   []byte(`{"Limit": 1, "Filters": [{"Values": ["\u672a\u547d\u540d"], "Name": "instance-name"}]}`),
		Timestamp: 1551113065,
	}

	canonical := tc3CanonicalRequest(request)
	wantCanonical := "POST\n" +
		"/\n" +
		"\n" +
		"content-type:application/json; charset=utf-8\n" +
		"host:cvm.tencentcloudapi.com\n" +
		"x-tc-action:describeinstances\n" +
		"\n" +
		"content-type;host;x-tc-action\n" +
		"35e9c5b0e3ae67532d3c9f17ead6c90222632e5b1ff7f6e89887f1398934f064"
	if canonical != wantCanonical {
		t.Fatalf("canonical request = %q, want %q", canonical, wantCanonical)
	}
	if hashed := sha256Hex([]byte(canonical)); hashed != "7019a55be8395899b900fb5564e4200d984910f34794a27cb3fb7d10ff6a1e84" {
		t.Fatalf("hashed canonical request = %s", hashed)
	}
	want := "TC3-HMAC-SHA256 Credential=" + secretID + "/2019-02-25/cvm/tc3_request, " +
		"SignedHeaders=content-type;host;x-tc-action, " +
		"Signature=10b1a37a7301a02ca19a647ad722d5e43b4b3cff309d421d85b46093f6ab6c4f"
	if got := tc3Authorization(secretID, secretKey, request); got != want {
		t.Fatalf("authorization = %q, want %q", got, want)
	}
}

// 派生密钥对照官方文档给出的 SecretDate、SecretService、SecretSigning；日期按 UTC 计算。
func TestTC3DerivedKeysMatchTencentOfficialExample(t *testing.T) {
	secretDate := hmacSHA256([]byte("TC3********************************"), "2019-02-25")
	secretService := hmacSHA256(secretDate, "cvm")
	secretSigning := hmacSHA256(secretService, "tc3_request")
	for name, pair := range map[string][2]string{
		"SecretDate":    {hex.EncodeToString(secretDate), "da98fb70dcf6b112dc21038d1eeeb3a95c74b4dcb12c1131f864f6066bd02be0"},
		"SecretService": {hex.EncodeToString(secretService), "8d70cbefb03939f929db64d32dc2ba89b1095620119fe3e050e2b18c5bd2752f"},
		"SecretSigning": {hex.EncodeToString(secretSigning), "b596b923aad85185e2d1f6659d2a062e0a86731226e021e61bfe06f7ed05f5af"},
	} {
		if pair[0] != pair[1] {
			t.Fatalf("%s = %s, want %s", name, pair[0], pair[1])
		}
	}
}

const tencentTestSecretKey = "fixture-tencent-secret-never-sent"

func tencentTestChannel() Config {
	return Config{Provider: "tencent", AccessKeyID: "AKIDfixtureSecretId",
		AccessKeySecret: tencentTestSecretKey, SdkAppID: "1400006666", Region: "ap-guangzhou"}
}

func tencentTestPrepared() Message {
	// 模板内容是“您好 {{name}}，验证码 {{code}}，{{name}} 请勿泄露”：TemplateParamSet 按首次出现的顺序为 name、code。
	return Message{RequestID: "sys:auth:7", TemplateCode: "login", ProviderTemplateID: "449739", Signature: "Vogo",
		Variables: map[string]string{"code": "123456", "name": "张三"}, VariableOrder: []string{"name", "code"}}
}

// 腾讯云请求：E.164 号码、SdkAppId、签名、模板 ID 和按模板变量顺序排列的参数；签名覆盖实际发出的
// content-type、host、x-tc-action 和请求体，密钥本身不出现在请求里。
func TestTencentSendSmsRequestIsSignedAsSent(t *testing.T) {
	var checked bool
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		checked = true
		body, _ := io.ReadAll(r.Body)
		var payload struct {
			PhoneNumberSet   []string
			SmsSdkAppId      string
			SignName         string
			TemplateId       string
			TemplateParamSet []string
			SessionContext   string
		}
		if err := json.Unmarshal(body, &payload); err != nil {
			t.Errorf("request body is not JSON: %v", err)
		}
		if strings.Join(payload.PhoneNumberSet, ",") != "+8613800000000" || payload.SmsSdkAppId != "1400006666" || payload.SignName != "Vogo" ||
			payload.TemplateId != "449739" || strings.Join(payload.TemplateParamSet, ",") != "张三,123456" || payload.SessionContext != "sys:auth:7" {
			t.Errorf("unexpected payload: %s", body)
		}
		if r.Method != http.MethodPost || r.URL.Path != "/" || r.Header.Get("Content-Type") != "application/json; charset=utf-8" ||
			r.Header.Get("X-TC-Action") != "SendSms" || r.Header.Get("X-TC-Version") != "2021-01-11" || r.Header.Get("X-TC-Region") != "ap-guangzhou" {
			t.Errorf("unexpected request line or headers: %s %s %v", r.Method, r.URL.Path, r.Header)
		}
		timestamp, err := strconv.ParseInt(r.Header.Get("X-TC-Timestamp"), 10, 64)
		if err != nil || time.Since(time.Unix(timestamp, 0)).Abs() > time.Minute {
			t.Errorf("X-TC-Timestamp %q is not the current time", r.Header.Get("X-TC-Timestamp"))
		}
		expected := tc3Authorization("AKIDfixtureSecretId", tencentTestSecretKey, tc3Request{Service: "sms", Host: r.Host,
			Action: r.Header.Get("X-TC-Action"), ContentType: r.Header.Get("Content-Type"), Payload: body, Timestamp: timestamp})
		if r.Header.Get("Authorization") != expected {
			t.Errorf("authorization = %q, want %q", r.Header.Get("Authorization"), expected)
		}
		if strings.Contains(string(body)+r.Header.Get("Authorization"), tencentTestSecretKey) {
			t.Error("secret key was sent in the request")
		}
		_, _ = w.Write([]byte(`{"Response":{"SendStatusSet":[{"SerialNo":"5000:1045710669157053657849499619","PhoneNumber":"+8613800000000",` +
			`"Fee":1,"SessionContext":"sys:auth:7","Code":"Ok","Message":"send success","IsoCode":"CN"}],"RequestId":"a0aabda6-cf91-4f3e-a81f-9198114a2279"}}`))
	}))
	defer server.Close()

	id, err := sendTencentSMSRequest(context.Background(), server.Client(), server.URL+"/", tencentTestChannel(), tencentTestPrepared(), "13800000000")
	if err != nil || id != "5000:1045710669157053657849499619" || !checked {
		t.Fatalf("send = (%q, %v), handler called = %v", id, err, checked)
	}
}

// 结果判定：只有 SendStatusSet[0].Code=Ok 算成功；明确的错误码记为失败并只记错误码；
// 5xx、无法解析的响应、超时类错误码、连接失败记为结果未确认。
func TestTencentSendSmsOutcomes(t *testing.T) {
	for _, test := range []struct {
		name      string
		status    int
		body      string
		unknown   bool
		wantError string
	}{
		{"daily-limit", 200, `{"Response":{"SendStatusSet":[{"SerialNo":"","PhoneNumber":"+8613800000000","Code":"LimitExceeded.PhoneNumberDailyLimit","Message":"号码 13800000000 超限"}],"RequestId":"x"}}`, false, "LimitExceeded.PhoneNumberDailyLimit"},
		{"auth-failure", 200, `{"Response":{"Error":{"Code":"AuthFailure.SignatureFailure","Message":"The provided credentials could not be validated"},"RequestId":"x"}}`, false, "AuthFailure.SignatureFailure"},
		{"param-mismatch", 200, `{"Response":{"Error":{"Code":"FailedOperation.TemplateParamSetNotMatchApprovedTemplate","Message":"模板参数个数不匹配"},"RequestId":"x"}}`, false, "FailedOperation.TemplateParamSetNotMatchApprovedTemplate"},
		{"provider-timeout", 200, `{"Response":{"Error":{"Code":"InternalError.Timeout","Message":"请求下发短信超时"},"RequestId":"x"}}`, true, "InternalError.Timeout"},
		{"status-timeout", 200, `{"Response":{"SendStatusSet":[{"Code":"InternalError.SendAndRecvFail","Message":"接口超时"}],"RequestId":"x"}}`, true, "InternalError.SendAndRecvFail"},
		{"server-failure", 502, `bad gateway`, true, "HTTP 502"},
		{"malformed-ack", 200, `broken`, true, "无法解析"},
		{"empty-status-set", 200, `{"Response":{"SendStatusSet":[],"RequestId":"x"}}`, true, "无法解析"},
	} {
		t.Run(test.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				w.WriteHeader(test.status)
				_, _ = w.Write([]byte(test.body))
			}))
			defer server.Close()
			_, err := sendTencentSMSRequest(context.Background(), server.Client(), server.URL+"/", tencentTestChannel(), tencentTestPrepared(), "+8613800000000")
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
			for _, leaked := range []string{"13800000000", "credentials", "模板参数", tencentTestSecretKey} {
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
		if _, err := sendTencentSMSRequest(context.Background(), client, baseURL, tencentTestChannel(), tencentTestPrepared(), "+8613800000000"); !DeliveryOutcomeUnknown(err) {
			t.Fatalf("connection failure = %v, want unknown outcome", err)
		}
	})
}

// 变量与模板内容对不上时不调用服务商，明确失败。
func TestTencentSendSmsPayloadRequiresEveryTemplateVariable(t *testing.T) {
	prepared := tencentTestPrepared()
	prepared.VariableOrder = []string{"name"}
	if _, err := tencentSendSmsPayload(prepared, "+8613800000000", "1400006666"); err == nil {
		t.Fatal("a variable missing from the template order was accepted")
	}
	prepared.VariableOrder = []string{"name", "other"}
	if _, err := tencentSendSmsPayload(prepared, "+8613800000000", "1400006666"); err == nil {
		t.Fatal("a template variable without a value was accepted")
	}
	prepared.Variables, prepared.VariableOrder, prepared.Signature = map[string]string{}, nil, ""
	payload, err := tencentSendSmsPayload(prepared, "+60123456789", "1400006666")
	if err != nil || strings.Contains(string(payload), "TemplateParamSet") || strings.Contains(string(payload), "SignName") {
		t.Fatalf("payload without variables or signature = %s, %v", payload, err)
	}
}
