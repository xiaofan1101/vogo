package member

import (
	"bytes"
	"context"
	"embed"
	"html/template"
	"net/http"

	"github.com/gogf/gf/v2/net/ghttp"

	memberv1 "vogo/api/api/member/v1"
	"vogo/internal/consts"
	"vogo/internal/library/browsersession"
	"vogo/internal/library/inputerror"
	"vogo/internal/library/memberoauth"
	"vogo/internal/library/requestorigin"
	"vogo/internal/library/token"
	"vogo/internal/model"
	"vogo/utility/viewtime"
)

func (c *ControllerV1) memberBoundary(ctx context.Context, central, write, authenticated bool) (context.Context, model.MemberPortalAuthenticatedInput, error) {
	var auth model.MemberPortalAuthenticatedInput
	r := ghttp.RequestFromCtx(ctx)
	r.Response.Header().Set("Cache-Control", "no-store")
	r.Response.Header().Set("Referrer-Policy", "no-referrer")
	r.Response.Header().Set("X-Content-Type-Options", "nosniff")
	if err := c.memberAuthSvc.ValidateHTTPBoundary(ctx, memberOrigin(ctx), central, write); err != nil {
		return ctx, auth, err
	}
	if authenticated || (!central && browsersession.Member.Token(r.Request) != "") {
		var err error
		ctx, auth, err = c.memberAuthInput(ctx)
		if err != nil {
			if !authenticated {
				return ctx, model.MemberPortalAuthenticatedInput{}, nil
			}
			return ctx, auth, err
		}
		return ctx, auth, err
	}
	return ctx, auth, nil
}

// 会员密码入口和第三方入口遵循相同的站点边界。请求体租户只能与站点租户相同。
func (c *ControllerV1) credentialSite(ctx context.Context, tenant string, write bool) error {
	if err := c.memberAuthSvc.ValidateHTTPBoundary(ctx, memberOrigin(ctx), false, write); err != nil {
		return err
	}
	if tenant != "" {
		return c.memberAuthSvc.ValidateMemberSite(ctx, tenant)
	}
	return nil
}

func memberOrigin(ctx context.Context) string { return ghttp.RequestFromCtx(ctx).GetHeader("Origin") }

func memberBrowser(ctx context.Context) string {
	r := ghttp.RequestFromCtx(ctx)
	return r.Cookie.Get(browsersession.Member.CookieName(r.Request, "browser")).String()
}

func memberSetBrowser(ctx context.Context, value string) {
	r := ghttp.RequestFromCtx(ctx)
	http.SetCookie(r.Response.Writer, &http.Cookie{Name: browsersession.Member.CookieName(r.Request, "browser"), Value: value, Path: "/", Secure: !requestorigin.LocalHTTP(r.Request), HttpOnly: true, SameSite: http.SameSiteLaxMode, MaxAge: 300})
}

func memberRedirect(ctx context.Context, location string) {
	r := ghttp.RequestFromCtx(ctx)
	r.Response.Header().Set("Location", location)
	r.Response.WriteStatus(http.StatusSeeOther)
}

func mapAuthOptions(out *model.MemberAuthOptions, err error) (*memberv1.AuthOptionsRes, error) {
	if err != nil || out == nil {
		return nil, err
	}
	res := &memberv1.AuthOptionsRes{
		SMS:             out.SMS,
		SMSRegistration: out.SMSRegistration,
		AllowedPrefixes: out.AllowedPrefixes,
	}
	if out.Providers != nil {
		res.Providers = make([]memberv1.AuthProvider, 0, len(out.Providers))
		for _, item := range out.Providers {
			res.Providers = append(res.Providers, memberv1.AuthProvider{
				ID:                item.ID,
				Provider:          item.Provider,
				Mode:              item.Mode,
				Scenes:            item.Scenes,
				AllowRegistration: item.AllowRegistration,
				MigrationUntil:    item.MigrationUntil,
			})
		}
	}
	return res, nil
}

func mapAuthStart(out *model.MemberAuthStartOutput, err error) (*memberv1.AuthStartRes, error) {
	if err != nil || out == nil {
		return nil, err
	}
	res := &memberv1.AuthStartRes{
		EntryURL:  out.EntryURL,
		FlowID:    out.FlowID,
		ExpiresIn: out.ExpiresIn,
	}
	return res, nil
}

