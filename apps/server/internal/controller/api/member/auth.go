package member

import (
	"context"
	"net/http"

	"github.com/gogf/gf/v2/net/ghttp"

	"vogo/api/api/member/v1"
	"vogo/internal/model"
	memberservice "vogo/internal/service/member"
)

const memberBrowserCookie = "__Host-vogo-member-browser"

func memberBoundary(ctx context.Context, central, write, authenticated bool) (context.Context, model.MemberPortalAuthenticatedInput, error) {
	var auth model.MemberPortalAuthenticatedInput
	r := ghttp.RequestFromCtx(ctx)
	r.Response.Header().Set("Cache-Control", "no-store")
	r.Response.Header().Set("Referrer-Policy", "no-referrer")
	r.Response.Header().Set("X-Content-Type-Options", "nosniff")
	if err := memberservice.MemberAuth().ValidateHTTPBoundary(ctx, memberOrigin(ctx), central, write); err != nil {
		return ctx, auth, err
	}
	if authenticated || r.GetHeader("Authorization") != "" {
		var err error
		ctx, auth, err = memberAuthInput(ctx)
		if err != nil {
			if !authenticated {
				return ctx, model.MemberPortalAuthenticatedInput{}, nil
			}
			return ctx, auth, err
		}
		if !central {
			err = memberservice.MemberAuth().ValidateMemberSite(ctx, auth.TenantId)
		}
		return ctx, auth, err
	}
	return ctx, auth, nil
}
func memberOrigin(ctx context.Context) string { return ghttp.RequestFromCtx(ctx).GetHeader("Origin") }
func memberBrowser(ctx context.Context) string {
	return ghttp.RequestFromCtx(ctx).Cookie.Get(memberBrowserCookie).String()
}
func memberSetBrowser(ctx context.Context, value string) {
	http.SetCookie(ghttp.RequestFromCtx(ctx).Response.Writer, &http.Cookie{Name: memberBrowserCookie, Value: value, Path: "/", Secure: true, HttpOnly: true, SameSite: http.SameSiteLaxMode, MaxAge: 300})
}
func memberRedirect(ctx context.Context, location string) {
	r := ghttp.RequestFromCtx(ctx)
	r.Response.Header().Set("Location", location)
	r.Response.WriteStatus(http.StatusSeeOther)
}
func (c *cMember) AuthOptions(ctx context.Context, req *v1.AuthOptionsReq) (*v1.AuthOptionsRes, error) {
	ctx, a, err := memberBoundary(ctx, false, false, false)
	if err != nil {
		return nil, err
	}
	_ = a

	return mapAuthOptions(memberservice.MemberAuth().Options(ctx))
}

func (c *cMember) AuthStart(ctx context.Context, req *v1.AuthStartReq) (*v1.AuthStartRes, error) {
	ctx, a, err := memberBoundary(ctx, false, true, false)
	if err != nil {
		return nil, err
	}
	_ = a

	return mapAuthStart(memberservice.MemberAuth().Start(ctx, model.MemberAuthStartInput{Auth: a, ProviderID: req.ProviderID, Purpose: req.Purpose, Action: req.Action, Scene: req.Scene, Challenge: req.Challenge, Origin: memberOrigin(ctx)}))
}

func (c *cMember) AuthComplete(ctx context.Context, req *v1.AuthCompleteReq) (*v1.AuthCompleteRes, error) {
	ctx, a, err := memberBoundary(ctx, false, true, false)
	if err != nil {
		return nil, err
	}
	_ = a

	return mapAuthResult(memberservice.MemberAuth().Complete(ctx, model.MemberAuthCompleteInput{Auth: a, Ticket: req.Ticket, Verifier: req.Verifier, Origin: memberOrigin(ctx), Confirm: req.Confirm, TermsVersion: req.TermsVersion, PrivacyVersion: req.PrivacyVersion}))
}

