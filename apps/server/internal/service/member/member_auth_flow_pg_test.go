package member

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gtime"

	"vogo/internal/dao"
	"vogo/internal/library/bizctx"
	"vogo/internal/library/memberoauth"
	"vogo/internal/library/pgmodel"
	"vogo/internal/model"
	"vogo/internal/model/do"
	"vogo/internal/model/entity"
	"vogo/internal/test/bizfixture"
	"vogo/utility/snowflake"
)

// memberTestOrigin 是开发模式下会员站点的来源：本机地址算平台租户（default），不用登记域名。
const memberTestOrigin = "http://localhost:5178"

// memberFlowFixture 是插进库里的一条授权流程和它用到的浏览器证明。
type memberFlowFixture struct {
	id                       int64
	state, browser, verifier string
	origin                   string
}

// insertMemberFlowTx 在 provider 所属租户插一条登录流程，私有状态按 private 加密；state、浏览器证明、完成凭证都现生成。
// status 决定流程停在哪一步；qrSessionID 不为 0 时是扫码登录里手机端的流程（in_app 场景），否则是网页场景。
func insertMemberFlowTx(ctx context.Context, tx gdb.TX, p memberResolvedProvider, status string, private memberFlowPrivate, qrSessionID int64) (memberFlowFixture, error) {
	fx := memberFlowFixture{id: snowflake.GenID(), origin: memberTestOrigin}
	if p.Row.TenantId != "default" {
		fx.origin = "https://" + bizctx.Host(ctx)
	}
	for _, value := range []*string{&fx.state, &fx.browser, &fx.verifier} {
		random, err := memberoauth.Random()
		if err != nil {
			return fx, err
		}
		*value = random
	}
	sealed, err := memberSeal(ctx, p.Row.TenantId, fx.id, "flow", private)
	if err != nil {
		return fx, err
	}
	scene := "web"
	if qrSessionID > 0 {
		scene = "in_app"
	}
	err = pgmodel.RequireOne(dao.TenantMemberOauthFlow.Ctx(ctx).TX(tx).Data(do.TenantMemberOauthFlow{Id: fx.id, TenantId: p.Row.TenantId, ProviderId: p.Row.Id,
		ConfigVersion: p.Row.Version, PlatformAppVersion: p.App.Version, StateHash: memberoauth.Hash(fx.state), BrowserHash: memberoauth.Hash(fx.browser),
		CompletionChallenge: memberoauth.Hash(fx.verifier), EntryHash: fmt.Sprint(fx.id), Purpose: "login", Scene: scene, QrSessionId: qrSessionID,
		Origin: fx.origin, Status: status, PrivateCipher: sealed, ExpiresAt: memberSafeExpiry(time.Now(), 300)}).Insert())
	return fx, err
}

// forgetMemberRoutes 在测试结束时删掉写进 Redis 的授权路由。
func forgetMemberRoutes(t *testing.T, kind string, proofs ...*string) {
	t.Cleanup(func() {
		for _, proof := range proofs {
			if *proof != "" {
				_, _ = g.Redis().Del(context.Background(), memberRouteKey(kind, *proof))
			}
		}
	})
}

func memberFlowRowTx(ctx context.Context, tx gdb.TX, id int64) (entity.TenantMemberOauthFlow, error) {
	var f entity.TenantMemberOauthFlow
	err := dao.TenantMemberOauthFlow.Ctx(ctx).TX(tx).Where(do.TenantMemberOauthFlow{TenantId: "default", Id: id}).Fields(memberFlowFields).Scan(&f)
	return f, err
}

