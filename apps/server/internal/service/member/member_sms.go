package member

import (
	"context"
	"math"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/encoding/gjson"
	"github.com/gogf/gf/v2/os/gtime"
	"github.com/gogf/gf/v2/util/gconv"

	"vogo/internal/dao"
	"vogo/internal/dbmodel"
	"vogo/internal/model"
	"vogo/internal/model/do"
	"vogo/internal/model/entity"
	"vogo/internal/security/jobpayload"
	"vogo/internal/security/memberoauth"
	notificationchannel "vogo/internal/service/notification/channel"
	smsservice "vogo/internal/service/sms"
	systemservice "vogo/internal/service/system"
	"vogo/utility"
)

var memberPhonePattern = regexp.MustCompile(`^\+[1-9][0-9]{7,14}$`)

const memberSMSFields = "id,tenant_id,phone_hash,key_version,phone_cipher,purpose,generation,code_mac,browser_challenge,member_id,session_version,session_hash,config_version,attempts,request_id,send_log_id,delivery_status,status,operation_hash,expires_at,consumed_at,created_at"

type memberSMSPrivate struct {
	Phone  string `json:"phone"`
	Action string `json:"action"`
}

func normalizeMemberPhone(raw string) (string, error) {
	phone := strings.TrimSpace(raw)
	// The caller supplies an explicit country calling code. Do not guess from a tenant's locale.
	phone = strings.NewReplacer(" ", "", "-", "", "(", "", ")", "").Replace(phone)
	if !memberPhonePattern.MatchString(phone) {
		return "", memberAuthError("invalid_phone_number")
	}
	return phone, nil
}
func memberPhoneHash(key []byte, tenant, phone string) string {
	return memberoauth.MAC(key, "member-login-phone", tenant, phone)
}
func memberSMSMAC(key []byte, c entity.TenantMemberSmsChallenge, code string) string {
	return memberoauth.MAC(key, "member-sms-code", c.TenantId, c.PhoneHash, c.Purpose, strconv.FormatInt(c.Id, 10), strconv.FormatInt(c.Generation, 10), code)
}
func memberSMSTemplate(content string) bool {
	variables := smsservice.SmsTemplateVariables(content)
	return len(variables) == 1 && variables[0] == "code"
}

// A tenant configuration lock serializes reservations. The database counters survive Redis restarts.
func memberSMSBudgetTx(ctx context.Context, tx gdb.TX, tenant, kind, key string, start, expiry time.Time, limit int) (entity.TenantMemberSmsBudget, error) {
	var budget entity.TenantMemberSmsBudget
	_, err := tx.ExecContext(ctx, `INSERT INTO tenant_member_sms_budget(id,tenant_id,bucket_kind,bucket_key_hash,window_start,expires_at) VALUES($1,$2,$3,$4,$5,$6) ON CONFLICT(tenant_id,bucket_kind,bucket_key_hash,window_start) DO NOTHING`, utility.GenID(), tenant, kind, key, start, expiry)
	if err != nil {
		return budget, err
	}
	err = dao.TenantMemberSmsBudget.Ctx(ctx).TX(tx).Where(do.TenantMemberSmsBudget{TenantId: tenant, BucketKind: kind, BucketKeyHash: key, WindowStart: gtime.New(start)}).Fields("id,reserved_count,generation,last_sent_at").LockUpdate().Scan(&budget)
	if err != nil {
		return budget, err
	}
	if budget.Id == 0 || budget.ReservedCount >= int64(limit) {
		return budget, memberAuthError("sms_rate_limited")
	}
	err = dbmodel.RequireOne(dao.TenantMemberSmsBudget.Ctx(ctx).TX(tx).Where(do.TenantMemberSmsBudget{TenantId: tenant, Id: budget.Id, ReservedCount: budget.ReservedCount}).Data(do.TenantMemberSmsBudget{ReservedCount: budget.ReservedCount + 1}).Update())
	return budget, err
}

type memberSMSSender func(context.Context, smsservice.SmsPreparedSend, string, model.NotificationChannelInput, time.Duration) (string, error)

