package member

import (
	"testing"

	"github.com/gogf/gf/v2/os/gtime"

	systemconfig "vogo/internal/service/system/config"
)

func TestAcceptMemberLegalConsentRequiresTheCurrentVersions(t *testing.T) {
	docs := systemconfig.LegalDocuments{
		UserAgreement: systemconfig.LegalDocument{Version: "2026-12-03T08:00:00Z"},
		PrivacyPolicy: systemconfig.LegalDocument{Version: "2026-12-01T00:00:00Z"},
	}
	now := gtime.Now()
	for _, tc := range []struct {
		name    string
		consent memberLegalConsent
		code    string
	}{
		{name: "not agreed", consent: memberLegalConsent{TermsVersion: docs.UserAgreement.Version, PrivacyVersion: docs.PrivacyPolicy.Version}, code: "member_auth.legal_consent_required"},
		{name: "missing privacy version", consent: memberLegalConsent{Agreed: true, TermsVersion: docs.UserAgreement.Version}, code: "member_auth.legal_consent_required"},
		{name: "outdated agreement", consent: memberLegalConsent{Agreed: true, TermsVersion: "2026-12-03T07:59:59Z", PrivacyVersion: docs.PrivacyPolicy.Version}, code: "member_auth.legal_version_outdated"},
		{name: "outdated policy", consent: memberLegalConsent{Agreed: true, TermsVersion: docs.UserAgreement.Version, PrivacyVersion: "2026-11-30T00:00:00Z"}, code: "member_auth.legal_version_outdated"},
	} {
		if got, err := acceptMemberLegalConsent(tc.consent, docs, now); !hasErrorKey(err, tc.code) || got != (memberLegalAcceptance{}) {
			t.Fatalf("%s: want %s without an acceptance, got %+v %v", tc.name, tc.code, got, err)
		}
	}
	got, err := acceptMemberLegalConsent(memberLegalConsent{Agreed: true, TermsVersion: docs.UserAgreement.Version, PrivacyVersion: docs.PrivacyPolicy.Version}, docs, now)
	if err != nil || got.TermsVersion != docs.UserAgreement.Version || got.PrivacyVersion != docs.PrivacyPolicy.Version || got.AcceptedAt != now {
		t.Fatalf("agreeing to the current documents must record both versions and the time, got %+v %v", got, err)
	}
}