// Apple 用表单 POST 回调，带不上 Lax Cookie：回调只把授权码加密存进流程、改成 callback_received，发一张一次性的 resume 票据，
// 浏览器顶层 GET 回来再继续。回调的应用编号对不上时不收这个授权码，同一个 state 也只能回调一次。
func TestAppleCallbackStoresCodeForResumePostgres(t *testing.T) {
	memberAuthTestEnvironment(t)
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		p, err := appleTestProviderTx(ctx, tx, fmt.Sprintf("TEAM%d", f.Actor), "com.example.primary")
		if err != nil {
			return err
		}
		other, err := appleTestProviderTx(ctx, tx, fmt.Sprintf("TEAM%d", f.Actor), "com.example.primary")
		if err != nil {
			return err
		}
		nonce, _ := memberoauth.Random()
		fx, err := insertMemberFlowTx(ctx, tx, p, "started", memberFlowPrivate{Nonce: nonce}, 0)
		if err != nil {
			return err
		}
		forgetMemberRoutes(t, "state", &fx.state)
		if err = memberPutRoute(ctx, "state", fx.state, "default", fx.id, 300); err != nil {
			return err
		}
		if _, err = NewMemberAuthService().AppleReceive(ctx, fx.state, "apple-code", other.Row.Id); !hasErrorKey(err, "member_auth.authorization_failed") {
			t.Fatalf("a callback for another Apple application was accepted: %v", err)
		}
		location, err := NewMemberAuthService().AppleReceive(ctx, fx.state, "apple-code", p.Row.Id)
		if err != nil {
			return err
		}
		resumeURL, err := url.Parse(location)
		if err != nil {
			return err
		}
		resume := resumeURL.Query().Get("ticket")
		forgetMemberRoutes(t, "resume", &resume)
		if !strings.HasPrefix(location, "https://login.member-test.invalid/api/v1/member/oauth/resume?") || resume == "" {
			t.Fatalf("Apple callback must continue on the login origin, got %s", location)
		}
		row, err := memberFlowRowTx(ctx, tx, fx.id)
		if err != nil {
			return err
		}
		var private memberFlowPrivate
		if err = memberOpen(ctx, "default", fx.id, "flow", row.PrivateCipher, &private); err != nil {
			return err
		}
		if row.Status != "callback_received" || row.ResultHash != memberoauth.Hash(resume) || private.Code != "apple-code" || private.Nonce != nonce {
			t.Fatalf("Apple callback state: status=%s code kept=%v nonce kept=%v", row.Status, private.Code == "apple-code", private.Nonce == nonce)
		}
		loc, err := memberGetRoute(ctx, "resume", resume)
		if err != nil || loc.ID != fx.id {
			t.Fatalf("resume ticket must lead back to the flow: %+v %v", loc, err)
		}
		if _, err = NewMemberAuthService().AppleReceive(ctx, fx.state, "replayed-code", p.Row.Id); !hasErrorKey(err, "member_auth.authorization_expired") {
			t.Fatalf("a replayed Apple callback was accepted: %v", err)
		}
		return nil
	})
}

// fakeGitHub 在测试期间顶替 GitHub：令牌接口发一个访问令牌，用户接口返回固定的数字编号，其他地址一律报错，测试不连外网。
// memberoauth 的客户端没有设 Transport，用的是 http.DefaultTransport，这里只在测试里替换它，测试结束恢复。
type fakeGitHub struct {
	mu         sync.Mutex
	tokenForms []url.Values
	userID     string
	rejectCode string
}

func installFakeGitHub(t *testing.T, userID string) *fakeGitHub {
	t.Helper()
	fake := &fakeGitHub{userID: userID}
	previous := http.DefaultTransport
	http.DefaultTransport = fake
	t.Cleanup(func() { http.DefaultTransport = previous })
	return fake
}

func (f *fakeGitHub) RoundTrip(r *http.Request) (*http.Response, error) {
	respond := func(status int, body string) (*http.Response, error) {
		return &http.Response{StatusCode: status, Body: io.NopCloser(strings.NewReader(body)), Header: http.Header{"Content-Type": {"application/json"}}, Request: r}, nil
	}
	switch r.Method + " " + r.URL.String() {
	case "POST https://github.com/login/oauth/access_token":
		if err := r.ParseForm(); err != nil {
			return nil, err
		}
		f.mu.Lock()
		f.tokenForms = append(f.tokenForms, r.PostForm)
		f.mu.Unlock()
		if f.rejectCode != "" && r.PostForm.Get("code") == f.rejectCode {
			return respond(http.StatusOK, `{"error":"bad_verification_code"}`)
		}
		return respond(http.StatusOK, `{"access_token":"fake-github-token","token_type":"bearer"}`)
	case "GET https://api.github.com/user":
		if r.Header.Get("Authorization") != "Bearer fake-github-token" {
			return respond(http.StatusUnauthorized, `{"message":"Bad credentials"}`)
		}
		return respond(http.StatusOK, `{"id":`+f.userID+`,"login":"octo-member","name":"Octo Member"}`)
	}
	return nil, fmt.Errorf("unexpected request to %s", r.URL.Redacted())
}

func (f *fakeGitHub) forms() []url.Values {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]url.Values(nil), f.tokenForms...)
}

