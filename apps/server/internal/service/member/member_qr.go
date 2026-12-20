package member

import (
	"context"
	"net/url"
	"strconv"
	"time"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/os/gtime"

	"vogo/internal/dao"
	"vogo/internal/library/memberoauth"
	"vogo/internal/library/pgmodel"
	"vogo/internal/model"
	"vogo/internal/model/do"
	"vogo/internal/model/entity"
	"vogo/utility/snowflake"
)

const memberQRFields = "id,tenant_id,provider_id,config_version,scan_ticket_hash,poll_proof_hash,completion_challenge,approved_flow_id,origin,device_hint,display_code,status,expires_at"

func memberQRTx(ctx context.Context, tx gdb.TX, tenant string, id int64, lock bool) (entity.TenantMemberQrSession, error) {
	var qr entity.TenantMemberQrSession
	q := dao.TenantMemberQrSession.Ctx(ctx).TX(tx).Where(do.TenantMemberQrSession{TenantId: tenant, Id: id}).Fields(memberQRFields)
	if lock {
		q = q.LockUpdate()
	}
	err := q.Scan(&qr)
	if err != nil && !pgmodel.IsNoRows(err) {
		return qr, err
	}
	if qr.Id == 0 || qr.ExpiresAt == nil || qr.ExpiresAt.Before(gtime.Now()) {
		return qr, memberAuthError("member_auth.qr_expired")
	}
	return qr, nil
}
func memberQROutput(qr entity.TenantMemberQrSession) *model.MemberQROutput {
	return &model.MemberQROutput{ID: qr.Id, Status: qr.Status, Origin: qr.Origin, DeviceHint: qr.DeviceHint, DisplayCode: qr.DisplayCode, ExpiresIn: max(0, int(time.Until(qr.ExpiresAt.Time).Seconds()))}
}

