package v1

import (
	"context"
	"reflect"
	"strings"
	"testing"

	"github.com/gogf/gf/v2/frame/g"
)

// Public auth contracts own every nested type. Internal field additions must
// not silently become API responses or generated OpenAPI properties.
func TestAuthResponseTypesBelongToAPI(t *testing.T) {
	roots := []any{AuthOptionsRes{}, AuthStartRes{}, AuthCompleteRes{}, AuthSecurityRes{}, SMSSendRes{}, SMSVerifyRes{}, QRRes{}, EmailCodeRes{}}
	seen := map[reflect.Type]bool{}
	var visit func(reflect.Type)
	visit = func(typ reflect.Type) {
		if seen[typ] {
			return
		}
		seen[typ] = true
		if typ.PkgPath() == "vogo/internal/model" {
			t.Errorf("internal model exposed: %s", typ)
		}
		switch typ.Kind() {
		case reflect.Pointer, reflect.Slice, reflect.Array:
			visit(typ.Elem())
		case reflect.Struct:
			for i := 0; i < typ.NumField(); i++ {
				visit(typ.Field(i).Type)
			}
		}
	}
	for _, root := range roots {
		visit(reflect.TypeOf(root))
	}
}

// 修复前这些凭证写成 length:43，GoFrame 把它读成「至少 43、至多 0 个字符」，任何取值都被拒绝；
// 现在写成 length:43,43，只接受 32 字节 base64url 编码后的 43 个字符，短信验证码同理只接受 6 位。
func TestAuthFixedLengthCredentialsAcceptExactLength(t *testing.T) {
	ctx := context.Background()
	token := strings.Repeat("a", 43)
	valid := map[string]any{
		"oauth start":  AuthStartReq{ProviderID: 1, Purpose: "login", Scene: "web", Challenge: token},
		"oauth entry":  AuthEntryReq{Ticket: token},
		"apple":        AuthAppleCallbackReq{AppRef: 1, State: token},
		"complete":     AuthCompleteReq{AuthCompleteBody: AuthCompleteBody{Ticket: token, Verifier: token}},
		"bind":         AuthBindReq{Verifier: token, Grant: token, NewGrant: token},
		"set password": AuthSetPasswordReq{Grant: token, Password: "password"},
		"sms send":     SMSSendReq{Phone: "+8613800000000", Purpose: "login", RequestID: strings.Repeat("r", 16), Challenge: token},
		"sms verify":   SMSVerifyReq{ChallengeID: 1, Code: "123456", Verifier: token},
		"qr start":     QRStartReq{ProviderID: 1, PollChallenge: token, CompletionChallenge: token},
		"qr approve":   QRApproveReq{Verifier: token, Ticket: token},
		"phone bind":   PhoneBindReq{PhoneChangeBody: PhoneChangeBody{Grant: token}},
		"email code":   EmailCodeReq{Grant: token, Email: "member@example.com"},
		"email change": EmailChangeReq{Grant: token, Email: "member@example.com", Code: "123456"},
		"email unbind": EmailUnbindReq{Grant: token},
		"delete":       AccountDeleteReq{Grant: token, Username: "member"},
	}
	for name, req := range valid {
		if err := g.Validator().Data(req).Run(ctx); err != nil {
			t.Errorf("%s with exact-length credentials rejected: %v", name, err)
		}
	}
	for name, req := range map[string]any{
		"short ticket":           AuthEntryReq{Ticket: token[:42]},
		"long ticket":            AuthEntryReq{Ticket: token + "a"},
		"short code":             SMSVerifyReq{ChallengeID: 1, Code: "12345", Verifier: token},
		"long code":              SMSVerifyReq{ChallengeID: 1, Code: "1234567", Verifier: token},
		"bad email":              EmailCodeReq{Grant: token, Email: "not-an-email"},
		"short email code":       EmailChangeReq{Grant: token, Email: "member@example.com", Code: "12345"},
		"no delete confirmation": AccountDeleteReq{Grant: token},
	} {
		if err := g.Validator().Data(req).Run(ctx); err == nil {
			t.Errorf("%s accepted", name)
		}
	}
}

// 官网会员注册、登录是匿名接口，每个字段都按 tenant_member 的列宽和密码上限拦截。
func TestPortalMemberRequestsBoundAnonymousInput(t *testing.T) {
	ctx := context.Background()
	valid := PortalMemberRegisterReq{
		TenantId: strings.Repeat("t", 32), Username: strings.Repeat("u", 100), Password: strings.Repeat("p", 128),
		Nickname: strings.Repeat("昵", 100),
		RealName: strings.Repeat("名", 100), Birthday: "2000-01-01",
	}
	if err := g.Validator().Data(valid).Run(ctx); err != nil {
		t.Fatalf("registration at every limit rejected: %v", err)
	}
	for name, mutate := range map[string]func(*PortalMemberRegisterReq){
		"tenant":   func(req *PortalMemberRegisterReq) { req.TenantId += "t" },
		"username": func(req *PortalMemberRegisterReq) { req.Username += "u" },
		"password": func(req *PortalMemberRegisterReq) { req.Password += "p" },
		"birthday": func(req *PortalMemberRegisterReq) { req.Birthday = "2000-01-011" },
	} {
		req := valid
		mutate(&req)
		if err := g.Validator().Data(req).Run(ctx); err == nil {
			t.Errorf("registration %s beyond its limit accepted", name)
		}
	}
	login := PortalMemberLoginReq{Username: "member", Password: strings.Repeat("p", 129)}
	if err := g.Validator().Data(login).Run(ctx); err == nil {
		t.Error("login password beyond 128 characters accepted")
	}
	if err := g.Validator().Data(NoticeReadReq{Ids: make([]int64, 101)}).Run(ctx); err == nil {
		t.Error("notice read with more than 100 ids accepted")
	}
}