// 第三方登录回调：凭 state 找到流程、核对浏览器，用授权码和流程里的 PKCE 向 GitHub 换到身份，把流程改成 verified、身份加密
// 存进流程，发一张一次性的结果票据带回会员站点。同一个回调重放时流程已不在 started，不会再次换取。
func TestGitHubCallbackExchangesCodeAndVerifiesFlowPostgres(t *testing.T) {
	memberAuthTestEnvironment(t)
	github := installFakeGitHub(t, "424242")
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, _ bizfixture.Fixture) error {
		p, err := memberAuthTestProvider(ctx, tx, "github")
		if err != nil {
			return err
		}
		pkce, _ := memberoauth.Random()
		nonce, _ := memberoauth.Random()
		fx, err := insertMemberFlowTx(ctx, tx, p, "started", memberFlowPrivate{Action: "", PKCE: pkce, Nonce: nonce}, 0)
		if err != nil {
			return err
		}
		ticket := ""
		forgetMemberRoutes(t, "state", &fx.state)
		forgetMemberRoutes(t, "result", &ticket)
		if err = memberPutRoute(ctx, "state", fx.state, "default", fx.id, 300); err != nil {
			return err
		}
		location, err := NewMemberAuthService().Callback(ctx, "github", p.Row.Id, fx.state, "github-code", fx.browser)
		if err != nil {
			return err
		}
		back, err := url.Parse(location)
		if err != nil {
			return err
		}
		ticket = back.Query().Get("ticket")
		if !strings.HasPrefix(location, memberTestOrigin+"/auth/member/callback?") || ticket == "" || back.Query().Get("flow") != fmt.Sprint(fx.id) {
			t.Fatalf("GitHub callback must return to the member site with a result ticket, got %s", location)
		}
		forms := github.forms()
		if len(forms) != 1 || forms[0].Get("code") != "github-code" || forms[0].Get("code_verifier") != pkce || forms[0].Get("client_id") != p.Config.ClientID || forms[0].Get("redirect_uri") != p.Config.CallbackURL {
			t.Fatalf("token exchange did not send this flow's code, PKCE verifier and client: %v", forms)
		}
		row, err := memberFlowRowTx(ctx, tx, fx.id)
		if err != nil {
			return err
		}
		var private memberFlowPrivate
		if err = memberOpen(ctx, "default", fx.id, "flow", row.PrivateCipher, &private); err != nil {
			return err
		}
		if row.Status != "verified" || row.ResultHash != memberoauth.Hash(ticket) || row.ResultExpiresAt == nil {
			t.Fatalf("exchanged flow: status=%s result ticket bound=%v", row.Status, row.ResultHash == memberoauth.Hash(ticket))
		}
		if private.Identity.Subject != "424242" || private.Identity.Nickname != "Octo Member" || private.PKCE != "" || private.Nonce != "" {
			t.Fatalf("verified flow must keep only the exchanged identity, got %+v", private)
		}
		if _, err = NewMemberAuthService().Callback(ctx, "github", p.Row.Id, fx.state, "github-code", fx.browser); !hasErrorKey(err, "member_auth.authorization_expired") {
			t.Fatalf("a replayed GitHub callback was accepted: %v", err)
		}
		if len(github.forms()) != 1 {
			t.Fatal("a replayed callback exchanged the code again")
		}
		return nil
	})
}

// 上游拒绝授权码后必须关闭流程并清空私有状态。即使换一枚可用授权码，旧 state 也不能再次换码。
func TestGitHubCallbackClosesFailedExchangePostgres(t *testing.T) {
	memberAuthTestEnvironment(t)
	github := installFakeGitHub(t, "424242")
	github.rejectCode = "rejected-code"
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, _ bizfixture.Fixture) error {
		p, err := memberAuthTestProvider(ctx, tx, "github")
		if err != nil {
			return err
		}
		pkce, err := memberoauth.Random()
		if err != nil {
			return err
		}
		fx, err := insertMemberFlowTx(ctx, tx, p, "started", memberFlowPrivate{PKCE: pkce}, 0)
		if err != nil {
			return err
		}
		forgetMemberRoutes(t, "state", &fx.state)
		if err = memberPutRoute(ctx, "state", fx.state, "default", fx.id, 300); err != nil {
			return err
		}
		svc := NewMemberAuthService()
		location, err := svc.Callback(ctx, "github", p.Row.Id, fx.state, github.rejectCode, fx.browser)
		if !hasErrorKey(err, "member_auth.authorization_failed") || location != "" || len(github.forms()) != 1 {
			t.Fatal("a rejected token exchange must fail without issuing a result ticket")
		}
		row, err := memberFlowRowTx(ctx, tx, fx.id)
		if err != nil {
			return err
		}
		if row.Status != "failed" || row.PrivateCipher != "" || row.ResultHash != "" || row.ResultExpiresAt != nil {
			t.Fatal("a failed exchange must close the flow and clear all private and result data")
		}
		location, err = svc.Callback(ctx, "github", p.Row.Id, fx.state, "valid-code", fx.browser)
		if !hasErrorKey(err, "member_auth.authorization_expired") || location != "" || len(github.forms()) != 1 {
			t.Fatal("a failed flow must never contact the provider a second time")
		}
		return nil
	})
}

