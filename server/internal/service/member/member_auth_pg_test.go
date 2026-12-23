package member

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gtime"

	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/library/bizctx"
	"vogo/internal/library/inputerror"
	"vogo/internal/library/memberoauth"
	"vogo/internal/library/pgmodel"
	"vogo/internal/library/token"
	"vogo/internal/model"
	"vogo/internal/model/do"
	"vogo/internal/model/entity"
	notificationservice "vogo/internal/service/notification"
	smsservice "vogo/internal/service/sms"
	systemconfig "vogo/internal/service/system/config"
	systemsession "vogo/internal/service/system/session"
	"vogo/internal/test/bizfixture"
	"vogo/internal/test/pgtest"
	"vogo/utility/snowflake"
)

// memberAuthTestEnvironment 在平台系统配置里设好会员登录站点地址，测试结束后恢复。本机开发站点（localhost）在开发模式下
// 自动算平台租户，不用配置。它要写库，没开启 PostgreSQL 回归测试时先跳过。
func memberAuthTestEnvironment(t *testing.T) {
	t.Helper()
	pgtest.RequireDB(t)
	platformCtx := bizctx.WithValues(context.Background(), bizctx.Values{TenantID: consts.DefaultTenantId, UserID: snowflake.GenID()})
	save := func(in model.ConfigUpdateInput) {
		if err := systemconfig.New().UpdateSettings(platformCtx, in); err != nil {
			t.Fatalf("save member login origin: %v", err)
		}
	}
	save(model.ConfigUpdateInput{Values: map[string]string{systemconfig.MemberLoginOriginKey: "https://login.member-test.invalid"}})
	t.Cleanup(func() { save(model.ConfigUpdateInput{Reset: []string{systemconfig.MemberLoginOriginKey}}) })
}

// 还没填会员登录站点地址时，后台保存登录应用要告诉管理员去哪里填；会员登录看到的仍是「请联系商家」。
func TestMemberLoginOriginMessageDependsOnTheReaderPostgres(t *testing.T) {
	pgtest.RequireDB(t)
	ctx := context.Background()
	_, memberErr := memberLoginOrigin(ctx)
	if message, _ := inputerror.Message(memberErr); message.Key != "member_auth.login_origin_not_configured" {
		t.Fatalf("member message = %v", memberErr)
	}
	_, adminErr := memberCallbackURL(ctx, "github", 1)
	if message, _ := inputerror.Message(adminErr); message.Key != "member_auth.admin_login_origin_required" {
		t.Fatalf("admin message = %v", adminErr)
	}
}

func memberAuthTestProvider(ctx context.Context, tx gdb.TX, provider string) (memberResolvedProvider, error) {
	id := snowflake.GenID()
	cfg := memberoauth.Config{Provider: provider, ClientID: fmt.Sprintf("test-%d", id), ClientSecret: "test-private-secret", CallbackURL: fmt.Sprintf("https://login.member-test.invalid/api/v1/member/oauth/callback/%s/%d", provider, id)}
	cipher, err := memberSeal(ctx, "default", id, "provider", cfg)
	if err != nil {
		return memberResolvedProvider{}, err
	}
	err = pgmodel.RequireOne(dao.TenantMemberOauthProvider.Ctx(ctx).TX(tx).Data(do.TenantMemberOauthProvider{Id: id, TenantId: "default", Provider: provider, Mode: "custom", ClientId: cfg.ClientID, CredentialsCipher: cipher, IdentityNamespace: memberIdentityNamespace(cfg), Status: 1, Version: 1, SecurityVersion: 1, AllowRegistration: true, IsPrimary: false, MigrationUntil: memberSafeExpiry(time.Now(), 3600)}).Insert())
	if err != nil {
		return memberResolvedProvider{}, err
	}
	return memberProviderTx(ctx, tx, "default", id, true, false)
}