func memberSMSSendResult(challenge entity.TenantMemberSmsChallenge, status string, interval int) *model.MemberSMSSendOutput {
	retryAfter := 0
	if challenge.CreatedAt != nil {
		retryAfter = max(0, int(math.Ceil(time.Until(challenge.CreatedAt.Time.Add(time.Duration(interval)*time.Second)).Seconds())))
	}
	return &model.MemberSMSSendOutput{ChallengeID: challenge.Id, DeliveryStatus: status, RetryAfter: retryAfter, ExpiresIn: memberSMSExpiry(challenge.ExpiresAt)}
}

func (s *sMemberAuth) SMSSend(ctx context.Context, in model.MemberSMSSendInput) (*model.MemberSMSSendOutput, error) {
	return s.smsSend(ctx, in, smsservice.SendSMSWithChannel)
}
func (s *sMemberAuth) smsSend(ctx context.Context, in model.MemberSMSSendInput, send memberSMSSender) (*model.MemberSMSSendOutput, error) {
	tenant, err := memberPublicTenant(ctx)
	if err != nil {
		return nil, err
	}
	phone, err := normalizeMemberPhone(in.Phone)
	if err != nil {
		return nil, err
	}
	if !memberoauth.ValidChallenge(in.Challenge) || smsservice.ValidateSmsRequestID(in.RequestID) != nil {
		return nil, memberAuthError("invalid_auth_request")
	}
	if in.Purpose != "login" && in.Purpose != "bind_phone" && in.Purpose != "change_phone" && in.Purpose != "reauth" {
		return nil, memberAuthError("invalid_auth_request")
	}
	if in.Purpose != "login" && (in.Auth.TenantId != tenant || !Member().matchPortalMemberSession(ctx, tenant, in.Auth.MemberId, in.Auth.SessionId)) {
		return nil, memberSessionExpiredError()
	}
	if in.Purpose == "reauth" && !memberOperationAction(in.Action) {
		return nil, memberAuthError("invalid_auth_action")
	}
	if err = memberAuthIPRate(ctx, tenant, "sms-send-ip", 10, 600); err != nil {
		return nil, err
	}
	if err = memberAuthIPRate(ctx, "global", "sms-send-ip", 20, 600); err != nil {
		return nil, err
	}
	key, err := jobpayload.Key(ctx)
	if err != nil {
		return nil, memberAuthError("member_auth_unavailable")
	}
	lookupKey, err := memberIdentityHashKey()
	if err != nil {
		return nil, err
	}
	phoneHash := memberPhoneHash(lookupKey, tenant, phone)
	code, err := memberoauth.OTP()
	if err != nil {
		return nil, err
	}
	id := utility.GenID()
	logID := utility.GenID()
	var challenge entity.TenantMemberSmsChallenge
	var prepared smsservice.SmsPreparedSend
	var channel model.NotificationChannelInput
	var resendIntervalSeconds int
	skip := false
	err = withMemberAuthTenant(ctx, tenant, func(ctx context.Context, tx gdb.TX) error {
		cfg, err := memberSMSConfigTx(ctx, tx, tenant, true)
		if err != nil {
			return err
		}
		if !cfg.Enabled {
			return memberAuthError("sms_login_disabled")
		}
		resendIntervalSeconds = cfg.ResendIntervalSeconds
		allowed := false
		if cfg.AllowedPrefixes != nil {
			for _, prefix := range gconv.Strings(cfg.AllowedPrefixes.Array()) {
				if strings.HasPrefix(phone, prefix) {
					allowed = true
					break
				}
			}
		}
		if !allowed {
			return memberAuthError("phone_region_unavailable")
		}
		if err = dao.TenantMemberSmsChallenge.Ctx(ctx).TX(tx).Where(do.TenantMemberSmsChallenge{TenantId: tenant, RequestId: in.RequestID}).Fields(memberSMSFields).LockUpdate().Scan(&challenge); err != nil && !dbmodel.IsNoRows(err) {
			return err
		}
		if challenge.Id > 0 {
			if challenge.PhoneHash != phoneHash || challenge.Purpose != in.Purpose || challenge.BrowserChallenge != in.Challenge || challenge.MemberId != in.Auth.MemberId {
				return memberAuthError("sms_request_conflict")
			}
			skip = true
			return nil
		}
		if in.Purpose != "login" {
			if _, err = validatePortalMemberTx(ctx, tx, in.Auth, true); err != nil {
				return err
			}
		}
		if in.Purpose == "reauth" {
			var identity entity.TenantMemberPhoneIdentity
			if err := dao.TenantMemberPhoneIdentity.Ctx(ctx).TX(tx).Where(do.TenantMemberPhoneIdentity{TenantId: tenant, MemberId: in.Auth.MemberId, PhoneHash: phoneHash, Status: "active"}).Fields("id").Scan(&identity); err != nil && !dbmodel.IsNoRows(err) {
				return err
			}
			if identity.Id == 0 {
				return memberAuthError("reauthentication_failed")
			}
		}
		var template entity.SmsTemplate
		if err := dao.SmsTemplate.Ctx(ctx).TX(tx).Where(do.SmsTemplate{TenantId: tenant, Id: cfg.TemplateId, Status: 1}).Fields("id,code,content,signature,provider_template_id").LockUpdate().Scan(&template); err != nil && !dbmodel.IsNoRows(err) {
			return err
		}
		if template.Id == 0 || !memberSMSTemplate(template.Content) {
			return memberAuthError("invalid_sms_template")
		}
		_, channel, err = notificationchannel.NotificationChannelTx(ctx, tx, tenant, "sms")
		if err != nil {
			return err
		}
		if channel.Status != 1 || notificationchannel.ValidateNotificationChannel(channel) != nil {
			return memberAuthError("sms_channel_unavailable")
		}
		// 会员号码已是 E.164 格式，这里不通过只会是模板缺少服务商要求的模板编号或签名。
		if smsservice.ValidateSmsProviderSend(channel.Provider, template.ProviderTemplateId, template.Signature, phone) != nil {
			return memberAuthError("invalid_sms_template")
		}
		now := time.Now().UTC()
		hour := now.Truncate(time.Hour)
		day := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.UTC)
		var latest entity.TenantMemberSmsChallenge
		if err := dao.TenantMemberSmsChallenge.Ctx(ctx).TX(tx).Where(do.TenantMemberSmsChallenge{TenantId: tenant, PhoneHash: phoneHash}).Fields("id,generation,created_at").Order("created_at DESC,id DESC").Limit(1).Scan(&latest); err != nil && !dbmodel.IsNoRows(err) {
			return err
		}
		if latest.Id > 0 && latest.CreatedAt != nil && now.Sub(latest.CreatedAt.Time) < time.Duration(cfg.ResendIntervalSeconds)*time.Second {
			return memberAuthError("sms_rate_limited")
		}
		for _, budget := range []struct {
			kind, key     string
			start, expiry time.Time
			limit         int
		}{{"phone-hour", phoneHash, hour, hour.Add(time.Hour), cfg.HourLimit}, {"phone-day", phoneHash, day, day.Add(24 * time.Hour), cfg.DayLimit}, {"tenant-day", memberoauth.Hash(tenant), day, day.Add(24 * time.Hour), cfg.TenantDayLimit}} {
			if _, err := memberSMSBudgetTx(ctx, tx, tenant, budget.kind, budget.key, budget.start, budget.expiry, budget.limit); err != nil {
				return err
			}
		}
		// The config row lock prevents another sender from advancing this tenant's generation concurrently.
		generation := latest.Generation + 1
		if _, err := dao.TenantMemberSmsChallenge.Ctx(ctx).TX(tx).Where(do.TenantMemberSmsChallenge{TenantId: tenant, PhoneHash: phoneHash, Purpose: in.Purpose}).WhereIn("status", []string{"active", "verified"}).Data(do.TenantMemberSmsChallenge{Status: "expired", CodeMac: "", OperationHash: "", PhoneCipher: ""}).Update(); err != nil {
			return err
		}
		cipher, err := memberSeal(ctx, tenant, id, "sms-phone", memberSMSPrivate{Phone: phone, Action: in.Action})
		if err != nil {
			return err
		}
		challenge = entity.TenantMemberSmsChallenge{Id: id, TenantId: tenant, PhoneHash: phoneHash, KeyVersion: memberoauth.Hash(string(lookupKey)), Purpose: in.Purpose, Generation: generation, DeliveryStatus: "sending", Status: "active", ExpiresAt: memberSafeExpiry(now, cfg.CodeExpireMinutes*60)}
		mac := memberSMSMAC(key, challenge, code)
		if err = dbmodel.RequireOne(dao.TenantMemberSmsChallenge.Ctx(ctx).TX(tx).Data(do.TenantMemberSmsChallenge{Id: id, TenantId: tenant, PhoneHash: phoneHash, KeyVersion: challenge.KeyVersion, PhoneCipher: cipher, Purpose: in.Purpose, Generation: generation, CodeMac: mac, BrowserChallenge: in.Challenge, MemberId: in.Auth.MemberId, SessionVersion: in.Auth.SessionVersion, SessionHash: memberoauth.Hash(in.Auth.SessionId), ConfigVersion: cfg.ConfigVersion, RequestId: in.RequestID, SendLogId: logID, ExpiresAt: challenge.ExpiresAt}).Insert()); err != nil {
			return err
		}
		// Use the ORM-maintained timestamp so the response matches the persisted resend deadline.
		createdAt, err := dao.TenantMemberSmsChallenge.Ctx(ctx).TX(tx).Where(do.TenantMemberSmsChallenge{TenantId: tenant, Id: id}).Value("created_at")
		if err != nil {
			return err
		}
		challenge.CreatedAt = createdAt.GTime()
		// Never pass the code through generic notification persistence or audit snapshots.
		rendered, _, err := smsservice.RenderSmsTemplate(template.Content, map[string]string{"code": code})
		if err != nil {
			return memberAuthError("invalid_sms_template")
		}
		redacted, _, err := smsservice.RenderSmsTemplate(template.Content, map[string]string{"code": "[REDACTED]"})
		if err != nil {
			return memberAuthError("invalid_sms_template")
		}
		prepared = smsservice.SmsPreparedSend{LogID: logID, RequestID: in.RequestID, Provider: channel.Provider, TemplateCode: template.Code, ProviderTemplateID: template.ProviderTemplateId, Signature: template.Signature, Content: rendered, Variables: map[string]string{"code": code}, VariableOrder: smsservice.SmsTemplateVariablesInOrder(template.Content)}
		return dbmodel.RequireOne(dao.SmsSendLog.Ctx(ctx).TX(tx).Data(do.SmsSendLog{Id: logID, TenantId: tenant, RequestId: smsservice.SystemSmsRequestID("auth", id), TemplateId: template.Id, TemplateCode: template.Code, PhoneMasked: smsservice.MaskSMSPhone(phone), PhoneHash: smsservice.HashSMSPhone(key, phone), TemplateSnapshot: redacted, Variables: gjson.New(map[string]string{"code": "[REDACTED]"}), Provider: channel.Provider, Status: "sending"}).Insert())
	})
	if err != nil {
		return nil, err
	}
	if skip {
		return memberSMSSendResult(challenge, challenge.DeliveryStatus, resendIntervalSeconds), nil
	}
	prepared.RequestID = smsservice.SystemSmsRequestID("auth", id)
	messageID, sendErr := send(ctx, prepared, phone, channel, 10*time.Second)
	status := "sent"
	if sendErr != nil {
		status = "failed"
		if smsservice.SmsDeliveryOutcomeUnknown(sendErr) {
			status = "unknown"
		}
	}
	finishErr := withMemberAuthTenant(ctx, tenant, func(ctx context.Context, tx gdb.TX) error {
		if err := dbmodel.RequireOne(dao.SmsSendLog.Ctx(ctx).TX(tx).Where(do.SmsSendLog{TenantId: tenant, Id: logID, Status: "sending"}).Data(do.SmsSendLog{Status: status, ProviderMessageId: messageID, Error: smsservice.SmsPublicError(sendErr)}).Update()); err != nil {
			return err
		}
		data := do.TenantMemberSmsChallenge{DeliveryStatus: status}
		if status == "failed" {
			data.Status = "failed"
			data.CodeMac = ""
		}
		// A delayed send result cannot reactivate a consumed or superseded code.
		_, err := dao.TenantMemberSmsChallenge.Ctx(ctx).TX(tx).Where(do.TenantMemberSmsChallenge{TenantId: tenant, Id: id, Generation: challenge.Generation, Status: "active"}).Data(data).Update()
		return err
	})
	if finishErr != nil {
		status = "unknown"
	}
	return memberSMSSendResult(challenge, status, resendIntervalSeconds), nil
}