// 扫码登录：手机换到身份并批准后，电脑凭自己的完成凭证取走登录结果。已绑定的身份直接登录：扫码会话改成 completed 并记下
// 消费时间，流程结束，发出会员会话；凭证不对时不消费，已完成的扫码会话不能再取一次。
func TestQRCompleteSignsInApprovedComputerOncePostgres(t *testing.T) {
	t.Run("active", func(t *testing.T) { testQRComplete(t, false) })
	t.Run("self-deleted with MFA", func(t *testing.T) { testQRComplete(t, true) })
}

func testQRComplete(t *testing.T, restore bool) {
	memberAuthTestEnvironment(t)
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		ctx = bizctx.WithValues(ctx, bizctx.Values{Host: "localhost:5178", ClientIP: fmt.Sprintf("qr-complete-%d", f.Actor)})
		p, err := memberAuthTestProvider(ctx, tx, "alipay")
		if err != nil {
			return err
		}
		m, err := memberCreatePasswordlessTx(ctx, tx, "default", "qr", "", memberLegalAcceptance{})
		if err != nil {
			return err
		}
		if _, err = memberAttachExternalTx(ctx, tx, "default", m, p, memberoauth.Identity{Subject: "qr-subject"}, gtime.Now()); err != nil {
			return err
		}
		var key []byte
		if restore {
			key, err = deleteMemberWithMfaTx(ctx, tx, m.Id)
			if err != nil {
				return err
			}
		}
		qrID := snowflake.GenID()
		computer, _ := memberoauth.Random()
		poll, _ := memberoauth.Random()
		if err = pgmodel.RequireOne(dao.TenantMemberQrSession.Ctx(ctx).TX(tx).Data(do.TenantMemberQrSession{Id: qrID, TenantId: "default", ProviderId: p.Row.Id,
			ConfigVersion: p.Row.Version, ScanTicketHash: fmt.Sprint(qrID), PollProofHash: memberoauth.Hash(poll), CompletionChallenge: memberoauth.Hash(computer),
			Origin: memberTestOrigin, DisplayCode: "123456", ExpiresAt: memberSafeExpiry(time.Now(), 120)}).Insert()); err != nil {
			return err
		}
		fx, err := insertMemberFlowTx(ctx, tx, p, "verified", memberFlowPrivate{Identity: memberoauth.Identity{Subject: "qr-subject"}}, qrID)
		if err != nil {
			return err
		}
		ticket, _ := memberoauth.Random()
		forgetMemberRoutes(t, "result", &ticket)
		if err = pgmodel.RequireOne(dao.TenantMemberOauthFlow.Ctx(ctx).TX(tx).Where(do.TenantMemberOauthFlow{TenantId: "default", Id: fx.id}).
			Data(do.TenantMemberOauthFlow{ResultHash: memberoauth.Hash(ticket), ResultExpiresAt: memberSafeExpiry(time.Now(), 60)}).Update()); err != nil {
			return err
		}
		if err = memberPutRoute(ctx, "result", ticket, "default", fx.id, 60); err != nil {
			return err
		}
		if _, err = NewMemberAuthService().QRConfirmation(ctx, ticket, fx.browser, fx.verifier, true); err != nil {
			return err
		}
		complete := model.MemberAuthCompleteInput{Verifier: computer, Origin: memberTestOrigin}
		wrong := complete
		wrong.Verifier = poll
		if _, err = NewMemberAuthService().QRComplete(ctx, qrID, wrong); !hasErrorKey(err, "member_auth.qr_already_used") {
			t.Fatalf("another computer's proof completed the QR login: %v", err)
		}
		result, err := NewMemberAuthService().QRComplete(ctx, qrID, complete)
		if err != nil {
			return err
		}
		if restore {
			result = completeRestoringMfa(t, ctx, tx, m.Id, result, key, 0)
		}
		if result.Status != "authenticated" || result.AccessToken == "" || result.MemberID != m.Id {
			t.Fatalf("approved QR login must sign the bound member in, got %+v", result)
		}
		auth := portalSessionFromToken(t, ctx, result.AccessToken)
		defer func() { _ = NewMemberAuthService().Logout(ctx, auth) }()
		qr, err := dao.TenantMemberQrSession.Ctx(ctx).TX(tx).Where(do.TenantMemberQrSession{TenantId: "default", Id: qrID}).Fields("status,consumed_at").One()
		if err != nil {
			return err
		}
		flow, err := memberFlowRowTx(ctx, tx, fx.id)
		if err != nil {
			return err
		}
		if qr["status"].String() != "completed" || qr["consumed_at"].IsNil() || flow.Status != "completed" {
			t.Fatalf("finished QR login: qr=%s consumed=%v flow=%s", qr["status"].String(), !qr["consumed_at"].IsNil(), flow.Status)
		}
		if _, err = NewMemberAuthService().QRComplete(ctx, qrID, complete); !hasErrorKey(err, "member_auth.qr_already_used") {
			t.Fatalf("a completed QR login was taken twice: %v", err)
		}
		return nil
	})
}