// completeAuth 只在完整登录成功后签发 Cookie。预验证票据、注册确认和操作许可不建立会话。
func completeAuth(ctx context.Context, out *model.MemberAuthResult, err error) (*memberv1.AuthCompleteRes, error) {
	if err == nil && out != nil && out.Status == "authenticated" {
		if err = browsersession.Member.Issue(ctx, out.AccessToken); err != nil {
			return nil, err
		}
	}
	return mapAuthResult(out, err)
}

func mapAuthResult(out *model.MemberAuthResult, err error) (*memberv1.AuthCompleteRes, error) {
	if err != nil || out == nil {
		return nil, err
	}
	res := &memberv1.AuthCompleteRes{
		Status:    out.Status,
		TenantID:  out.TenantID,
		MemberID:  out.MemberID,
		Username:  out.Username,
		Nickname:  out.Nickname,
		Grant:     out.Grant,
		FlowID:    out.FlowID,
		Restored:  out.Restored,
		MfaTicket: out.MfaTicket,
	}
	return res, nil
}

func mapAuthSecurity(out *model.MemberSecurityInfo, err error) (*memberv1.AuthSecurityRes, error) {
	if err != nil || out == nil {
		return nil, err
	}
	res := &memberv1.AuthSecurityRes{
		HasLocalPassword: out.HasLocalPassword,
		PhoneID:          out.PhoneID,
		Phone:            out.Phone,
	}
	if out.Identities != nil {
		res.Identities = make([]memberv1.AuthIdentity, 0, len(out.Identities))
		for _, item := range out.Identities {
			res.Identities = append(res.Identities, memberv1.AuthIdentity{
				ID:         item.ID,
				Provider:   item.Provider,
				Name:       item.Name,
				Status:     item.Status,
				ProviderID: item.ProviderID,
				Available:  item.Available,
			})
		}
	}
	return res, nil
}

func mapSMSSend(out *model.MemberSMSSendOutput, err error) (*memberv1.SMSSendRes, error) {
	if err != nil || out == nil {
		return nil, err
	}
	res := &memberv1.SMSSendRes{
		ChallengeID:    out.ChallengeID,
		DeliveryStatus: out.DeliveryStatus,
		RetryAfter:     out.RetryAfter,
		ExpiresIn:      out.ExpiresIn,
	}
	return res, nil
}

func mapQR(out *model.MemberQROutput, err error) (*memberv1.QRRes, error) {
	if err != nil || out == nil {
		return nil, err
	}
	res := &memberv1.QRRes{
		ID:          out.ID,
		ScanURL:     out.ScanURL,
		DisplayCode: out.DisplayCode,
		Status:      out.Status,
		Origin:      out.Origin,
		DeviceHint:  out.DeviceHint,
		ExpiresIn:   out.ExpiresIn,
	}
	return res, nil
}

//go:embed pages/*.html
var memberPages embed.FS

var memberPage = template.Must(template.ParseFS(memberPages, "pages/auth.html"))

type memberPageData struct{ Mode, Ticket, AppID, Origin, Device, DisplayCode, Nonce, Message string }

func memberRender(ctx context.Context, data memberPageData) {
	r := ghttp.RequestFromCtx(ctx)
	nonce, err := memberoauth.Random()
	if err != nil {
		r.Response.WriteStatus(http.StatusServiceUnavailable)
		return
	}
	data.Nonce = nonce
	var buffer bytes.Buffer
	if err = memberPage.Execute(&buffer, data); err != nil {
		r.Response.WriteStatus(http.StatusServiceUnavailable)
		return
	}
	r.Response.Header().Set("Content-Security-Policy", "default-src 'none'; base-uri 'none'; frame-ancestors 'none'; form-action 'self'; connect-src 'self'; script-src 'nonce-"+nonce+"' https://gw.alipayobjects.com; style-src 'nonce-"+nonce+"'")
	r.Response.Header().Set("Content-Type", "text/html; charset=utf-8")
	r.Response.Header().Set("Cache-Control", "no-store")
	r.Response.Header().Set("Referrer-Policy", "no-referrer")
	r.Response.Write(buffer.String())
}