func (s *MemberAuthService) QRStart(ctx context.Context, in model.MemberQRStartInput) (*model.MemberQROutput, error) {
	tenant, err := memberPublicTenant(ctx)
	if err != nil {
		return nil, err
	}
	if err = memberValidateOrigin(ctx, in.Origin, tenant); err != nil {
		return nil, err
	}
	if !memberoauth.ValidChallenge(in.PollChallenge) || !memberoauth.ValidChallenge(in.CompletionChallenge) || len([]rune(in.DeviceHint)) > 200 {
		return nil, memberAuthError("member_auth.invalid_auth_request")
	}
	if err = memberAuthIPRate(ctx, tenant, "qr-start", 10, 60); err != nil {
		return nil, err
	}
	proof, err := memberoauth.Random()
	if err != nil {
		return nil, err
	}
	display, err := memberoauth.OTP()
	if err != nil {
		return nil, err
	}
	origin, err := memberLoginOrigin(ctx)
	if err != nil {
		return nil, err
	}
	qr := entity.TenantMemberQrSession{Id: snowflake.GenID(), TenantId: tenant, ProviderId: in.ProviderID, Origin: in.Origin, DeviceHint: in.DeviceHint, DisplayCode: display, Status: "pending", ExpiresAt: memberSafeExpiry(time.Now(), 120)}
	err = withMemberAuthTenant(ctx, tenant, func(ctx context.Context, tx gdb.TX) error {
		p, err := memberProviderTx(ctx, tx, tenant, in.ProviderID, true, true)
		if err != nil {
			return err
		}
		if !memberoauth.Supports(p.Row.Provider, "broker_qr") {
			return memberAuthError("member_auth.scenario_unsupported")
		}
		return pgmodel.RequireOne(dao.TenantMemberQrSession.Ctx(ctx).TX(tx).Data(do.TenantMemberQrSession{Id: qr.Id, TenantId: tenant, ProviderId: p.Row.Id, ConfigVersion: p.Row.Version, ScanTicketHash: memberoauth.Hash(proof), PollProofHash: in.PollChallenge, CompletionChallenge: in.CompletionChallenge, Origin: in.Origin, DeviceHint: in.DeviceHint, DisplayCode: display, ExpiresAt: qr.ExpiresAt}).Insert())
	})
	if err != nil {
		return nil, err
	}
	if err = memberPutRoute(ctx, "qr", proof, tenant, qr.Id, 120); err != nil {
		return nil, err
	}
	out := memberQROutput(qr)
	out.ScanURL = origin + "/api/v1/member/qr/scan?ticket=" + url.QueryEscape(proof)
	return out, nil
}
func (s *MemberAuthService) QRScan(ctx context.Context, ticket string) (*model.MemberQROutput, error) {
	loc, err := memberGetRoute(ctx, "qr", ticket)
	if err != nil {
		return nil, err
	}
	var out *model.MemberQROutput
	err = withMemberAuthTenant(ctx, loc.Tenant, func(ctx context.Context, tx gdb.TX) error {
		qr, err := memberQRTx(ctx, tx, loc.Tenant, loc.ID, false)
		if err != nil {
			return err
		}
		if qr.Status != "pending" || !memberoauth.Equal(qr.ScanTicketHash, memberoauth.Hash(ticket)) {
			return memberAuthError("member_auth.qr_expired")
		}
		out = memberQROutput(qr)
		return nil
	})
	return out, err
}
func (s *MemberAuthService) QRMobileStart(ctx context.Context, ticket, challenge string) (*model.MemberAuthStartOutput, error) {
	loc, err := memberGetRoute(ctx, "qr", ticket)
	if err != nil {
		return nil, err
	}
	if !memberoauth.ValidChallenge(challenge) {
		return nil, memberAuthError("member_auth.invalid_auth_request")
	}
	if err = memberAuthRate(ctx, loc.Tenant, "qr-mobile", ticket, 5, 120); err != nil {
		return nil, err
	}
	var qr entity.TenantMemberQrSession
	err = withMemberAuthTenant(ctx, loc.Tenant, func(ctx context.Context, tx gdb.TX) error {
		var err error
		qr, err = memberQRTx(ctx, tx, loc.Tenant, loc.ID, false)
		if err != nil {
			return err
		}
		if qr.Status != "pending" || !memberoauth.Equal(qr.ScanTicketHash, memberoauth.Hash(ticket)) {
			return memberAuthError("member_auth.qr_expired")
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return s.startFlow(ctx, loc.Tenant, model.MemberAuthStartInput{ProviderID: qr.ProviderId, Purpose: "login", Scene: "in_app", Challenge: challenge, Origin: qr.Origin, QRSessionID: qr.Id})
}

func (s *MemberAuthService) QRConfirmation(ctx context.Context, ticket, browser, verifier string, approve bool) (*model.MemberQROutput, error) {
	loc, err := memberGetRoute(ctx, "result", ticket)
	if err != nil {
		return nil, err
	}
	var out *model.MemberQROutput
	err = withMemberAuthTenant(ctx, loc.Tenant, func(ctx context.Context, tx gdb.TX) error {
		f, err := memberFlowTx(ctx, tx, loc.Tenant, loc.ID, false)
		if err != nil {
			return err
		}
		if f.QrSessionId == 0 || f.Status != "verified" || !memberoauth.ValidChallenge(browser) || !memberoauth.Equal(f.BrowserHash, memberoauth.Hash(browser)) || !memberoauth.Equal(f.ResultHash, memberoauth.Hash(ticket)) || f.ResultExpiresAt == nil || f.ResultExpiresAt.Before(gtime.Now()) {
			return memberAuthError("member_auth.authorization_expired")
		}
		qr, err := memberQRTx(ctx, tx, loc.Tenant, f.QrSessionId, approve)
		if err != nil {
			return err
		}
		if qr.Status != "pending" {
			return memberAuthError("member_auth.qr_already_used")
		}
		p, err := memberProviderTx(ctx, tx, loc.Tenant, f.ProviderId, true, approve)
		if err != nil {
			return err
		}
		if err = memberCheckFlowProvider(f, p); err != nil {
			return err
		}
		if qr.ConfigVersion != p.Row.Version {
			return memberAuthError("member_auth.config_changed")
		}
		if approve {
			if !memberoauth.ValidChallenge(verifier) || !memberoauth.Equal(f.CompletionChallenge, memberoauth.Hash(verifier)) {
				return memberAuthError("member_auth.browser_mismatch")
			}
			if err = pgmodel.RequireOne(dao.TenantMemberOauthFlow.Ctx(ctx).TX(tx).Where(do.TenantMemberOauthFlow{TenantId: loc.Tenant, Id: f.Id, Status: "verified", ResultHash: memberoauth.Hash(ticket)}).Data(do.TenantMemberOauthFlow{ResultHash: ""}).Update()); err != nil {
				return err
			}
			if err = pgmodel.RequireOne(dao.TenantMemberQrSession.Ctx(ctx).TX(tx).Where(do.TenantMemberQrSession{TenantId: loc.Tenant, Id: qr.Id, Status: "pending"}).Data(do.TenantMemberQrSession{Status: "approved", ApprovedFlowId: f.Id}).Update()); err != nil {
				return err
			}
			qr.Status = "approved"
		}
		out = memberQROutput(qr)
		return nil
	})
	return out, err
}

func (s *MemberAuthService) QRStatus(ctx context.Context, id int64, proof string, cancel bool) (*model.MemberQROutput, error) {
	tenant, err := memberPublicTenant(ctx)
	if err != nil {
		return nil, err
	}
	if !memberoauth.ValidChallenge(proof) {
		return nil, memberAuthError("member_auth.qr_expired")
	}
	if err = memberAuthRate(ctx, tenant, "qr-poll", strconv.FormatInt(id, 10), 80, 120); err != nil {
		return nil, err
	}
	var out *model.MemberQROutput
	err = withMemberAuthTenant(ctx, tenant, func(ctx context.Context, tx gdb.TX) error {
		qr, err := memberQRTx(ctx, tx, tenant, id, cancel)
		if err != nil {
			return err
		}
		if !memberoauth.Equal(qr.PollProofHash, memberoauth.Hash(proof)) {
			return memberAuthError("member_auth.qr_expired")
		}
		if cancel && qr.Status != "completed" && qr.Status != "cancelled" {
			if err = pgmodel.RequireOne(dao.TenantMemberQrSession.Ctx(ctx).TX(tx).Where(do.TenantMemberQrSession{TenantId: tenant, Id: id, Status: qr.Status}).Data(do.TenantMemberQrSession{Status: "cancelled"}).Update()); err != nil {
				return err
			}
			qr.Status = "cancelled"
		}
		out = memberQROutput(qr)
		return nil
	})
	return out, err
}

func (s *MemberAuthService) QRComplete(ctx context.Context, id int64, in model.MemberAuthCompleteInput) (*model.MemberAuthResult, error) {
	tenant, err := memberPublicTenant(ctx)
	if err != nil {
		return nil, err
	}
	if err = memberValidateOrigin(ctx, in.Origin, tenant); err != nil {
		return nil, err
	}
	if !memberoauth.ValidChallenge(in.Verifier) {
		return nil, memberAuthError("member_auth.qr_expired")
	}
	var out memberCompletion
	err = withMemberAuthTenant(ctx, tenant, func(ctx context.Context, tx gdb.TX) error {
		qr, err := memberQRTx(ctx, tx, tenant, id, true)
		if err != nil {
			return err
		}
		if (qr.Status != "approved" && qr.Status != "registering") || qr.Origin != in.Origin || !memberoauth.Equal(qr.CompletionChallenge, memberoauth.Hash(in.Verifier)) {
			return memberAuthError("member_auth.qr_already_used")
		}
		f, err := memberFlowTx(ctx, tx, tenant, qr.ApprovedFlowId, true)
		if err != nil {
			return err
		}
		if f.QrSessionId != qr.Id {
			return memberAuthError("member_auth.qr_expired")
		}
		if qr.Status == "registering" && (!memberoauth.Equal(f.ResultHash, memberoauth.Hash(in.Ticket)) || f.ResultExpiresAt == nil || f.ResultExpiresAt.Before(gtime.Now())) {
			return memberAuthError("member_auth.authorization_expired")
		}
		out, err = s.completeExternalTx(ctx, tx, f, in)
		if err != nil {
			return err
		}
		status := "completed"
		if out.Result != nil && out.Result.Status == "registration_required" {
			status = "registering"
		}
		return pgmodel.RequireOne(dao.TenantMemberQrSession.Ctx(ctx).TX(tx).Where(do.TenantMemberQrSession{TenantId: tenant, Id: id, Status: qr.Status}).Data(do.TenantMemberQrSession{Status: status, ConsumedAt: gtime.Now()}).Update())
	})
	if err != nil {
		return nil, err
	}
	if out.Result != nil {
		return out.Result, nil
	}
	out.Source.Scene = "broker_qr"
	return beginMemberLogin(ctx, tenant, out.Member, out.Version, out.Source, out.Restored)
}

func (s *MemberAuthService) JSAPIEntry(ctx context.Context, ticket, browser string) (memberoauth.Config, string, error) {
	loc, err := memberGetRoute(ctx, "entry", ticket)
	if err != nil {
		return memberoauth.Config{}, "", err
	}
	var cfg memberoauth.Config
	var state string
	err = withMemberAuthTenant(ctx, loc.Tenant, func(ctx context.Context, tx gdb.TX) error {
		f, err := memberFlowTx(ctx, tx, loc.Tenant, loc.ID, false)
		if err != nil {
			return err
		}
		if f.Status != "started" || !memberoauth.Equal(f.EntryHash, memberoauth.Hash(ticket)) || !memberoauth.ValidChallenge(browser) || !memberoauth.Equal(f.BrowserHash, memberoauth.Hash(browser)) {
			return memberAuthError("member_auth.authorization_expired")
		}
		p, err := memberProviderTx(ctx, tx, loc.Tenant, f.ProviderId, true, false)
		if err != nil {
			return err
		}
		if p.Row.Provider != "alipay" || f.Scene != "in_app" {
			return memberAuthError("member_auth.scenario_unsupported")
		}
		if err = memberCheckFlowProvider(f, p); err != nil {
			return err
		}
		var private memberFlowPrivate
		if err = memberOpen(ctx, loc.Tenant, f.Id, "flow", f.PrivateCipher, &private); err != nil {
			return err
		}
		cfg = p.Config
		state = private.State
		return nil
	})
	return cfg, state, err
}