func (c *cMember) AuthRegister(ctx context.Context, req *v1.AuthRegisterReq) (*v1.AuthCompleteRes, error) {
	ctx, a, err := memberBoundary(ctx, false, true, false)
	if err != nil {
		return nil, err
	}
	_ = a

	return mapAuthResult(memberservice.MemberAuth().Complete(ctx, model.MemberAuthCompleteInput{Auth: a, Ticket: req.Ticket, Verifier: req.Verifier, Origin: memberOrigin(ctx), Confirm: req.Confirm, TermsVersion: req.TermsVersion, PrivacyVersion: req.PrivacyVersion}))
}

func (c *cMember) AuthSecurity(ctx context.Context, req *v1.AuthSecurityReq) (*v1.AuthSecurityRes, error) {
	ctx, a, err := memberBoundary(ctx, false, false, true)
	if err != nil {
		return nil, err
	}
	_ = a

	return mapAuthSecurity(memberservice.MemberAuth().Security(ctx, a))
}

func (c *cMember) AuthLogout(ctx context.Context, req *v1.AuthLogoutReq) (*v1.AuthEmptyRes, error) {
	ctx, a, err := memberBoundary(ctx, false, true, true)
	if err != nil {
		return nil, err
	}
	_ = a

	err = memberservice.MemberAuth().Logout(ctx, a)
	return &v1.AuthEmptyRes{}, err
}

func (c *cMember) AuthBind(ctx context.Context, req *v1.AuthBindReq) (*v1.AuthEmptyRes, error) {
	ctx, a, err := memberBoundary(ctx, false, true, true)
	if err != nil {
		return nil, err
	}
	_ = a

	err = memberservice.MemberAuth().Bind(ctx, model.MemberCredentialInput{Auth: a, Grant: req.Grant, NewGrant: req.NewGrant, Verifier: req.Verifier})
	return &v1.AuthEmptyRes{}, err
}

func (c *cMember) AuthUnbind(ctx context.Context, req *v1.AuthUnbindReq) (*v1.AuthEmptyRes, error) {
	ctx, a, err := memberBoundary(ctx, false, true, true)
	if err != nil {
		return nil, err
	}
	_ = a

	err = memberservice.MemberAuth().Unbind(ctx, model.MemberCredentialInput{Auth: a, Grant: req.Grant, IdentityID: req.IdentityID})
	return &v1.AuthEmptyRes{}, err
}

func (c *cMember) AuthSetPassword(ctx context.Context, req *v1.AuthSetPasswordReq) (*v1.AuthEmptyRes, error) {
	ctx, a, err := memberBoundary(ctx, false, true, true)
	if err != nil {
		return nil, err
	}
	_ = a

	err = memberservice.MemberAuth().SetPassword(ctx, model.MemberCredentialInput{Auth: a, Grant: req.Grant, NewPassword: req.Password})
	return &v1.AuthEmptyRes{}, err
}

func (c *cMember) SMSSend(ctx context.Context, req *v1.SMSSendReq) (*v1.SMSSendRes, error) {
	ctx, a, err := memberBoundary(ctx, false, true, false)
	if err != nil {
		return nil, err
	}
	_ = a

	return mapSMSSend(memberservice.MemberAuth().SMSSend(ctx, model.MemberSMSSendInput{Auth: a, Phone: req.Phone, Purpose: req.Purpose, Action: req.Action, RequestID: req.RequestID, Challenge: req.Challenge}))
}

func (c *cMember) SMSVerify(ctx context.Context, req *v1.SMSVerifyReq) (*v1.SMSVerifyRes, error) {
	ctx, a, err := memberBoundary(ctx, false, true, false)
	if err != nil {
		return nil, err
	}
	_ = a

	return mapAuthResult(memberservice.MemberAuth().SMSVerify(ctx, model.MemberSMSVerifyInput{Auth: a, ChallengeID: req.ChallengeID, Code: req.Code, Verifier: req.Verifier}))
}