func memberSMSChallengeTx(ctx context.Context, tx gdb.TX, tenant string, id int64) (entity.TenantMemberSmsChallenge, error) {
	var c entity.TenantMemberSmsChallenge
	err := dao.TenantMemberSmsChallenge.Ctx(ctx).TX(tx).Where(do.TenantMemberSmsChallenge{TenantId: tenant, Id: id}).Fields(memberSMSFields).LockUpdate().Scan(&c)
	if err != nil && !dbmodel.IsNoRows(err) {
		return c, err
	}
	if c.Id == 0 || c.ExpiresAt == nil || c.ExpiresAt.Before(gtime.Now()) {
		return c, memberAuthError("sms_code_invalid_or_expired")
	}
	return c, nil
}

func (s *sMemberAuth) SMSVerify(ctx context.Context, in model.MemberSMSVerifyInput) (*model.MemberAuthResult, error) {
	tenant, err := memberPublicTenant(ctx)
	if err != nil {
		return nil, err
	}
	if !memberoauth.ValidChallenge(in.Verifier) || len(in.Code) != 6 || strings.Trim(in.Code, "0123456789") != "" {
		return nil, memberAuthError("sms_code_invalid_or_expired")
	}
	if err = memberAuthIPRate(ctx, tenant, "sms-verify-ip", 30, 300); err != nil {
		return nil, err
	}
	key, err := jobpayload.Key(ctx)
	if err != nil {
		return nil, memberAuthError("member_auth_unavailable")
	}
	lookupKey, err := memberIdentityHashKey()
	if err != nil {
		return nil, err
	}
	var result *model.MemberAuthResult
	var member entity.TenantMember
	var restored bool
	var version int64
	var source memberSessionSource
	var failure error
	err = withMemberAuthTenant(ctx, tenant, func(ctx context.Context, tx gdb.TX) error {
		cfg, err := memberSMSConfigTx(ctx, tx, tenant, true)
		if err != nil {
			return err
		}
		if !cfg.Enabled {
			return memberAuthError("sms_login_disabled")
		}
		c, err := memberSMSChallengeTx(ctx, tx, tenant, in.ChallengeID)
		if err != nil {
			return err
		}
		if c.Status != "active" || c.Attempts >= cfg.MaxAttempts || c.DeliveryStatus == "failed" || c.ConfigVersion != cfg.ConfigVersion || c.KeyVersion != memberoauth.Hash(string(lookupKey)) || !memberoauth.Equal(c.BrowserChallenge, memberoauth.Hash(in.Verifier)) {
			return memberAuthError("sms_code_invalid_or_expired")
		}
		if c.Purpose != "login" {
			if !Member().matchPortalMemberSession(ctx, tenant, in.Auth.MemberId, in.Auth.SessionId) {
				return memberSessionExpiredError()
			}
			if in.Auth.TenantId != tenant || in.Auth.MemberId != c.MemberId || in.Auth.SessionVersion != c.SessionVersion || !memberoauth.Equal(c.SessionHash, memberoauth.Hash(in.Auth.SessionId)) {
				return memberSessionExpiredError()
			}
			if _, err = validatePortalMemberTx(ctx, tx, in.Auth, true); err != nil {
				return err
			}
		}
		if !memberoauth.Equal(c.CodeMac, memberSMSMAC(key, c, in.Code)) {
			now := time.Now().UTC()
			_, budgetErr := memberSMSBudgetTx(ctx, tx, tenant, "verify-failure", c.PhoneHash, now.Truncate(time.Hour), now.Truncate(time.Hour).Add(time.Hour), 30)
			if budgetErr != nil {
				if budgetErr.Error() != "sms_rate_limited" {
					return budgetErr
				}
				failure = memberAuthError("sms_rate_limited")
				return nil
			}
			data := do.TenantMemberSmsChallenge{Attempts: c.Attempts + 1}
			if c.Attempts+1 >= cfg.MaxAttempts {
				data.Status = "failed"
				data.CodeMac = ""
			}
			if err := dbmodel.RequireOne(dao.TenantMemberSmsChallenge.Ctx(ctx).TX(tx).Where(do.TenantMemberSmsChallenge{TenantId: tenant, Id: c.Id, Status: "active", Attempts: c.Attempts}).Data(data).Update()); err != nil {
				return err
			}
			failure = memberAuthError("sms_code_invalid_or_expired")
			return nil
		}
		var private memberSMSPrivate
		if err = memberOpen(ctx, tenant, c.Id, "sms-phone", c.PhoneCipher, &private); err != nil {
			return err
		}
		var identity entity.TenantMemberPhoneIdentity
		if err := dao.TenantMemberPhoneIdentity.Ctx(ctx).TX(tx).Where(do.TenantMemberPhoneIdentity{TenantId: tenant, PhoneHash: c.PhoneHash}).WhereNot("status", "unlinked").Fields("id,member_id,status,security_version,phone_hash").Scan(&identity); err != nil && !dbmodel.IsNoRows(err) {
			return err
		}
		if identity.Id > 0 && identity.Status != "active" {
			failure = memberAuthError("identity_unavailable")
		} else if c.Purpose == "login" && identity.Id > 0 {
			member, restored, err = memberLoginMemberTx(ctx, tx, tenant, identity.MemberId)
			if err != nil {
				failure = memberAuthError("member_unavailable")
			} else {
				version, err = systemservice.EnsureMemberSessionVersionTx(ctx, tx, tenant, member.Id)
				if err != nil {
					return err
				}
				source = memberSessionSource{Method: "sms", IdentityID: identity.Id, IdentityVersion: identity.SecurityVersion, SourceVersion: cfg.SecurityVersion, Scene: "web"}
				if err = dbmodel.RequireOne(dao.TenantMember.Ctx(ctx).TX(tx).Where(do.TenantMember{TenantId: tenant, Id: member.Id}).Data(do.TenantMember{LastLoginAt: gtime.Now()}).Update()); err != nil {
					return err
				}
				if err = memberAuthAuditTx(ctx, tx, tenant, member.Id, identity.Id, "sms", "login", "success"); err != nil {
					return err
				}
			}
		} else if c.Purpose == "reauth" {
			if identity.Id == 0 || identity.MemberId != in.Auth.MemberId {
				failure = memberAuthError("reauthentication_failed")
			} else {
				grant, err := memberIssueOperationTx(ctx, tx, in.Auth, private.Action, "sms", identity.Id, "")
				if err != nil {
					return err
				}
				result = &model.MemberAuthResult{Status: "reauthenticated", Grant: grant}
			}
		} else {
			if c.Purpose == "login" && !cfg.AllowRegistration {
				failure = memberAuthError("registration_disabled")
			} else {
				grant, err := memberoauth.Random()
				if err != nil {
					return err
				}
				if err = dbmodel.RequireOne(dao.TenantMemberSmsChallenge.Ctx(ctx).TX(tx).Where(do.TenantMemberSmsChallenge{TenantId: tenant, Id: c.Id, Status: "active"}).Data(do.TenantMemberSmsChallenge{Status: "verified", CodeMac: "", OperationHash: memberoauth.Hash(grant), ConsumedAt: gtime.Now()}).Update()); err != nil {
					return err
				}
				state := "phone_verified"
				if c.Purpose == "login" {
					state = "registration_required"
				}
				result = &model.MemberAuthResult{Status: state, Grant: grant}
				return nil
			}
		}
		return dbmodel.RequireOne(dao.TenantMemberSmsChallenge.Ctx(ctx).TX(tx).Where(do.TenantMemberSmsChallenge{TenantId: tenant, Id: c.Id, Status: "active"}).Data(do.TenantMemberSmsChallenge{Status: "completed", CodeMac: "", PhoneCipher: "", ConsumedAt: gtime.Now()}).Update())
	})
	if err != nil {
		return nil, err
	}
	if failure != nil {
		return nil, failure
	}
	if result != nil {
		return result, nil
	}
	return issueMemberAuthSession(ctx, tenant, member, version, source, restored)
}
