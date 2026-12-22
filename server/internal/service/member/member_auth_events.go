package member

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"strconv"
	"time"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/os/gtime"

	"vogo/internal/dao"
	"vogo/internal/library/memberoauth"
	"vogo/internal/library/pgmodel"
	"vogo/internal/model/do"
	"vogo/internal/model/entity"
	"vogo/utility/snowflake"
)

type memberUpstreamEvent struct {
	ID, Subject, Kind string
	At                time.Time
}

func (s *MemberAuthService) eventConfig(ctx context.Context, provider string, appID int64, scope string) (memberoauth.Config, error) {
	var cfg memberoauth.Config
	if scope == "platform" {
		var app entity.PlatformMemberOauthApp
		if err := pgmodel.Public(ctx, dao.PlatformMemberOauthApp).Where(do.PlatformMemberOauthApp{Id: appID, Provider: provider}).Fields("id,credentials_cipher").Scan(&app); err != nil && !pgmodel.IsNoRows(err) {
			return cfg, err
		}
		if app.Id == 0 {
			return cfg, memberAuthError("member_auth.invalid_provider_event")
		}
		err := memberOpen(ctx, "platform", app.Id, "app", app.CredentialsCipher, &cfg)
		return cfg, err
	}
	err := withMemberAuthTenant(ctx, scope, func(ctx context.Context, tx gdb.TX) error {
		p, err := memberProviderTx(ctx, tx, scope, appID, false, false)
		if err != nil {
			return err
		}
		if p.Row.Provider != provider || p.Row.Mode != "custom" {
			return memberAuthError("member_auth.invalid_provider_event")
		}
		cfg = p.Config
		return nil
	})
	return cfg, err
}

func (s *MemberAuthService) AppleNotification(ctx context.Context, appID int64, scope, payload string) error {
	cfg, err := s.eventConfig(ctx, "apple", appID, scope)
	if err != nil {
		return err
	}
	claims, err := memberoauth.NewClient().AppleEvent(ctx, cfg, payload)
	if err != nil {
		return memberAuthError("member_auth.invalid_provider_event")
	}
	issued, err := claims.GetIssuedAt()
	if err != nil || issued == nil {
		return memberAuthError("member_auth.invalid_provider_event")
	}
	raw, err := json.Marshal(claims["events"])
	if err != nil {
		return memberAuthError("member_auth.invalid_provider_event")
	}
	if text, ok := claims["events"].(string); ok {
		raw = []byte(text)
	}
	var event struct {
		Type string `json:"type"`
		Sub  string `json:"sub"`
		Time int64  `json:"event_time"`
	}
	if json.Unmarshal(raw, &event) != nil || event.Sub == "" || len(event.Sub) > 512 || event.Time <= 0 || event.Time > issued.Unix()+30 {
		return memberAuthError("member_auth.invalid_provider_event")
	}
	id, _ := claims["jti"].(string)
	if id == "" || len(id) > 512 {
		return memberAuthError("member_auth.invalid_provider_event")
	}
	if event.Type != "consent-revoked" && event.Type != "account-deleted" && event.Type != "account-delete" {
		if event.Type == "email-enabled" || event.Type == "email-disabled" {
			return nil
		}
		return memberAuthError("member_auth.invalid_provider_event")
	}
	return s.applyUpstreamEvent(ctx, cfg, scope, memberUpstreamEvent{ID: id, Subject: event.Sub, Kind: event.Type, At: time.Unix(event.Time, 0)})
}
func (s *MemberAuthService) AlipayNotification(ctx context.Context, appID int64, scope string, values url.Values) error {
	cfg, err := s.eventConfig(ctx, "alipay", appID, scope)
	if err != nil {
		return err
	}
	for _, v := range values {
		if len(v) != 1 {
			return memberAuthError("member_auth.invalid_provider_event")
		}
	}
	if !memberoauth.VerifyAlipayEvent(cfg, values) || values.Get("msg_method") != "alipay.open.auth.userauth.cancelled" {
		return memberAuthError("member_auth.invalid_provider_event")
	}
	var content struct {
		AppID      string `json:"app_id"`
		OpenID     string `json:"open_id"`
		UserID     string `json:"user_id"`
		CancelTime string `json:"cancel_time"`
	}
	if json.Unmarshal([]byte(values.Get("biz_content")), &content) != nil || content.AppID != cfg.ClientID {
		return memberAuthError("member_auth.invalid_provider_event")
	}
	ms, err := strconv.ParseInt(content.CancelTime, 10, 64)
	if err != nil || ms <= 0 || ms > time.Now().Add(30*time.Second).UnixMilli() {
		return memberAuthError("member_auth.invalid_provider_event")
	}
	subject := content.OpenID
	if cfg.SubjectType == "user_id" {
		subject = content.UserID
	}
	id := values.Get("notify_id")
	if id == "" || len(id) > 128 || subject == "" || len(subject) > 512 {
		return memberAuthError("member_auth.invalid_provider_event")
	}
	return s.applyUpstreamEvent(ctx, cfg, scope, memberUpstreamEvent{ID: id, Subject: subject, Kind: "consent-revoked", At: time.UnixMilli(ms)})
}