func TestMemberAuthDraftMigrationAndPublicConfigPostgres(t *testing.T) {
	memberAuthTestEnvironment(t)
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		old := model.MemberAuthConfigCreateInput{Provider: "github", Mode: "custom", Status: 1, ClientID: fmt.Sprintf("old-%d", f.Actor), ClientSecret: "must-not-leak", MigrationDays: 7}
		id, err := NewMemberAuthService().ConfigCreate(ctx, old, false)
		if err != nil {
			return err
		}
		draft := old
		draft.ClientID = fmt.Sprintf("draft-%d", f.Actor)
		draft.Status = 2
		next, err := NewMemberAuthService().ConfigCreate(ctx, draft, false)
		if err != nil {
			return err
		}
		p, err := memberProviderTx(ctx, tx, "default", id, true, false)
		if err != nil {
			return err
		}
		if !p.Row.IsPrimary {
			t.Fatal("saving a draft replaced the live provider")
		}
		updated := model.MemberAuthConfigUpdateInput{ID: next, MemberAuthConfigCreateInput: draft}
		updated.Version = 1
		updated.Status = 1
		if _, err = NewMemberAuthService().ConfigUpdate(ctx, updated, false); err != nil {
			return err
		}
		p, err = memberProviderTx(ctx, tx, "default", id, true, false)
		if err != nil {
			return err
		}
		if p.Row.IsPrimary || p.Row.AllowRegistration || p.Row.MigrationUntil == nil {
			t.Fatal("old application did not enter a login-only migration window")
		}
		items, err := NewMemberAuthService().ConfigList(ctx, false)
		if err != nil {
			return err
		}
		raw, _ := json.Marshal(items)
		if strings.Contains(string(raw), "must-not-leak") || strings.Contains(string(raw), "credentialsCipher") {
			t.Fatal("configuration secrets leaked")
		}
		updated.Version = 2
		updated.ClientID = "replacement-client"
		if _, err = NewMemberAuthService().ConfigUpdate(ctx, updated, false); err == nil {
			t.Fatal("changing the identity namespace was accepted")
		}
		if err = memberAuthPermission(bizctx.WithValues(ctx, bizctx.Values{TenantID: "another-tenant"}), "platform:member-oauth-app:manage", true); err == nil {
			t.Fatal("tenant gained platform application access")
		}
		return nil
	})
}

func TestMemberAuthRegistrationIsExplicitPasswordlessAndOneTimePostgres(t *testing.T) {
	memberAuthTestEnvironment(t)
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, _ bizfixture.Fixture) error {
		p, err := memberAuthTestProvider(ctx, tx, "github")
		if err != nil {
			return err
		}
		id := snowflake.GenID()
		sealed, err := memberSeal(ctx, "default", id, "flow", memberFlowPrivate{Identity: memberoauth.Identity{Subject: "stable-subject", Nickname: "member"}})
		if err != nil {
			return err
		}
		f := entity.TenantMemberOauthFlow{Id: id, TenantId: "default", ProviderId: p.Row.Id, ConfigVersion: 1, Status: "verified", Purpose: "login", Scene: "web", PrivateCipher: sealed, Origin: "https://tenant.invalid", ExpiresAt: memberSafeExpiry(time.Now(), 300)}
		if err = pgmodel.RequireOne(dao.TenantMemberOauthFlow.Ctx(ctx).TX(tx).Data(do.TenantMemberOauthFlow{Id: id, TenantId: "default", ProviderId: p.Row.Id, ConfigVersion: 1, Status: f.Status, Purpose: f.Purpose, Scene: f.Scene, PrivateCipher: sealed, Origin: f.Origin, StateHash: fmt.Sprint(id), CompletionChallenge: strings.Repeat("x", 43), EntryHash: fmt.Sprint(id), ExpiresAt: f.ExpiresAt}).Insert()); err != nil {
			return err
		}
		f, err = memberFlowTx(ctx, tx, "default", id, true)
		if err != nil {
			return err
		}
		out, err := NewMemberAuthService().completeExternalTx(ctx, tx, f, model.MemberAuthCompleteInput{})
		if err != nil {
			return err
		}
		if out.Result == nil || out.Result.Status != "registration_required" {
			t.Fatal("first login skipped confirmation")
		}
		f, err = memberFlowTx(ctx, tx, "default", id, true)
		if err != nil {
			return err
		}
		docs, err := systemconfig.New().LegalDocumentsForTenantTx(ctx, tx, "default")
		if err != nil {
			return err
		}
		current := model.MemberAuthCompleteInput{Confirm: true, TermsVersion: docs.UserAgreement.Version, PrivacyVersion: docs.PrivacyPolicy.Version}
		for code, in := range map[string]model.MemberAuthCompleteInput{
			"member_auth.legal_consent_required": {Confirm: true, TermsVersion: current.TermsVersion},
			"member_auth.legal_version_outdated": {Confirm: true, TermsVersion: current.TermsVersion, PrivacyVersion: "2000-01-01T00:00:00Z"},
		} {
			if _, err = NewMemberAuthService().completeExternalTx(ctx, tx, f, in); !hasErrorKey(err, code) {
				t.Fatalf("registration without the current agreement and policy was not rejected with %s: %v", code, err)
			}
		}
		out, err = NewMemberAuthService().completeExternalTx(ctx, tx, f, current)
		if err != nil {
			return err
		}
		row, err := dao.TenantMember.Ctx(ctx).TX(tx).Where(do.TenantMember{Id: out.Member.Id, TenantId: "default"}).Fields("password,local_login_enabled,terms_version,privacy_version,legal_accepted_at").One()
		if err != nil {
			return err
		}
		if row["local_login_enabled"].Bool() || !row["password"].IsNil() {
			t.Fatal("social registration created a usable password")
		}
		if row["terms_version"].String() != current.TermsVersion || row["privacy_version"].String() != current.PrivacyVersion || row["legal_accepted_at"].IsNil() {
			t.Fatal("social registration did not record the agreed versions and time")
		}
		f, err = memberFlowTx(ctx, tx, "default", id, true)
		if err != nil {
			return err
		}
		if _, err = NewMemberAuthService().completeExternalTx(ctx, tx, f, current); err == nil {
			t.Fatal("completed flow replay succeeded")
		}
		// 运行账号换到别的租户后看不到这条身份：经 shared 父表的查询受行级安全约束（分区不启用行级安全，运行账号只经
		// search_path 访问本租户的分区），不依赖 ORM 写的租户条件。
		if _, err = tx.ExecContext(ctx, "SET LOCAL ROLE vogo_app"); err != nil {
			return err
		}
		if _, err = tx.ExecContext(ctx, "SELECT set_config('app.tenant_id',$1,true)", "different-tenant"); err != nil {
			return err
		}
		count, err := tx.GetValue("SELECT count(*) FROM shared.tenant_member_identity WHERE id=?", out.Source.IdentityID)
		if err != nil {
			return err
		}
		if count.Int() != 0 {
			t.Fatal("RLS on the shared parent exposed another tenant identity")
		}
		if _, err = tx.ExecContext(ctx, "SET LOCAL ROLE NONE"); err != nil {
			return err
		}
		_, err = tx.ExecContext(ctx, "SELECT set_config('app.tenant_id','default',true)")
		return err
	})
}