func (c *cMember) SMSRegister(ctx context.Context, req *v1.SMSRegisterReq) (*v1.SMSRegisterRes, error) {
	ctx, a, err := memberBoundary(ctx, false, true, false)
	if err != nil {
		return nil, err
	}
	_ = a

	return mapAuthResult(memberservice.MemberAuth().SMSRegister(ctx, model.MemberSMSConfirmInput{Auth: a, ChallengeID: req.ChallengeID, Grant: req.Grant, Verifier: req.Verifier, Confirm: req.Confirm, TermsVersion: req.TermsVersion, PrivacyVersion: req.PrivacyVersion}))
}

func (c *cMember) PhoneBind(ctx context.Context, req *v1.PhoneBindReq) (*v1.AuthEmptyRes, error) {
	ctx, a, err := memberBoundary(ctx, false, true, true)
	if err != nil {
		return nil, err
	}
	_ = a

	err = memberservice.MemberAuth().PhoneChange(ctx, model.MemberCredentialInput{Auth: a, Grant: req.Grant, Action: "bind_phone", NewGrant: req.NewGrant, PhoneChallengeID: req.ChallengeID})
	return &v1.AuthEmptyRes{}, err
}

func (c *cMember) PhoneChange(ctx context.Context, req *v1.PhoneChangeReq) (*v1.AuthEmptyRes, error) {
	ctx, a, err := memberBoundary(ctx, false, true, true)
	if err != nil {
		return nil, err
	}
	_ = a

	err = memberservice.MemberAuth().PhoneChange(ctx, model.MemberCredentialInput{Auth: a, Grant: req.Grant, Action: "change_phone", NewGrant: req.NewGrant, PhoneChallengeID: req.ChallengeID})
	return &v1.AuthEmptyRes{}, err
}

func (c *cMember) PhoneUnbind(ctx context.Context, req *v1.PhoneUnbindReq) (*v1.AuthEmptyRes, error) {
	ctx, a, err := memberBoundary(ctx, false, true, true)
	if err != nil {
		return nil, err
	}
	_ = a

	err = memberservice.MemberAuth().PhoneChange(ctx, model.MemberCredentialInput{Auth: a, Grant: req.Grant, Action: "unbind_phone"})
	return &v1.AuthEmptyRes{}, err
}

func (c *cMember) EmailCode(ctx context.Context, req *v1.EmailCodeReq) (*v1.EmailCodeRes, error) {
	ctx, a, err := memberBoundary(ctx, false, true, true)
	if err != nil {
		return nil, err
	}
	out, err := memberservice.MemberAuth().SendEmailCode(ctx, model.MemberEmailCodeInput{Auth: a, Grant: req.Grant, Email: req.Email})
	if err != nil {
		return nil, err
	}
	return &v1.EmailCodeRes{RetryAfter: out.RetryAfter, ExpiresIn: out.ExpiresIn}, nil
}

func (c *cMember) EmailChange(ctx context.Context, req *v1.EmailChangeReq) (*v1.AuthEmptyRes, error) {
	ctx, a, err := memberBoundary(ctx, false, true, true)
	if err != nil {
		return nil, err
	}
	err = memberservice.MemberAuth().ChangeEmail(ctx, model.MemberEmailChangeInput{Auth: a, Grant: req.Grant, Email: req.Email, Code: req.Code})
	return &v1.AuthEmptyRes{}, err
}

func (c *cMember) EmailUnbind(ctx context.Context, req *v1.EmailUnbindReq) (*v1.AuthEmptyRes, error) {
	ctx, a, err := memberBoundary(ctx, false, true, true)
	if err != nil {
		return nil, err
	}
	err = memberservice.MemberAuth().UnbindEmail(ctx, model.MemberCredentialInput{Auth: a, Grant: req.Grant})
	return &v1.AuthEmptyRes{}, err
}

func (c *cMember) AccountDelete(ctx context.Context, req *v1.AccountDeleteReq) (*v1.AuthEmptyRes, error) {
	ctx, a, err := memberBoundary(ctx, false, true, true)
	if err != nil {
		return nil, err
	}
	err = memberservice.MemberAuth().DeleteAccount(ctx, model.MemberAccountDeleteInput{Auth: a, Grant: req.Grant, Username: req.Username})
	return &v1.AuthEmptyRes{}, err
}

