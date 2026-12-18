package member

import (
	"bytes"
	"context"
	"embed"
	"html/template"
	"net/http"
	"net/url"

	"github.com/gogf/gf/v2/net/ghttp"

	"vogo/api/api/member/v1"
	"vogo/internal/library/memberoauth"
	memberservice "vogo/internal/service/member"
)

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

func (c *cMember) AuthEntry(ctx context.Context, req *v1.AuthEntryReq) (*v1.AuthEntryRes, error) {
	if _, _, err := memberBoundary(ctx, true, false, false); memberPageError(ctx, err) {
		return nil, nil
	}
	location, browser, err := memberservice.MemberAuth().Entry(ctx, req.Ticket, memberBrowser(ctx))
	if !memberPageError(ctx, err) {
		memberSetBrowser(ctx, browser)
		memberRedirect(ctx, location)
	}
	return nil, nil
}
func (c *cMember) AuthCallback(ctx context.Context, req *v1.AuthCallbackReq) (*v1.AuthCallbackRes, error) {
	if _, _, err := memberBoundary(ctx, true, false, false); memberPageError(ctx, err) {
		return nil, nil
	}
	if req.Provider == "alipay" && req.Entry != "" {
		cfg, _, err := memberservice.MemberAuth().JSAPIEntry(ctx, req.Entry, memberBrowser(ctx))
		if memberPageError(ctx, err) {
			return nil, nil
		}
		u, _ := url.Parse(cfg.CallbackURL)
		if u.Path != ghttp.RequestFromCtx(ctx).URL.Path {
			memberPageError(ctx, memberAuthError())
			return nil, nil
		}
		memberRender(ctx, memberPageData{Mode: "alipay", Ticket: req.Entry, AppID: cfg.ClientID})
		return nil, nil
	}
	code := req.Code
	if req.Provider == "alipay" {
		code = req.AuthCode
	}
	if req.Error != "" {
		code = ""
	}
	location, err := memberservice.MemberAuth().Callback(ctx, req.Provider, req.AppRef, req.State, code, memberBrowser(ctx))
	if !memberPageError(ctx, err) {
		memberRedirect(ctx, location)
	}
	return nil, nil
}
func (c *cMember) AuthAppleCallback(ctx context.Context, req *v1.AuthAppleCallbackReq) (*v1.AuthAppleCallbackRes, error) {
	// Apple is cross-origin form_post; signature/code and state bind the receipt. A following GET verifies the Lax cookie.
	if _, _, err := memberBoundary(ctx, true, false, false); memberPageError(ctx, err) {
		return nil, nil
	}
	r := ghttp.RequestFromCtx(ctx)
	if r.ContentLength > 16384 {
		memberPageError(ctx, memberAuthError())
		return nil, nil
	}
	location, err := memberservice.MemberAuth().AppleReceive(ctx, req.State, req.Code, req.AppRef)
	if !memberPageError(ctx, err) {
		memberRedirect(ctx, location)
	}
	return nil, nil
}
func (c *cMember) AuthResume(ctx context.Context, req *v1.AuthResumeReq) (*v1.AuthResumeRes, error) {
	if _, _, err := memberBoundary(ctx, true, false, false); memberPageError(ctx, err) {
		return nil, nil
	}
	location, err := memberservice.MemberAuth().Resume(ctx, req.Ticket, memberBrowser(ctx))
	if !memberPageError(ctx, err) {
		memberRedirect(ctx, location)
	}
	return nil, nil
}
func (c *cMember) QRScan(ctx context.Context, req *v1.QRScanReq) (*v1.AuthEntryRes, error) {
	if _, _, err := memberBoundary(ctx, true, false, false); memberPageError(ctx, err) {
		return nil, nil
	}
	qr, err := memberservice.MemberAuth().QRScan(ctx, req.Ticket)
	if !memberPageError(ctx, err) {
		memberRender(ctx, memberPageData{Mode: "scan", Ticket: req.Ticket, Origin: qr.Origin, Device: qr.DeviceHint, DisplayCode: qr.DisplayCode})
	}
	return nil, nil
}
func (c *cMember) QRConfirm(ctx context.Context, req *v1.QRConfirmReq) (*v1.AuthEntryRes, error) {
	if _, _, err := memberBoundary(ctx, true, false, false); memberPageError(ctx, err) {
		return nil, nil
	}
	qr, err := memberservice.MemberAuth().QRConfirmation(ctx, req.Ticket, memberBrowser(ctx), "", false)
	if !memberPageError(ctx, err) {
		memberRender(ctx, memberPageData{Mode: "confirm", Ticket: req.Ticket, Origin: qr.Origin, Device: qr.DeviceHint, DisplayCode: qr.DisplayCode})
	}
	return nil, nil
}
func (c *cMember) QRApprove(ctx context.Context, req *v1.QRApproveReq) (*v1.QRRes, error) {
	if _, _, err := memberBoundary(ctx, true, true, false); err != nil {
		return nil, err
	}
	if !req.Confirm {
		return nil, memberAuthError()
	}
	return mapQR(memberservice.MemberAuth().QRConfirmation(ctx, req.Ticket, memberBrowser(ctx), req.Verifier, true))
}