func TestMemberSMSFailedAttemptsCommitAndReplayFailsPostgres(t *testing.T) {
	memberAuthTestEnvironment(t)
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		ctx = bizctx.WithValues(ctx, bizctx.Values{Host: "localhost:5178", ClientIP: fmt.Sprintf("sms-fixture-%d", f.Actor)})
		sms := defaultMemberSMSSettings()
		sms.Enabled, sms.AllowRegistration, sms.TemplateId, sms.ConfigVersion, sms.SecurityVersion = true, true, 1, 1, 1
		if err := saveMemberSMSConfigTx(ctx, tx, "default", sms); err != nil {
			return err
		}
		phoneHash, err := memberPhoneHash(ctx, "default", "+8613800001234")
		if err != nil {
			return err
		}
		keyVersion, err := memberPhoneKeyVersion(ctx)
		if err != nil {
			return err
		}
		verifier, _ := memberoauth.Random()
		id := snowflake.GenID()
		c := entity.TenantMemberSmsChallenge{Id: id, TenantId: "default", PhoneHash: phoneHash, KeyVersion: keyVersion, Purpose: "login", Generation: 1, ExpiresAt: memberSafeExpiry(time.Now(), 300)}
		cipher, err := memberSeal(ctx, "default", id, "sms-phone", memberSMSPrivate{Phone: "+8613800001234"})
		if err != nil {
			return err
		}
		codeMAC, err := memberSMSMAC(ctx, c, "123456")
		if err != nil {
			return err
		}
		if err = pgmodel.RequireOne(dao.TenantMemberSmsChallenge.Ctx(ctx).TX(tx).Data(do.TenantMemberSmsChallenge{Id: id, TenantId: "default", PhoneHash: c.PhoneHash, KeyVersion: c.KeyVersion, PhoneCipher: cipher, Purpose: "login", Generation: 1, CodeMac: codeMAC, BrowserChallenge: memberoauth.Hash(verifier), ConfigVersion: 1, RequestId: fmt.Sprint(id), SendLogId: 1, DeliveryStatus: "sent", ExpiresAt: c.ExpiresAt}).Insert()); err != nil {
			return err
		}
		for i := 1; i <= 5; i++ {
			if _, err = NewMemberAuthService().SMSVerify(ctx, model.MemberSMSVerifyInput{ChallengeID: id, Code: "000000", Verifier: verifier}); err == nil {
				t.Fatal("wrong OTP accepted")
			}
			r, readErr := memberSMSChallengeTx(ctx, tx, "default", id)
			if readErr != nil {
				return readErr
			}
			if r.Attempts != i {
				t.Fatalf("wrong-code counter rolled back: got %d want %d", r.Attempts, i)
			}
		}
		if _, err = NewMemberAuthService().SMSVerify(ctx, model.MemberSMSVerifyInput{ChallengeID: id, Code: "123456", Verifier: verifier}); err == nil {
			t.Fatal("locked OTP was reused")
		}
		row, err := memberSMSChallengeTx(ctx, tx, "default", id)
		if err != nil {
			return err
		}
		if row.CodeMac != "" || row.Status != "failed" {
			t.Fatal("failed OTP retained verification material")
		}
		return nil
	})
}