func (c *cMember) QRStart(ctx context.Context, req *v1.QRStartReq) (*v1.QRRes, error) {
	ctx, a, err := memberBoundary(ctx, false, true, false)
	if err != nil {
		return nil, err
	}
	_ = a

	return mapQR(memberservice.MemberAuth().QRStart(ctx, model.MemberQRStartInput{ProviderID: req.ProviderID, PollChallenge: req.PollChallenge, CompletionChallenge: req.CompletionChallenge, Origin: memberOrigin(ctx), DeviceHint: req.DeviceHint}))
}

func (c *cMember) QRMobileStart(ctx context.Context, req *v1.QRMobileStartReq) (*v1.AuthStartRes, error) {
	ctx, a, err := memberBoundary(ctx, true, true, false)
	if err != nil {
		return nil, err
	}
	_ = a

	return mapAuthStart(memberservice.MemberAuth().QRMobileStart(ctx, req.Ticket, req.Challenge))
}

func (c *cMember) QRStatus(ctx context.Context, req *v1.QRStatusReq) (*v1.QRRes, error) {
	ctx, a, err := memberBoundary(ctx, false, false, false)
	if err != nil {
		return nil, err
	}
	_ = a

	return mapQR(memberservice.MemberAuth().QRStatus(ctx, req.ID, ghttp.RequestFromCtx(ctx).GetHeader("X-Member-QR-Proof"), false))
}

func (c *cMember) QRCancel(ctx context.Context, req *v1.QRCancelReq) (*v1.QRRes, error) {
	ctx, a, err := memberBoundary(ctx, false, true, false)
	if err != nil {
		return nil, err
	}
	_ = a

	return mapQR(memberservice.MemberAuth().QRStatus(ctx, req.ID, ghttp.RequestFromCtx(ctx).GetHeader("X-Member-QR-Proof"), true))
}

func (c *cMember) QRComplete(ctx context.Context, req *v1.QRCompleteReq) (*v1.AuthCompleteRes, error) {
	ctx, a, err := memberBoundary(ctx, false, true, false)
	if err != nil {
		return nil, err
	}
	_ = a

	return mapAuthResult(memberservice.MemberAuth().QRComplete(ctx, req.ID, model.MemberAuthCompleteInput{Ticket: req.Ticket, Verifier: req.Verifier, Origin: memberOrigin(ctx), Confirm: req.Confirm, TermsVersion: req.TermsVersion, PrivacyVersion: req.PrivacyVersion}))
}

func (c *cMember) QRRegister(ctx context.Context, req *v1.QRRegisterReq) (*v1.AuthCompleteRes, error) {
	ctx, a, err := memberBoundary(ctx, false, true, false)
	if err != nil {
		return nil, err
	}
	_ = a

	return mapAuthResult(memberservice.MemberAuth().QRComplete(ctx, req.ID, model.MemberAuthCompleteInput{Ticket: req.Ticket, Verifier: req.Verifier, Origin: memberOrigin(ctx), Confirm: req.Confirm, TermsVersion: req.TermsVersion, PrivacyVersion: req.PrivacyVersion}))
}

func (c *cMember) AuthReauth(ctx context.Context, req *v1.AuthReauthReq) (*v1.AuthGrantRes, error) {
	ctx, a, err := memberBoundary(ctx, false, true, true)
	if err != nil {
		return nil, err
	}
	grant, err := memberservice.MemberAuth().ReauthenticatePassword(ctx, model.MemberCredentialInput{Auth: a, Action: req.Action, Password: req.Password})
	return &v1.AuthGrantRes{Grant: grant}, err
}
func (c *cMember) AuthJSAPI(ctx context.Context, req *v1.AuthJSAPIReq) (*v1.AuthJSAPIRes, error) {
	if _, _, err := memberBoundary(ctx, true, true, false); err != nil {
		return nil, err
	}
	location, err := memberservice.MemberAuth().JSAPICode(ctx, req.Entry, req.Code, memberBrowser(ctx))
	return &v1.AuthJSAPIRes{URL: location}, err
}
