package member

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"

	"vogo/internal/dao"
	"vogo/internal/library/bizctx"
	"vogo/internal/library/tenancy"
	"vogo/internal/model"
	"vogo/internal/model/do"
	"vogo/internal/model/entity"
	systemconfig "vogo/internal/service/system/config"
	"vogo/internal/test/pgtest"
	"vogo/utility/snowflake"
)

// agreedPortalRegisterInput 返回勾选了同意、并带上租户当前协议版本的注册输入，供只关心注册其他规则的测试使用。
func agreedPortalRegisterInput(t *testing.T, ctx context.Context, in model.MemberPortalRegisterInput) *model.MemberPortalRegisterInput {
	t.Helper()
	docs, err := systemconfig.New().LegalDocumentsForTenant(ctx, in.TenantId)
	if err != nil {
		t.Fatal(err)
	}
	in.Agreed, in.TermsVersion, in.PrivacyVersion = true, docs.UserAgreement.Version, docs.PrivacyPolicy.Version
	return &in
}

func portalMemberLegalRow(t *testing.T, ctx context.Context, tenantID, username string) (entity.TenantMember, bool) {
	t.Helper()
	var member entity.TenantMember
	err := tenancy.Service().WithTenantContext(ctx, tenantID, func(ctx context.Context, tx gdb.TX) error {
		row, err := dao.TenantMember.Ctx(ctx).TX(tx).Where(do.TenantMember{TenantId: tenantID, Username: username}).
			Fields("id,terms_version,privacy_version,legal_accepted_at").One()
		if err != nil || row.IsEmpty() {
			return err
		}
		return row.Struct(&member)
	})
	if err != nil {
		t.Fatal(err)
	}
	return member, member.Id != 0
}

// 会员注册必须同意租户当前生效的用户协议和隐私政策：没有同意或同意的是旧版本时拒绝且不创建会员，成功注册在会员记录里
// 写入两个版本和同意时间。租户修改协议后，打开页面时取得的旧版本不能再注册；已注册会员不需要重新同意，照常登录。
func TestPortalRegisterRequiresAndRecordsTheCurrentLegalVersionsPostgres(t *testing.T) {
	tenantID := pgtest.NewTenant(t)
	t.Cleanup(func() {
		for _, query := range []string{
			"DELETE FROM shared.tenant_member_login_log WHERE tenant_id=$1",
			"DELETE FROM shared.tenant_member WHERE tenant_id=$1",
			"DELETE FROM shared.sys_config_change WHERE tenant_id=$1",
			"DELETE FROM shared.sys_config WHERE tenant_id=$1",
		} {
			if _, err := g.DB().Exec(context.Background(), query, tenantID); err != nil {
				t.Errorf("cleanup: %v", err)
			}
		}
	})
	id := snowflake.GenID()
	ctx := bizctx.WithValues(context.Background(), bizctx.Values{TenantID: tenantID, UserID: id, ClientIP: fmt.Sprintf("198.18.%d.%d", id%250, id/250%250)})
	const password = "Legal-Consent-9274!"
	register := func(username string, agreed bool, terms, privacy string) error {
		return NewMemberService().PortalRegister(ctx, &model.MemberPortalRegisterInput{
			TenantId: tenantID, Username: username, Password: password, Agreed: agreed, TermsVersion: terms, PrivacyVersion: privacy,
		})
	}
	docs, err := systemconfig.New().LegalDocumentsForTenant(ctx, tenantID)
	if err != nil {
		t.Fatal(err)
	}
	terms, privacy := docs.UserAgreement.Version, docs.PrivacyPolicy.Version

	rejected := fmt.Sprintf("legal_rejected_%d", id)
	for _, tc := range []struct {
		name           string
		agreed         bool
		terms, privacy string
		code           string
	}{
		{name: "not agreed", terms: terms, privacy: privacy, code: "legal_consent_required"},
		{name: "missing privacy version", agreed: true, terms: terms, code: "legal_consent_required"},
		{name: "outdated agreement", agreed: true, terms: "2000-01-01T00:00:00Z", privacy: privacy, code: "legal_version_outdated"},
		{name: "outdated policy", agreed: true, terms: terms, privacy: "2000-01-01T00:00:00Z", code: "legal_version_outdated"},
	} {
		if err := register(rejected, tc.agreed, tc.terms, tc.privacy); !hasErrorKey(err, "member_auth."+tc.code) {
			t.Fatalf("%s: registration must be rejected with %s, got %v", tc.name, tc.code, err)
		}
	}
	if _, ok := portalMemberLegalRow(t, ctx, tenantID, rejected); ok {
		t.Fatal("a rejected registration created a member")
	}

	first := fmt.Sprintf("legal_first_%d", id)
	before := time.Now()
	if err = register(first, true, terms, privacy); err != nil {
		t.Fatal(err)
	}
	member, ok := portalMemberLegalRow(t, ctx, tenantID, first)
	if !ok || member.TermsVersion != terms || member.PrivacyVersion != privacy || member.LegalAcceptedAt == nil ||
		member.LegalAcceptedAt.Time.Before(before.Add(-time.Second)) || member.LegalAcceptedAt.Time.After(time.Now().Add(time.Second)) {
		t.Fatalf("a registration must record both agreed versions and the time, got %+v", member)
	}

	// 租户修改用户协议：用户协议换成新版本，隐私政策不变；旧版本的同意被拒绝。
	if err = systemconfig.New().UpdateSettings(ctx, model.ConfigUpdateInput{Values: map[string]string{systemconfig.LegalUserAgreementKey: "## 租户新用户协议"}}); err != nil {
		t.Fatal(err)
	}
	if docs, err = systemconfig.New().LegalDocumentsForTenant(ctx, tenantID); err != nil {
		t.Fatal(err)
	}
	if docs.UserAgreement.Version == terms || docs.PrivacyPolicy.Version != privacy {
		t.Fatalf("changing the tenant agreement must change only its version, got %+v", docs)
	}
	second := fmt.Sprintf("legal_second_%d", id)
	if err = register(second, true, terms, privacy); err == nil || !hasErrorKey(err, "member_auth.legal_version_outdated") {
		t.Fatalf("a registration that agreed to the old agreement must be rejected, got %v", err)
	}
	if err = register(second, true, docs.UserAgreement.Version, privacy); err != nil {
		t.Fatal(err)
	}
	if member, ok = portalMemberLegalRow(t, ctx, tenantID, second); !ok || member.TermsVersion != docs.UserAgreement.Version || member.PrivacyVersion != privacy {
		t.Fatalf("the new registration must record the new agreement version, got %+v", member)
	}

	// 已注册会员保留注册时同意的版本，协议修改后照常登录。
	if member, _ = portalMemberLegalRow(t, ctx, tenantID, first); member.TermsVersion != terms {
		t.Fatalf("an existing member's agreed version must not change, got %+v", member)
	}
	if _, err = NewMemberService().PortalLogin(ctx, &model.MemberPortalLoginInput{TenantId: tenantID, Username: first, Password: password}); err != nil {
		t.Fatalf("an existing member must log in without agreeing again: %v", err)
	}
}