func TestMemberCredentialProofCannotBeReplayedAndDeletedIdentityCannotReturnPostgres(t *testing.T) {
	memberAuthTestEnvironment(t)
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, _ bizfixture.Fixture) error {
		p, err := memberAuthTestProvider(ctx, tx, "github")
		if err != nil {
			return err
		}
		m, err := memberCreatePasswordlessTx(ctx, tx, "default", "proof", "", memberLegalAcceptance{})
		if err != nil {
			return err
		}
		if err = pgmodel.RequireOne(dao.TenantMember.Ctx(ctx).TX(tx).Where(do.TenantMember{TenantId: "default", Id: m.Id}).Data(do.TenantMember{LocalLoginEnabled: true, Password: "existing-test-hash"}).Update()); err != nil {
			return err
		}
		version, err := systemsession.EnsureMemberSessionVersionTx(ctx, tx, "default", m.Id)
		if err != nil {
			return err
		}
		auth := model.MemberPortalAuthenticatedInput{TenantId: "default", MemberId: m.Id, Username: m.Username, SessionId: "test-session", SessionVersion: version}
		proof, err := memberIssueOperationTx(ctx, tx, auth, "bind", "password", 0, "")
		if err != nil {
			return err
		}
		if _, err = memberConsumeOperationTx(ctx, tx, auth, proof, "unbind"); err == nil {
			t.Fatal("operation proof accepted for another action")
		}
		if _, err = memberConsumeOperationTx(ctx, tx, auth, proof, "bind"); err != nil {
			return err
		}
		if _, err = memberConsumeOperationTx(ctx, tx, auth, proof, "bind"); err == nil {
			t.Fatal("operation proof replay accepted")
		}
		identity, err := memberAttachExternalTx(ctx, tx, "default", m, p, memberoauth.Identity{Subject: "subject-deleted"}, gtime.Now())
		if err != nil {
			return err
		}
		// 后台删除的会员：第三方账号仍绑在它上面，不能拿来注册新会员，也不能靠这个账号登录把删除撤销。
		if err = softDeleteMemberTx(ctx, tx, "default", m.Id, snowflake.GenID()); err != nil {
			return err
		}
		if bound, err := memberExternalIdentityTx(ctx, tx, "default", p, identity.Subject); err != nil || bound.MemberId != m.Id {
			t.Fatalf("deleted member identity must stay bound, got %d (%v)", bound.MemberId, err)
		}
		if _, _, err = memberLoginMemberTx(ctx, tx, "default", m.Id); err == nil {
			t.Fatal("deleted member identity still signs in")
		}
		return nil
	})
}