func memberPageError(ctx context.Context, err error) bool {
	if err == nil {
		return false
	}
	memberRender(ctx, memberPageData{Mode: "error", Message: "授权未完成或已过期，请回到原网站重新发起登录。 / Authorization could not be completed. Return to the original site and try again."})
	return true
}

func (c *ControllerV1) memberAuthInput(ctx context.Context) (context.Context, model.MemberPortalAuthenticatedInput, error) {
	r := ghttp.RequestFromCtx(ctx)
	if r == nil {
		return ctx, model.MemberPortalAuthenticatedInput{}, memberAuthError()
	}
	claims, err := token.ParseMemberAccessToken(ctx, browsersession.Member.Token(r.Request))
	if err != nil {
		return ctx, model.MemberPortalAuthenticatedInput{}, memberAuthError()
	}
	// 即使复用会话的网站域名被重新分配，也不能访问旧站点的账号。
	if err := c.memberAuthSvc.ValidateMemberSite(ctx, claims.TenantId); err != nil {
		return ctx, model.MemberPortalAuthenticatedInput{}, err
	}
	auth := model.MemberPortalAuthenticatedInput{TenantId: claims.TenantId, MemberId: claims.MemberId, Username: claims.Username,
		SessionId: claims.SessionId, SessionVersion: claims.SessionVersion}
	ctx, auth.MustChangePassword, auth.MfaSetupRequired, err = c.memberSvc.AccessRequirements(ctx, auth, r.URL.Path)
	return ctx, auth, err
}

func memberAuthError() error {
	return inputerror.New(consts.CodeNotLoggedIn, "auth.not_logged_in")
}

func mapPortalMemberRegisterInput(req *memberv1.PortalMemberRegisterReq, host string) *model.MemberPortalRegisterInput {
	return &model.MemberPortalRegisterInput{
		TenantId: req.TenantId, Host: host, Username: req.Username, Password: req.Password,
		Nickname: req.Nickname, RealName: req.RealName, Birthday: req.Birthday,
		Agreed: req.Agreed, TermsVersion: req.TermsVersion, PrivacyVersion: req.PrivacyVersion,
	}
}

func mapPortalMemberLoginInput(req *memberv1.PortalMemberLoginReq, host string) *model.MemberPortalLoginInput {
	return &model.MemberPortalLoginInput{TenantId: req.TenantId, Host: host, Username: req.Username, Password: req.Password, CaptchaId: req.CaptchaId, CaptchaAnswer: req.CaptchaAnswer}
}

func mapPortalMemberLoginOutput(output *model.MemberPortalLoginOutput) *memberv1.PortalMemberLoginRes {
	return &memberv1.PortalMemberLoginRes{
		TenantId: output.TenantId, MemberId: output.MemberId,
		UserId: output.UserId, Username: output.Username, Nickname: output.Nickname, Restored: output.Restored,
		MfaRequired: output.MfaRequired, MfaTicket: output.MfaTicket,
	}
}

func mapPortalMemberProfileOutput(output *model.MemberPortalProfileOutput) *memberv1.PortalMemberProfileRes {
	return &memberv1.PortalMemberProfileRes{
		Id: output.Id, TenantId: output.TenantId, UserId: output.UserId, Username: output.Username,
		Phone: output.Phone, Email: output.Email, EmailVerified: output.EmailVerified, EmailChangeAvailable: output.EmailChangeAvailable,
		Nickname: output.Nickname, RealName: output.RealName,
		AvatarAttachmentId: output.AvatarAttachmentId, AvatarUrl: output.AvatarUrl,
		Gender: output.Gender, Birthday: output.Birthday, LevelId: output.LevelId, GroupId: output.GroupId,
		Points: output.Points, Balance: output.Balance, Status: output.Status, RegisterAt: viewtime.Format(output.RegisterAt), RegisterIp: output.RegisterIp,
		DeletedRetentionYears: output.DeletedRetentionYears, DeletedReleaseDays: output.DeletedReleaseDays, TenantInMaintenance: output.TenantInMaintenance,
	}
}
