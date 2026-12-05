package member

import (
	"context"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/os/gtime"

	systemconfig "vogo/internal/service/system/config"
)

// memberLegalConsent 是注册请求里会员的同意：是否勾选了同意《用户协议》《隐私政策》，以及页面展示协议时取得的两个版本。
type memberLegalConsent struct {
	Agreed         bool
	TermsVersion   string
	PrivacyVersion string
}

// memberLegalAcceptance 是会员注册时同意的协议版本和同意时间，与会员记录写在同一条插入语句里。
// 后台创建、导入的会员没有经过注册同意，三项都为空。
type memberLegalAcceptance struct {
	TermsVersion   string
	PrivacyVersion string
	AcceptedAt     *gtime.Time
}

func (c memberLegalConsent) given() bool {
	return c.Agreed && c.TermsVersion != "" && c.PrivacyVersion != ""
}

// acceptMemberLegalConsent 要求会员已勾选同意，且同意的是租户当前生效的两份协议。页面打开后协议被修改过时拒绝，
// 由会员刷新页面重新阅读后再注册；协议修改不影响已注册会员，登录不经过这里。
func acceptMemberLegalConsent(consent memberLegalConsent, docs systemconfig.LegalDocuments, now *gtime.Time) (memberLegalAcceptance, error) {
	if !consent.given() {
		return memberLegalAcceptance{}, memberAuthError("member_auth.legal_consent_required")
	}
	if consent.TermsVersion != docs.UserAgreement.Version || consent.PrivacyVersion != docs.PrivacyPolicy.Version {
		return memberLegalAcceptance{}, memberAuthError("member_auth.legal_version_outdated")
	}
	return memberLegalAcceptance{TermsVersion: consent.TermsVersion, PrivacyVersion: consent.PrivacyVersion, AcceptedAt: now}, nil
}

// memberLegalAcceptanceTx 在注册事务里校验同意。没有勾选同意时不读取协议。
func memberLegalAcceptanceTx(ctx context.Context, tx gdb.TX, tenant string, consent memberLegalConsent) (memberLegalAcceptance, error) {
	if !consent.given() {
		return memberLegalAcceptance{}, memberAuthError("member_auth.legal_consent_required")
	}
	docs, err := systemconfig.Config().LegalDocumentsForTenantTx(ctx, tx, tenant)
	if err != nil {
		return memberLegalAcceptance{}, err
	}
	return acceptMemberLegalConsent(consent, docs, gtime.Now())
}

// memberLegalAcceptanceFor 在独立的租户事务里校验同意，用于在密码哈希之前拒绝没有同意或同意了旧版本的注册。
func memberLegalAcceptanceFor(ctx context.Context, tenant string, consent memberLegalConsent) (memberLegalAcceptance, error) {
	if !consent.given() {
		return memberLegalAcceptance{}, memberAuthError("member_auth.legal_consent_required")
	}
	docs, err := systemconfig.Config().LegalDocumentsForTenant(ctx, tenant)
	if err != nil {
		return memberLegalAcceptance{}, err
	}
	return acceptMemberLegalConsent(consent, docs, gtime.Now())
}
