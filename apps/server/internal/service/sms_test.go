package service

import (
	"os"
	"strings"
	"testing"

	"github.com/gogf/gf/v2/encoding/gjson"

	"vogo/internal/model/entity"
)

func TestSmsTemplateVariablesAreStrictUniqueAndSorted(t *testing.T) {
	got := smsTemplateVariables("验证码 {{ code }}，用户 {{user.name}}，再次 {{code}}；忽略 {{ Bad }}")
	want := []string{"code", "user.name"}
	if len(got) != len(want) {
		t.Fatalf("variables=%v, want %v", got, want)
	}
	for index := range want {
		if got[index] != want[index] {
			t.Fatalf("variables=%v, want %v", got, want)
		}
	}
}

func TestSmsVariableReferencesUseRowLocks(t *testing.T) {
	source, err := os.ReadFile("sms.go")
	if err != nil {
		t.Fatal(err)
	}
	validator := serviceFunctionBody(t, string(source), "validateSmsTemplateVariablesTx")
	if !strings.Contains(validator, "LockUpdate()") {
		t.Fatal("template save must lock every referenced SMS variable")
	}
	variableDelete := serviceMethodBody(t, string(source), "VariableDelete")
	for _, expected := range []string{"LockUpdate()", "smsVariableReferencedTx"} {
		if !strings.Contains(variableDelete, expected) {
			t.Fatalf("SMS variable delete must lock the variable and parse dependent templates; missing %q", expected)
		}
	}
	variableSave := serviceMethodBody(t, string(source), "VariableSave")
	for _, expected := range []string{"LockUpdate()", "smsVariableReferencedTx"} {
		if !strings.Contains(variableSave, expected) {
			t.Fatalf("SMS variable rename/disable must lock and reject referenced variables; missing %q", expected)
		}
	}
}

func TestRenderSmsTemplateEnforcesExactVariableWhitelist(t *testing.T) {
	content, variables, err := renderSmsTemplate("你好 {{name}}，验证码 {{code}}", map[string]string{"name": "Alice", "code": "123456"})
	if err != nil || content != "你好 Alice，验证码 123456" || strings.Join(variables, ",") != "code,name" {
		t.Fatalf("render result=(%q,%v,%v)", content, variables, err)
	}
	if _, _, err = renderSmsTemplate("{{code}}", map[string]string{}); err == nil {
		t.Fatal("missing template variable must be rejected")
	}
	if _, _, err = renderSmsTemplate("{{code}}", map[string]string{"code": "1", "unused": "2"}); err == nil {
		t.Fatal("unused input variable must be rejected")
	}
	if _, _, err = renderSmsTemplate("{{code}}", map[string]string{"code": strings.Repeat("x", 513)}); err == nil {
		t.Fatal("oversized variable must be rejected")
	}
}

func TestSmsPhoneStorageUsesMaskedValueAndKeyedHash(t *testing.T) {
	phone := "+60 12-345 6789"
	masked := maskSMSPhone(phone)
	if masked != "+60*****6789" {
		t.Fatalf("masked phone=%q", masked)
	}
	if strings.Contains(masked, "12345") {
		t.Fatal("masked phone must not retain the full number")
	}
	first := hashSMSPhone([]byte("first-key"), phone)
	if first == hashSMSPhone([]byte("second-key"), phone) {
		t.Fatal("phone lookup hash must be keyed")
	}
	if first != hashSMSPhone([]byte("first-key"), "+60123456789") {
		t.Fatal("equivalent normalized phone values must have the same hash")
	}
}

func TestValidateSmsRequestID(t *testing.T) {
	for _, requestID := range []string{
		"0123456789abcdef",
		"550e8400-e29b-41d4-a716-446655440000",
		strings.Repeat("a", 64),
	} {
		if err := validateSmsRequestID(requestID); err != nil {
			t.Fatalf("request id %q should be valid: %v", requestID, err)
		}
	}
	for _, requestID := range []string{
		"",
		"short",
		"contains spaces 123",
		strings.Repeat("a", 65),
	} {
		if err := validateSmsRequestID(requestID); err == nil {
			t.Fatalf("request id %q should be rejected", requestID)
		}
	}
}

func TestSmsSendUsesTenantScopedIdempotencyAndConditionalFinalize(t *testing.T) {
	source, err := os.ReadFile("sms.go")
	if err != nil {
		t.Fatal(err)
	}
	send := serviceMethodBody(t, string(source), "sendForNotification")
	if !strings.Contains(serviceMethodBody(t, string(source), "Send"), "s.sendForNotification(ctx, input, nil)") {
		t.Fatal("standard SMS send must use the shared idempotency implementation")
	}
	for _, expected := range []string{
		"RequestId: requestID",
		"LockUpdate()",
		"prepared.SkipProvider",
		"smsSendPayloadMatches",
		`Status: "sending"`,
		"requireSingleSmsLogRow",
	} {
		if !strings.Contains(send, expected) {
			t.Fatalf("SMS send must enforce idempotent state transitions; missing %q", expected)
		}
	}
	if !strings.Contains(string(source), `Idempotency-Key", "sms-"+prepared.RequestID`) {
		t.Fatal("SMS provider request must use the stable caller request id as idempotency key")
	}
}

func TestSmsSendPayloadMatchRejectsIdempotencyKeyReuse(t *testing.T) {
	existing := &entity.SmsSendLog{
		TemplateId: 42,
		PhoneHash:  "phone-hash",
		Variables:  gjson.New(map[string]string{"code": "123456"}),
	}
	if !smsSendPayloadMatches(existing, 42, "phone-hash", map[string]string{"code": "123456"}) {
		t.Fatal("identical SMS payload must reuse the existing send log")
	}
	for _, test := range []struct {
		name       string
		templateID int64
		phoneHash  string
		variables  map[string]string
	}{
		{name: "template", templateID: 43, phoneHash: "phone-hash", variables: map[string]string{"code": "123456"}},
		{name: "phone", templateID: 42, phoneHash: "other-hash", variables: map[string]string{"code": "123456"}},
		{name: "variables", templateID: 42, phoneHash: "phone-hash", variables: map[string]string{"code": "654321"}},
	} {
		if smsSendPayloadMatches(existing, test.templateID, test.phoneHash, test.variables) {
			t.Fatalf("%s change must reject request id reuse", test.name)
		}
	}
}

func TestSmsDeliveryUnknownErrorClassification(t *testing.T) {
	uncertain := smsUnknownDelivery(assertiveSmsTestError("transport failed"))
	if !smsDeliveryOutcomeUnknown(uncertain) {
		t.Fatal("ambiguous provider result must be classified as unknown")
	}
	if smsDeliveryOutcomeUnknown(assertiveSmsTestError("configuration failed")) {
		t.Fatal("pre-flight provider failure must stay failed")
	}
}

type assertiveSmsTestError string

func (e assertiveSmsTestError) Error() string { return string(e) }