func TestMemberSMSSendIsIdempotentRedactedAndRegistersVerifiedPhonePostgres(t *testing.T) {
	memberAuthTestEnvironment(t)
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		ctx = bizctx.WithValues(ctx, bizctx.Values{Host: "localhost:5178", ClientIP: fmt.Sprintf("sms-send-%d", f.Actor)})
		if err := notificationservice.NewNotificationCenterService().UpdateChannel(ctx, model.NotificationChannelInput{Channel: "sms", Status: 1, Provider: "http", Endpoint: "https://sms.example.invalid/send", Token: "test-channel-token"}); err != nil {
			return err
		}
		templateID := snowflake.GenID()
		if err := pgmodel.RequireOne(dao.SmsTemplate.Ctx(ctx).TX(tx).Data(do.SmsTemplate{Id: templateID, TenantId: "default", Name: "OTP test", Code: fmt.Sprint(templateID), Content: "验证码 {{code}}", Status: 1}).Insert()); err != nil {
			return err
		}
		if err := NewMemberAuthService().SMSUpdate(ctx, model.MemberSMSConfig{Enabled: true, AllowRegistration: true, TemplateID: templateID, AllowedPrefixes: []string{"+86"}, HourLimit: 5, DayLimit: 10, TenantDayLimit: 100, CodeExpireMinutes: 5, MaxAttempts: 5, ResendIntervalSeconds: 60}); err != nil {
			return err
		}
		verifier, _ := memberoauth.Random()
		requestID, _ := memberoauth.Random()
		code := ""
		calls := 0
		send := func(_ context.Context, p smsservice.SmsPreparedSend, phone string, channel model.NotificationChannelInput, _ time.Duration) (string, error) {
			calls++
			code = p.Variables["code"]
			if len(code) != 6 || !strings.Contains(p.Content, code) || phone != "+8613800006789" || channel.Provider != "http" || channel.Endpoint != "https://sms.example.invalid/send" || channel.Token != "test-channel-token" {
				t.Fatal("SMS dispatch lost the rendered OTP or channel")
			}
			return "test-message", nil
		}
		input := model.MemberSMSSendInput{Phone: "+86 13800006789", Purpose: "login", RequestID: requestID, Challenge: memberoauth.Hash(verifier)}
		result, err := NewMemberAuthService().smsSend(ctx, input, send)
		if err != nil {
			return err
		}
		repeat, err := NewMemberAuthService().smsSend(ctx, input, send)
		if err != nil {
			return err
		}
		if repeat.ChallengeID != result.ChallengeID || calls != 1 {
			t.Fatal("idempotent retry sent another SMS")
		}
		challenge, err := memberSMSChallengeTx(ctx, tx, "default", result.ChallengeID)
		if err != nil {
			return err
		}
		log, err := dao.SmsSendLog.Ctx(ctx).TX(tx).Where(do.SmsSendLog{TenantId: "default", Id: challenge.SendLogId}).Fields("template_snapshot,variables,phone_masked,status").One()
		if err != nil {
			return err
		}
		raw, _ := json.Marshal(log.Map())
		if strings.Contains(string(raw), code) || strings.Contains(string(raw), "13800006789") {
			t.Fatal("OTP or full phone leaked into send logs")
		}
		verified, err := NewMemberAuthService().SMSVerify(ctx, model.MemberSMSVerifyInput{ChallengeID: challenge.Id, Verifier: verifier, Code: code})
		if err != nil {
			return err
		}
		if verified.Status != "registration_required" {
			t.Fatal("phone registration was not explicit")
		}
		if _, err = NewMemberAuthService().SMSVerify(ctx, model.MemberSMSVerifyInput{ChallengeID: challenge.Id, Verifier: verifier, Code: code}); err == nil {
			t.Fatal("valid code was accepted twice")
		}
		docs, err := systemconfig.New().LegalDocumentsForTenantTx(ctx, tx, "default")
		if err != nil {
			return err
		}
		smsRegister := model.MemberSMSConfirmInput{ChallengeID: challenge.Id, Grant: verified.Grant, Verifier: verifier, Confirm: true, TermsVersion: docs.UserAgreement.Version}
		if _, err = NewMemberAuthService().SMSRegister(ctx, smsRegister); err == nil || !hasErrorKey(err, "member_auth.legal_consent_required") {
			t.Fatalf("SMS registration without the privacy policy version was accepted: %v", err)
		}
		smsRegister.PrivacyVersion = docs.PrivacyPolicy.Version
		authenticated, err := NewMemberAuthService().SMSRegister(ctx, smsRegister)
		if err != nil {
			return err
		}
		if authenticated.AccessToken == "" {
			t.Fatal("verified phone could not issue a member session")
		}
		claims, err := token.ParseMemberAccessToken(ctx, authenticated.AccessToken)
		if err != nil {
			return err
		}
		auth := model.MemberPortalAuthenticatedInput{TenantId: claims.TenantId, MemberId: claims.MemberId, Username: claims.Username, SessionId: claims.SessionId, SessionVersion: claims.SessionVersion}
		if !NewMemberService().matchPortalMemberSession(ctx, "default", auth.MemberId, auth.SessionId, auth.SessionVersion) {
			t.Fatal("new SMS session was rejected")
		}
		return NewMemberAuthService().Logout(ctx, auth)
	})
}

func TestMemberAuthSourceDisableCannotReviveOldSessionsPostgres(t *testing.T) {
	memberAuthTestEnvironment(t)
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		appID, err := NewMemberAuthService().ConfigCreate(ctx, model.MemberAuthConfigCreateInput{Provider: "github", Name: "shared fixture", ClientID: fmt.Sprintf("shared-%d", f.Actor), ClientSecret: "fixture-secret", Status: 1}, true)
		if err != nil {
			return err
		}
		if err = NewMemberAuthService().GrantApp(ctx, appID, "default", true); err != nil {
			return err
		}
		id, err := NewMemberAuthService().ConfigCreate(ctx, model.MemberAuthConfigCreateInput{Provider: "github", Mode: "platform", PlatformAppID: appID, Status: 1, MigrationDays: 7}, false)
		if err != nil {
			return err
		}
		p, err := memberProviderTx(ctx, tx, "default", id, true, false)
		if err != nil {
			return err
		}
		m, err := memberCreatePasswordlessTx(ctx, tx, "default", "shared", "", memberLegalAcceptance{})
		if err != nil {
			return err
		}
		identity, err := memberAttachExternalTx(ctx, tx, "default", m, p, memberoauth.Identity{Subject: "shared-subject"}, gtime.Now())
		if err != nil {
			return err
		}
		source := memberSessionSource{Method: "social", AuthorizedAt: &identity.LastAuthenticatedAt.Time, IdentityID: identity.Id, IdentityVersion: 1, ProviderID: p.Row.Id, SourceVersion: p.Row.SecurityVersion, AppVersion: p.App.SecurityVersion}
		if err = validateMemberSourceTx(ctx, tx, "default", m.Id, source); err != nil {
			return err
		}
		if err = NewMemberAuthService().GrantApp(ctx, appID, "default", false); err != nil {
			return err
		}
		if err = NewMemberAuthService().GrantApp(ctx, appID, "default", true); err != nil {
			return err
		}
		if err = validateMemberSourceTx(ctx, tx, "default", m.Id, source); err == nil {
			t.Fatal("regrant resurrected a previously revoked session")
		}
		return nil
	})
}