func memberEventMatches(cfg, other memberoauth.Config) bool {
	if cfg.Provider != other.Provider {
		return false
	}
	if cfg.Provider == "apple" {
		return cfg.TeamID == other.TeamID && cfg.PrimaryAppID != "" && cfg.PrimaryAppID == other.PrimaryAppID
	}
	return memberIdentityNamespace(cfg) == memberIdentityNamespace(other)
}

// applyUpstreamEvent 把已验签的提供方通知应用到使用同一上游授权域的身份。平台公共应用收到的通知（scope 为 platform）
// 分发到所有租户；租户自有配置收到的通知只作用于该租户：自有配置的验签密钥由租户自己填写，不能代表别的租户的应用。
// 每个租户在确认前提交自己的事件回执，重试可以安全地从中断处继续。
func (s *MemberAuthService) applyUpstreamEvent(ctx context.Context, cfg memberoauth.Config, scope string, event memberUpstreamEvent) error {
	cursor := ""
	for {
		var tenants []entity.Tenant
		query := pgmodel.Public(ctx, dao.Tenant).Fields("id").WhereGT("id", cursor).Order("id").Limit(50)
		if scope != "platform" {
			query = query.Where("id", scope)
		}
		if err := query.Scan(&tenants); err != nil {
			return err
		}
		if len(tenants) == 0 {
			return nil
		}
		cursor = tenants[len(tenants)-1].Id
		for _, tenant := range tenants {
			err := withMemberAuthTenant(ctx, tenant.Id, func(ctx context.Context, tx gdb.TX) error {
				// Keep a per-subject revocation watermark, including accounts with an
				// exchange in flight and no local identity yet. The trusted event time
				// orders authorization; receipt time must not reject a newer login.
				if err := memberStoreEventWatermarkTx(ctx, tx, tenant.Id, cfg, event); err != nil {
					return err
				}
				var identities []entity.TenantMemberIdentity
				if err := dao.TenantMemberIdentity.Ctx(ctx).TX(tx).Where(do.TenantMemberIdentity{TenantId: tenant.Id, Provider: cfg.Provider, Subject: event.Subject, Status: "active"}).Fields(memberIdentityFields).Order("id").Scan(&identities); err != nil {
					return err
				}
				for _, identity := range identities {
					p, err := memberProviderTx(ctx, tx, tenant.Id, identity.LastProviderId, false, false)
					if err != nil {
						return err
					}
					if !memberEventMatches(cfg, p.Config) {
						continue
					}
					receipt := memberoauth.Hash(fmt.Sprintf("%s:%s:%d", cfg.Provider, event.ID, identity.Id))
					count, err := dao.TenantMemberIdentityEvent.Ctx(ctx).TX(tx).Where(do.TenantMemberIdentityEvent{TenantId: tenant.Id, IdentityId: identity.Id, Action: "upstream_event", ResultCode: receipt}).Count()
					if err != nil {
						return err
					}
					if count > 0 {
						continue
					}
					deleted := event.Kind == "account-deleted" || event.Kind == "account-delete"
					if deleted || identity.LastAuthenticatedAt == nil || !identity.LastAuthenticatedAt.Time.After(event.At.Add(time.Second)) {
						data := do.TenantMemberIdentity{SecurityVersion: identity.SecurityVersion + 1, CredentialCipher: ""}
						if deleted {
							data.Status = "blocked"
						}
						if err = pgmodel.RequireOne(dao.TenantMemberIdentity.Ctx(ctx).TX(tx).Where(do.TenantMemberIdentity{TenantId: tenant.Id, Id: identity.Id, Status: "active", SecurityVersion: identity.SecurityVersion}).Data(data).Update()); err != nil {
							return err
						}
						if deleted && identity.UpstreamGrantId > 0 {
							var grant entity.PlatformMemberOauthGrant
							if err := pgmodel.PublicTX(ctx, tx, dao.PlatformMemberOauthGrant).Where(do.PlatformMemberOauthGrant{Id: identity.UpstreamGrantId}).Fields("id,active_reference_count,status").LockUpdate().Scan(&grant); err != nil {
								return err
							}
							if grant.ActiveReferenceCount > 0 {
								data := do.PlatformMemberOauthGrant{ActiveReferenceCount: grant.ActiveReferenceCount - 1}
								if grant.ActiveReferenceCount == 1 {
									data = memberRevokedGrantData(grant.Id)
									data.ActiveReferenceCount = 0
								}
								if err = pgmodel.RequireOne(pgmodel.PublicTX(ctx, tx, dao.PlatformMemberOauthGrant).Where(do.PlatformMemberOauthGrant{Id: grant.Id, ActiveReferenceCount: grant.ActiveReferenceCount}).Data(data).Update()); err != nil {
									return err
								}
							}
						}
					}
					if err = memberAuthAuditTx(ctx, tx, tenant.Id, identity.MemberId, identity.Id, cfg.Provider, "upstream_event", receipt); err != nil {
						return err
					}
				}
				// Abandon pre-event pending assertions before they can create or authenticate a member.
				var flows []entity.TenantMemberOauthFlow
				if err := dao.TenantMemberOauthFlow.Ctx(ctx).TX(tx).Where(do.TenantMemberOauthFlow{TenantId: tenant.Id}).WhereIn("status", []string{"verified", "awaiting_registration_confirmation"}).WhereGT("expires_at", gtime.Now()).WhereLTE("created_at", gtime.New(event.At)).Fields(memberFlowFields).Scan(&flows); err != nil {
					return err
				}
				for _, flow := range flows {
					p, err := memberProviderTx(ctx, tx, tenant.Id, flow.ProviderId, false, false)
					if err != nil {
						return err
					}
					if !memberEventMatches(cfg, p.Config) {
						continue
					}
					var private memberFlowPrivate
					if err = memberOpen(ctx, tenant.Id, flow.Id, "flow", flow.PrivateCipher, &private); err != nil {
						return err
					}
					if private.Identity.Subject == event.Subject {
						if err = pgmodel.RequireOne(dao.TenantMemberOauthFlow.Ctx(ctx).TX(tx).Where(do.TenantMemberOauthFlow{TenantId: tenant.Id, Id: flow.Id, Status: flow.Status}).Data(do.TenantMemberOauthFlow{Status: "failed", PrivateCipher: "", ResultHash: ""}).Update()); err != nil {
							return err
						}
					}
				}
				return nil
			})
			if err != nil {
				return err
			}
		}
	}
}

func memberEventURL(cfg memberoauth.Config, id int64, scope string) string {
	u, err := url.Parse(cfg.CallbackURL)
	if err != nil || u.Host == "" {
		return ""
	}
	return u.Scheme + "://" + u.Host + "/api/v1/member/oauth/events/" + cfg.Provider + "/" + strconv.FormatInt(id, 10) + "/" + url.PathEscape(scope)
}

func memberEventSubjectHash(ctx context.Context, cfg memberoauth.Config, subject string) (string, error) {
	namespace := memberIdentityNamespace(cfg)
	if cfg.Provider == "apple" {
		namespace = cfg.TeamID + ":" + cfg.PrimaryAppID
	}
	return memberMAC(ctx, memberUpstreamEventPurpose, cfg.Provider, namespace, subject)
}
func memberStoreEventWatermarkTx(ctx context.Context, tx gdb.TX, tenant string, cfg memberoauth.Config, event memberUpstreamEvent) error {
	var providers []entity.TenantMemberOauthProvider
	providersQuery := dao.TenantMemberOauthProvider.Ctx(ctx).TX(tx).Where(do.TenantMemberOauthProvider{TenantId: tenant, Provider: cfg.Provider})
	if cfg.Provider != "apple" {
		providersQuery = providersQuery.Where("identity_namespace", memberIdentityNamespace(cfg))
	}
	if err := providersQuery.Fields(memberProviderFields).Limit(100).Scan(&providers); err != nil {
		return err
	}
	relevant := false
	for _, row := range providers {
		p, err := memberProviderTx(ctx, tx, tenant, row.Id, false, false)
		if err != nil {
			return err
		}
		if memberEventMatches(cfg, p.Config) {
			relevant = true
			break
		}
	}
	if !relevant {
		return nil
	}
	hash, err := memberEventSubjectHash(ctx, cfg, event.Subject)
	if err != nil {
		return err
	}
	action := "consent_watermark"
	if event.Kind == "account-deleted" || event.Kind == "account-delete" {
		action = "deleted_watermark"
	}
	var old entity.TenantMemberIdentityEvent
	if err = dao.TenantMemberIdentityEvent.Ctx(ctx).TX(tx).Where(do.TenantMemberIdentityEvent{TenantId: tenant, IdentityId: 0, Provider: cfg.Provider, Action: action, ResultCode: hash}).Fields("id,event_at").LockUpdate().Scan(&old); err != nil && !pgmodel.IsNoRows(err) {
		return err
	}
	if old.Id > 0 {
		if old.EventAt != nil && !event.At.After(old.EventAt.Time) {
			return nil
		}
		return pgmodel.RequireOne(dao.TenantMemberIdentityEvent.Ctx(ctx).TX(tx).Where(do.TenantMemberIdentityEvent{TenantId: tenant, Id: old.Id}).Data(do.TenantMemberIdentityEvent{EventAt: gtime.New(event.At)}).Update())
	}
	return pgmodel.RequireOne(dao.TenantMemberIdentityEvent.Ctx(ctx).TX(tx).Data(do.TenantMemberIdentityEvent{Id: snowflake.GenID(), TenantId: tenant, Provider: cfg.Provider, Action: action, ResultCode: hash, EventAt: gtime.New(event.At)}).Insert())
}
func memberCheckEventWatermarkTx(ctx context.Context, tx gdb.TX, f entity.TenantMemberOauthFlow, cfg memberoauth.Config, subject string) error {
	if f.CreatedAt == nil {
		return memberAuthError("member_auth.authorization_expired")
	}
	return memberCheckConsentAtTx(ctx, tx, f.TenantId, cfg, subject, f.CreatedAt.Time)
}

// 同一身份可以有先后多次授权。流程、二次验证和已签发会话均按各自的授权时间检查撤销记录。
func memberCheckConsentAtTx(ctx context.Context, tx gdb.TX, tenant string, cfg memberoauth.Config, subject string, authorizedAt time.Time) error {
	if cfg.Provider != "apple" && cfg.Provider != "alipay" {
		return nil
	}
	hash, err := memberEventSubjectHash(ctx, cfg, subject)
	if err != nil {
		return err
	}
	var rows []entity.TenantMemberIdentityEvent
	if err = dao.TenantMemberIdentityEvent.Ctx(ctx).TX(tx).Where(do.TenantMemberIdentityEvent{TenantId: tenant, IdentityId: 0, Provider: cfg.Provider, ResultCode: hash}).WhereIn("action", []string{"consent_watermark", "deleted_watermark"}).Fields("action,event_at").Limit(2).Scan(&rows); err != nil {
		return err
	}
	for _, row := range rows {
		if row.Action == "deleted_watermark" || row.EventAt == nil || !authorizedAt.After(row.EventAt.Time.Add(time.Second)) {
			return memberAuthError("member_auth.authorization_revoked")
		}
	}
	return nil
}