// The race uses separate committed transactions; a rollback fixture would serialize
// both calls on one connection and could not prove the single-winner property.
func TestMemberAuthQRConcurrentConfirmationHasOneWinnerPostgres(t *testing.T) {
	memberAuthTestEnvironment(t)
	if os.Getenv("VOGO_RUN_DB_TESTS") != "1" {
		t.Skip("requires PostgreSQL")
	}
	ctx := bizctx.WithValues(context.Background(), bizctx.Values{TenantID: "default", Host: "localhost:5178", ClientIP: "qr-fixture"})
	dbName, err := g.DB().GetValue(ctx, "SELECT current_database()")
	if err != nil || !strings.HasPrefix(dbName.String(), "vogo_deleted_test_") {
		t.Fatal("requires dedicated test database")
	}
	var p memberResolvedProvider
	qrID := snowflake.GenID()
	browser, _ := memberoauth.Random()
	verifier, _ := memberoauth.Random()
	poll, _ := memberoauth.Random()
	tickets := []string{}
	flowIDs := []int64{}
	t.Cleanup(func() {
		err := withMemberAuthTenant(ctx, "default", func(ctx context.Context, tx gdb.TX) error {
			if len(flowIDs) > 0 {
				if _, e := dao.TenantMemberOauthFlow.Ctx(ctx).TX(tx).Where(do.TenantMemberOauthFlow{TenantId: "default"}).WhereIn("id", flowIDs).Delete(); e != nil {
					return e
				}
			}
			if _, e := dao.TenantMemberQrSession.Ctx(ctx).TX(tx).Where(do.TenantMemberQrSession{TenantId: "default", Id: qrID}).Delete(); e != nil {
				return e
			}
			if p.Row.Id > 0 {
				_, e := dao.TenantMemberOauthProvider.Ctx(ctx).TX(tx).Where(do.TenantMemberOauthProvider{TenantId: "default", Id: p.Row.Id}).Delete()
				return e
			}
			return nil
		})
		if err != nil {
			t.Error(err)
		}
		for _, ticket := range tickets {
			_, _ = g.Redis().Del(ctx, memberRouteKey("result", ticket))
		}
	})
	err = withMemberAuthTenant(ctx, "default", func(ctx context.Context, tx gdb.TX) error {
		var e error
		p, e = memberAuthTestProvider(ctx, tx, "alipay")
		if e != nil {
			return e
		}
		if e = pgmodel.RequireOne(dao.TenantMemberQrSession.Ctx(ctx).TX(tx).Data(do.TenantMemberQrSession{Id: qrID, TenantId: "default", ProviderId: p.Row.Id, ConfigVersion: 1, ScanTicketHash: fmt.Sprint(qrID), PollProofHash: memberoauth.Hash(poll), CompletionChallenge: memberoauth.Hash(verifier), Origin: "http://localhost:5178", DisplayCode: "123456", ExpiresAt: memberSafeExpiry(time.Now(), 120)}).Insert()); e != nil {
			return e
		}
		for i := 0; i < 2; i++ {
			id := snowflake.GenID()
			ticket, _ := memberoauth.Random()
			flowIDs = append(flowIDs, id)
			tickets = append(tickets, ticket)
			if e = pgmodel.RequireOne(dao.TenantMemberOauthFlow.Ctx(ctx).TX(tx).Data(do.TenantMemberOauthFlow{Id: id, TenantId: "default", ProviderId: p.Row.Id, ConfigVersion: 1, StateHash: fmt.Sprint(id), EntryHash: fmt.Sprint(id), CompletionChallenge: memberoauth.Hash(verifier), BrowserHash: memberoauth.Hash(browser), ResultHash: memberoauth.Hash(ticket), ResultExpiresAt: memberSafeExpiry(time.Now(), 60), Purpose: "login", Scene: "in_app", Origin: "http://localhost:5178", Status: "verified", PrivateCipher: "", QrSessionId: qrID, ExpiresAt: memberSafeExpiry(time.Now(), 120)}).Insert()); e != nil {
				return e
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	for i, ticket := range tickets {
		if err = memberPutRoute(ctx, "result", ticket, "default", flowIDs[i], 120); err != nil {
			t.Fatal(err)
		}
	}
	if _, err = NewMemberAuthService().QRConfirmation(ctx, tickets[0], browser, strings.Repeat("a", 43), true); err == nil {
		t.Fatal("wrong phone proof accepted")
	}
	var wg sync.WaitGroup
	results := make(chan error, 2)
	start := make(chan struct{})
	for _, ticket := range tickets {
		wg.Add(1)
		go func(ticket string) {
			defer wg.Done()
			<-start
			_, err := NewMemberAuthService().QRConfirmation(ctx, ticket, browser, verifier, true)
			results <- err
		}(ticket)
	}
	close(start)
	wg.Wait()
	close(results)
	success := 0
	for err := range results {
		if err == nil {
			success++
		}
	}
	if success != 1 {
		t.Fatalf("concurrent QR approval winners: %d", success)
	}
	if _, err = NewMemberAuthService().QRStatus(ctx, qrID, strings.Repeat("b", 43), false); err == nil {
		t.Fatal("wrong computer proof accepted")
	}
	if out, err := NewMemberAuthService().QRStatus(ctx, qrID, poll, false); err != nil || out.Status != "approved" {
		t.Fatal("approved state missing")
	}
	for _, ticket := range tickets {
		if _, err = NewMemberAuthService().QRConfirmation(ctx, ticket, browser, verifier, true); err == nil {
			t.Fatal("QR approval replay accepted")
		}
	}
}
func TestMemberAuthRevocationWatermarkRejectsInFlightAssertionsPostgres(t *testing.T) {
	memberAuthTestEnvironment(t)
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, _ bizfixture.Fixture) error {
		p, err := memberAuthTestProvider(ctx, tx, "alipay")
		if err != nil {
			return err
		}
		event := memberUpstreamEvent{ID: "signed-event", Subject: "subject", Kind: "consent-revoked", At: time.Now().Add(-time.Minute)}
		if err = memberStoreEventWatermarkTx(ctx, tx, "default", p.Config, event); err != nil {
			return err
		}
		flow := entity.TenantMemberOauthFlow{TenantId: "default", CreatedAt: gtime.New(event.At.Add(-time.Second))}
		if err = memberCheckEventWatermarkTx(ctx, tx, flow, p.Config, event.Subject); err == nil {
			t.Fatal("pre-revocation assertion accepted")
		}
		if err = memberCheckEventWatermarkTx(ctx, tx, flow, p.Config, "another-subject"); err != nil {
			return err
		}
		flow.CreatedAt = gtime.New(event.At.Add(2 * time.Second))
		if err = memberCheckEventWatermarkTx(ctx, tx, flow, p.Config, event.Subject); err != nil {
			return err
		}
		event.Kind = "account-deleted"
		if err = memberStoreEventWatermarkTx(ctx, tx, "default", p.Config, event); err != nil {
			return err
		}
		if err = memberCheckEventWatermarkTx(ctx, tx, flow, p.Config, event.Subject); err == nil {
			t.Fatal("deleted upstream account re-created")
		}
		return nil
	})
}

func TestMemberAuthAppleSharedReferenceAndRevocationWorkerPostgres(t *testing.T) {
	memberAuthTestEnvironment(t)
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		badID := snowflake.GenID()
		if err := pgmodel.RequireOne(dao.TenantMemberOauthRevokeTask.Ctx(ctx).TX(tx).Data(do.TenantMemberOauthRevokeTask{Id: badID, TenantId: "default", ProviderId: badID, IdempotencyKey: fmt.Sprint(badID), CredentialCipher: "invalid-fixture-cipher", Status: "pending", NextAttemptAt: gtime.New(time.Now().Add(-time.Hour))}).Insert()); err != nil {
			return err
		}
		if handled, err := NewMemberAuthService().processRevoke(ctx, "default", func(context.Context, memberoauth.Config, string) error {
			t.Fatal("invalid task reached upstream sender")
			return nil
		}); err != nil || !handled {
			return fmt.Errorf("quarantine invalid task: handled=%v error=%w", handled, err)
		}
		bad, err := dao.TenantMemberOauthRevokeTask.Ctx(ctx).TX(tx).Where(do.TenantMemberOauthRevokeTask{TenantId: "default", Id: badID}).Fields("status,last_error_code").One()
		if err != nil {
			return err
		}
		if bad["status"].String() != "failed" || bad["last_error_code"].String() != "credential_unavailable" {
			t.Fatal("invalid credentials not retained for operator review")
		}
		var identities []entity.TenantMemberIdentity
		var providers []memberResolvedProvider
		for i := 0; i < 2; i++ {
			p, err := memberAuthTestProvider(ctx, tx, "apple")
			if err != nil {
				return err
			}
			p.Config.TeamID = fmt.Sprint(f.Actor)
			p.Config.PrimaryAppID = "primary"
			m, err := memberCreatePasswordlessTx(ctx, tx, "default", "apple", "", memberLegalAcceptance{})
			if err != nil {
				return err
			}
			identity, err := memberAttachExternalTx(ctx, tx, "default", m, p, memberoauth.Identity{Subject: "shared-subject", RevokeToken: "fixture-token"}, gtime.Now())
			if err != nil {
				return err
			}
			identities = append(identities, identity)
			providers = append(providers, p)
		}
		if identities[0].UpstreamGrantId != identities[1].UpstreamGrantId {
			t.Fatal("primary app authorization not shared")
		}
		if err := memberRevokeIdentityTx(ctx, tx, "default", identities[0], providers[0], "unlinked"); err != nil {
			return err
		}
		count, err := dao.TenantMemberOauthRevokeTask.Ctx(ctx).TX(tx).Where(do.TenantMemberOauthRevokeTask{TenantId: "default", GrantId: identities[0].UpstreamGrantId}).Count()
		if err != nil {
			return err
		}
		if count != 0 {
			t.Fatal("revoked authorization still used by another member")
		}
		if err = memberRevokeIdentityTx(ctx, tx, "default", identities[1], providers[1], "unlinked"); err != nil {
			return err
		}
		calls := 0
		processed, err := NewMemberAuthService().processRevoke(ctx, "default", func(ctx context.Context, cfg memberoauth.Config, token string) error {
			calls++
			if token != "fixture-token" || cfg.ClientID != providers[1].Config.ClientID {
				t.Fatal("revocation token and client mismatched")
			}
			return nil
		})
		if err != nil {
			return err
		}
		if !processed || calls != 1 {
			t.Fatal("last reference did not trigger revocation")
		}
		processed, err = NewMemberAuthService().processRevoke(ctx, "default", func(context.Context, memberoauth.Config, string) error {
			t.Fatal("completed revocation retried")
			return nil
		})
		if err != nil {
			return err
		}
		if processed {
			t.Fatal("completed task claimed twice")
		}
		var grant entity.PlatformMemberOauthGrant
		if err = pgmodel.PublicTX(ctx, tx, dao.PlatformMemberOauthGrant).Where(do.PlatformMemberOauthGrant{Id: identities[0].UpstreamGrantId}).Fields("status,active_reference_count,credential_cipher,subject_hash").Scan(&grant); err != nil {
			return err
		}
		if grant.Status != "revoked" || grant.ActiveReferenceCount != 0 || grant.CredentialCipher != "" {
			t.Fatal("revocation did not clear shared token")
		}
		// 撤销完成后不再保留第三方账号的摘要：同一账号再次授权时建一条新的授权记录。
		if grant.SubjectHash != fmt.Sprintf("revoked:%d", identities[0].UpstreamGrantId) {
			t.Fatalf("revoked grant must drop the account hash, got %q", grant.SubjectHash)
		}
		return nil
	})
}

func TestMemberAuthHealthAndRetryAreTenantScopedPostgres(t *testing.T) {
	memberAuthTestEnvironment(t)
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, _ bizfixture.Fixture) error {
		p, err := memberAuthTestProvider(ctx, tx, "apple")
		if err != nil {
			return err
		}
		id := snowflake.GenID()
		if err = pgmodel.RequireOne(dao.TenantMemberOauthRevokeTask.Ctx(ctx).TX(tx).Data(do.TenantMemberOauthRevokeTask{Id: id, TenantId: "default", ProviderId: p.Row.Id, IdempotencyKey: fmt.Sprint(id), CredentialCipher: "fixture-cipher-not-output", Status: "failed", Attempts: 8}).Insert()); err != nil {
			return err
		}
		out, err := NewMemberAuthService().Health(ctx)
		if err != nil {
			return err
		}
		raw, _ := json.Marshal(out)
		if strings.Contains(string(raw), "fixture-cipher") {
			t.Fatal("health leaked credentials")
		}
		if len(out.FailedRevocations) == 0 {
			t.Fatal("failed task not visible")
		}
		if err = NewMemberAuthService().RetryRevoke(ctx, id); err != nil {
			return err
		}
		if err = NewMemberAuthService().RetryRevoke(ctx, id); err == nil {
			t.Fatal("retry bypassed task state")
		}
		if _, err = NewMemberAuthService().Health(bizctx.WithValues(context.Background(), bizctx.Values{TenantID: "default"})); err == nil {
			t.Fatal("anonymous health access")
		}
		return nil
	})
}
