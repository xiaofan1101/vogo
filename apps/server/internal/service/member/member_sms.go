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

	"vogo/internal/dao"
	"vogo/internal/library/i18n"
	"vogo/internal/library/inputerror"
	"vogo/internal/library/logforward"
	"vogo/internal/library/memberoauth"
	"vogo/internal/library/pgmodel"
	smsprovider "vogo/internal/library/sms"
	"vogo/internal/model"
	"vogo/internal/model/do"
	"vogo/internal/model/entity"
	notificationchannel "vogo/internal/service/notification/channel"
	smsservice "vogo/internal/service/sms"
	systemsession "vogo/internal/service/system/session"
	"vogo/utility/snowflake"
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
		return "", memberAuthError("member_auth.invalid_phone_number")
	}
	return phone, nil
}

// memberSMSMAC 是验证码的校验值：绑定租户、号码、用途、挑战编号和世代，换到别的挑战上不能通过。
func memberSMSMAC(ctx context.Context, c entity.TenantMemberSmsChallenge, code string) (string, error) {
	return memberMAC(ctx, memberSMSCodePurpose, c.TenantId, c.PhoneHash, c.Purpose, strconv.FormatInt(c.Id, 10), strconv.FormatInt(c.Generation, 10), code)
}
func memberSMSTemplate(content string) bool {
	variables := smsservice.SmsTemplateVariables(content)
	return len(variables) == 1 && variables[0] == "code"
}

// memberSMSVerifyFailureLimit 是同一号码每小时最多输错验证码的次数；每个验证码本身另有最多输错次数。
const memberSMSVerifyFailureLimit = 30

// memberAuthSMSRequestPrefix 是会员验证码短信在发送记录里的请求编号前缀（smsservice.SystemSmsRequestID("auth", ...)）。
const memberAuthSMSRequestPrefix = "sys:auth:"

// countMemberAuthSMSTx 数 since 之后发出的会员验证码短信；smsPhoneHash 不为空时只数发到这个号码的。
// 发送额度直接按短信发送记录统计，不另设计数表；调用方持有租户的会员认证锁，并发发送按顺序计数。
func countMemberAuthSMSTx(ctx context.Context, tx gdb.TX, tenant, smsPhoneHash string, since time.Time) (int, error) {
	query := dao.SmsSendLog.Ctx(ctx).TX(tx).Where(do.SmsSendLog{TenantId: tenant}).
		WhereLike("request_id", memberAuthSMSRequestPrefix+"%").WhereGTE("created_at", gtime.New(since))
	if smsPhoneHash != "" {
		query = query.Where(do.SmsSendLog{PhoneHash: smsPhoneHash})
	}
	return query.Count()
}

type memberSMSSender func(context.Context, smsservice.SmsPreparedSend, string, model.NotificationChannelInput, time.Duration) (string, error)

func memberSMSSendResult(challenge entity.TenantMemberSmsChallenge, status string, interval int) *model.MemberSMSSendOutput {
	retryAfter := 0
	if challenge.CreatedAt != nil {
		retryAfter = max(0, int(math.Ceil(time.Until(challenge.CreatedAt.Time.Add(time.Duration(interval)*time.Second)).Seconds())))
	}
	return &model.MemberSMSSendOutput{ChallengeID: challenge.Id, DeliveryStatus: status, RetryAfter: retryAfter, ExpiresIn: memberSMSExpiry(challenge.ExpiresAt)}
}

func (s *MemberAuthService) SMSSend(ctx context.Context, in model.MemberSMSSendInput) (*model.MemberSMSSendOutput, error) {
	return s.smsSend(ctx, in, smsservice.SendSMSWithChannel)
}
func (s *MemberAuthService) smsSend(ctx context.Context, in model.MemberSMSSendInput, send memberSMSSender) (*model.MemberSMSSendOutput, error) {
	tenant, err := memberPublicTenant(ctx)
	if err != nil {
		return nil, err
	}
	phone, err := normalizeMemberPhone(in.Phone)
	if err != nil {
		return nil, err
	}
	if !memberoauth.ValidChallenge(in.Challenge) || smsservice.ValidateSmsRequestID(in.RequestID) != nil {
		return nil, memberAuthError("member_auth.invalid_auth_request")
	}
	if in.Purpose != "login" && in.Purpose != "bind_phone" && in.Purpose != "change_phone" && in.Purpose != "reauth" {
		return nil, memberAuthError("member_auth.invalid_auth_request")
	}
	if in.Purpose != "login" && (in.Auth.TenantId != tenant || !s.memberSvc.matchPortalMemberSession(ctx, tenant, in.Auth.MemberId, in.Auth.SessionId, in.Auth.SessionVersion)) {
		return nil, memberSessionExpiredError()
	}
	if in.Purpose == "reauth" && !memberOperationAction(in.Action) {
		return nil, memberAuthError("member_auth.invalid_auth_action")
	}
	if err = memberAuthIPRate(ctx, tenant, "sms-send-ip", 10, 600); err != nil {
		return nil, err
	}
	if err = memberAuthIPRate(ctx, "global", "sms-send-ip", 20, 600); err != nil {
		return nil, err
	}
	phoneHash, err := memberPhoneHash(ctx, tenant, phone)
	if err != nil {
		return nil, err
	}
	keyVersion, err := memberPhoneKeyVersion(ctx)
	if err != nil {
		return nil, err
	}
	smsPhoneHash, err := smsservice.HashSMSPhone(ctx, phone)
	if err != nil {
		return nil, memberEnvelopeError(ctx, err)
	}
	code, err := memberoauth.OTP()
	if err != nil {
		return nil, err
	}
	id := snowflake.GenID()
	logID := snowflake.GenID()
	var challenge entity.TenantMemberSmsChallenge
	var prepared smsservice.SmsPreparedSend
	var channel model.NotificationChannelInput
	var resendIntervalSeconds int
	skip := false
	err = withMemberAuthTenant(ctx, tenant, func(ctx context.Context, tx gdb.TX) error {
		cfg, err := memberSMSConfigTx(ctx, tx, tenant)
		if err != nil {
			return err
		}
		if !cfg.Enabled {
			return memberAuthError("member_auth.sms_login_disabled")
		}
		resendIntervalSeconds = cfg.ResendIntervalSeconds
		allowed := false
		if cfg.AllowedPrefixes != nil {
			for _, prefix := range cfg.AllowedPrefixes {
				if strings.HasPrefix(phone, prefix) {
					allowed = true
					break
				}
			}
		}
		if !allowed {
			return memberAuthError("member_auth.phone_region_unavailable")
		}
		if err = dao.TenantMemberSmsChallenge.Ctx(ctx).TX(tx).Where(do.TenantMemberSmsChallenge{TenantId: tenant, RequestId: in.RequestID}).Fields(memberSMSFields).LockUpdate().Scan(&challenge); err != nil && !pgmodel.IsNoRows(err) {
			return err
		}
		if challenge.Id > 0 {
			if challenge.PhoneHash != phoneHash || challenge.Purpose != in.Purpose || challenge.BrowserChallenge != in.Challenge || challenge.MemberId != in.Auth.MemberId {
				return memberAuthError("member_auth.sms_request_conflict")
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
			if err := dao.TenantMemberPhoneIdentity.Ctx(ctx).TX(tx).Where(do.TenantMemberPhoneIdentity{TenantId: tenant, MemberId: in.Auth.MemberId, PhoneHash: phoneHash, Status: "active"}).Fields("id").Scan(&identity); err != nil && !pgmodel.IsNoRows(err) {
				return err
			}
			if identity.Id == 0 {
				return memberAuthError("member_auth.reauthentication_failed")
			}
		}
		var template entity.SmsTemplate
		if err := dao.SmsTemplate.Ctx(ctx).TX(tx).Where(do.SmsTemplate{TenantId: tenant, Id: cfg.TemplateId, Status: 1}).Fields("id,code,content,signature,provider_template_id").LockUpdate().Scan(&template); err != nil && !pgmodel.IsNoRows(err) {
			return err
		}
		if template.Id == 0 || !memberSMSTemplate(template.Content) {
			return memberAuthError("member_auth.invalid_sms_template")
		}
		_, channel, err = notificationchannel.NotificationChannelTx(ctx, tx, tenant, "sms")
		if err != nil {
			return err
		}
		if channel.Status != 1 || notificationchannel.ValidateNotificationChannel(channel) != nil {
			return memberAuthError("member_auth.sms_channel_unavailable")
		}
		// 会员号码已是 E.164 格式，这里不通过只会是模板缺少服务商要求的模板编号或签名。
		if smsprovider.ValidateSend(channel.Provider, template.ProviderTemplateId, template.Signature, phone) != nil {
			return memberAuthError("member_auth.invalid_sms_template")
		}
		now := time.Now().UTC()
		var latest entity.TenantMemberSmsChallenge
		if err := dao.TenantMemberSmsChallenge.Ctx(ctx).TX(tx).Where(do.TenantMemberSmsChallenge{TenantId: tenant, PhoneHash: phoneHash}).Fields("id,generation,created_at").Order("created_at DESC,id DESC").Limit(1).Scan(&latest); err != nil && !pgmodel.IsNoRows(err) {
			return err
		}
		if latest.Id > 0 && latest.CreatedAt != nil && now.Sub(latest.CreatedAt.Time) < time.Duration(cfg.ResendIntervalSeconds)*time.Second {
			return memberAuthError("member_auth.sms_rate_limited")
		}
		// 发送额度按过去 1 小时、过去 24 小时的发送记录统计；发送失败或结果未知的也计入，不退还。
		for _, budget := range []struct {
			phoneHash string
			since     time.Time
			limit     int
		}{{smsPhoneHash, now.Add(-time.Hour), cfg.HourLimit}, {smsPhoneHash, now.Add(-24 * time.Hour), cfg.DayLimit}, {"", now.Add(-24 * time.Hour), cfg.TenantDayLimit}} {
			sent, err := countMemberAuthSMSTx(ctx, tx, tenant, budget.phoneHash, budget.since)
			if err != nil {
				return err
			}
			if sent >= budget.limit {
				return memberAuthError("member_auth.sms_rate_limited")
			}
		}
		// 事务开头已持有租户的会员认证锁，同一租户的发送按顺序推进 generation。
		generation := latest.Generation + 1
		if _, err := dao.TenantMemberSmsChallenge.Ctx(ctx).TX(tx).Where(do.TenantMemberSmsChallenge{TenantId: tenant, PhoneHash: phoneHash, Purpose: in.Purpose}).WhereIn("status", []string{"active", "verified"}).Data(do.TenantMemberSmsChallenge{Status: "expired", CodeMac: "", OperationHash: "", PhoneCipher: ""}).Update(); err != nil {
			return err
		}
		cipher, err := memberSeal(ctx, tenant, id, "sms-phone", memberSMSPrivate{Phone: phone, Action: in.Action})
		if err != nil {
			return err
		}
		challenge = entity.TenantMemberSmsChallenge{Id: id, TenantId: tenant, PhoneHash: phoneHash, KeyVersion: keyVersion, Purpose: in.Purpose, Generation: generation, DeliveryStatus: "sending", Status: "active", ExpiresAt: memberSafeExpiry(now, cfg.CodeExpireMinutes*60)}
		mac, err := memberSMSMAC(ctx, challenge, code)
		if err != nil {
			return err
		}
		if err = pgmodel.RequireOne(dao.TenantMemberSmsChallenge.Ctx(ctx).TX(tx).Data(do.TenantMemberSmsChallenge{Id: id, TenantId: tenant, PhoneHash: phoneHash, KeyVersion: challenge.KeyVersion, PhoneCipher: cipher, Purpose: in.Purpose, Generation: generation, CodeMac: mac, BrowserChallenge: in.Challenge, MemberId: in.Auth.MemberId, SessionVersion: in.Auth.SessionVersion, SessionHash: memberoauth.Hash(in.Auth.SessionId), ConfigVersion: cfg.ConfigVersion, RequestId: in.RequestID, SendLogId: logID, ExpiresAt: challenge.ExpiresAt}).Insert()); err != nil {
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
			return memberAuthError("member_auth.invalid_sms_template")
		}
		redacted, _, err := smsservice.RenderSmsTemplate(template.Content, map[string]string{"code": "[REDACTED]"})
		if err != nil {
			return memberAuthError("member_auth.invalid_sms_template")
		}
		prepared = smsservice.SmsPreparedSend{LogID: logID, RequestID: in.RequestID, Provider: channel.Provider, TemplateCode: template.Code, ProviderTemplateID: template.ProviderTemplateId, Signature: template.Signature, Content: rendered, Variables: map[string]string{"code": code}, VariableOrder: smsservice.SmsTemplateVariablesInOrder(template.Content)}
		return pgmodel.RequireOne(dao.SmsSendLog.Ctx(ctx).TX(tx).Data(do.SmsSendLog{Id: logID, TenantId: tenant, RequestId: smsservice.SystemSmsRequestID("auth", id), TemplateId: template.Id, TemplateCode: template.Code, PhoneMasked: smsservice.MaskSMSPhone(phone), PhoneHash: smsPhoneHash, TemplateSnapshot: redacted, Variables: gjson.New(map[string]string{"code": "[REDACTED]"}), Provider: channel.Provider, Status: "sending"}).Insert())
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
		if smsprovider.DeliveryOutcomeUnknown(sendErr) {
			status = "unknown"
		}
	}
	publicError := smsservice.SmsPublicMessage(sendErr)
	finishErr := withMemberAuthTenant(smsservice.ResultWriteContext(ctx), tenant, func(ctx context.Context, tx gdb.TX) error {
		if err := pgmodel.RequireOne(dao.SmsSendLog.Ctx(ctx).TX(tx).Where(do.SmsSendLog{TenantId: tenant, Id: logID, Status: "sending"}).Data(do.SmsSendLog{Status: status, ProviderMessageId: messageID, Error: publicError.Key, TextParams: i18n.ParamsJSON(publicError.Params), FinishedAt: gtime.Now()}).Update()); err != nil {
			return err
		}
		logforward.MarkNew(ctx, tenant, logforward.SMS)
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
	if err != nil && !pgmodel.IsNoRows(err) {
		return c, err
	}
	if c.Id == 0 || c.ExpiresAt == nil || c.ExpiresAt.Before(gtime.Now()) {
		return c, memberAuthError("member_auth.sms_code_invalid_or_expired")
	}
	return c, nil
}

func (s *MemberAuthService) SMSVerify(ctx context.Context, in model.MemberSMSVerifyInput) (*model.MemberAuthResult, error) {
	tenant, err := memberPublicTenant(ctx)
	if err != nil {
		return nil, err
	}
	if !memberoauth.ValidChallenge(in.Verifier) || len(in.Code) != 6 || strings.Trim(in.Code, "0123456789") != "" {
		return nil, memberAuthError("member_auth.sms_code_invalid_or_expired")
	}
	if err = memberAuthIPRate(ctx, tenant, "sms-verify-ip", 30, 300); err != nil {
		return nil, err
	}
	keyVersion, err := memberPhoneKeyVersion(ctx)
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
		cfg, err := memberSMSConfigTx(ctx, tx, tenant)
		if err != nil {
			return err
		}
		if !cfg.Enabled {
			return memberAuthError("member_auth.sms_login_disabled")
		}
		c, err := memberSMSChallengeTx(ctx, tx, tenant, in.ChallengeID)
		if err != nil {
			return err
		}
		if c.Status != "active" || c.Attempts >= cfg.MaxAttempts || c.DeliveryStatus == "failed" || c.ConfigVersion != cfg.ConfigVersion || c.KeyVersion != keyVersion || !memberoauth.Equal(c.BrowserChallenge, memberoauth.Hash(in.Verifier)) {
			return memberAuthError("member_auth.sms_code_invalid_or_expired")
		}
		if c.Purpose != "login" {
			if !s.memberSvc.matchPortalMemberSession(ctx, tenant, in.Auth.MemberId, in.Auth.SessionId, in.Auth.SessionVersion) {
				return memberSessionExpiredError()
			}
			if in.Auth.TenantId != tenant || in.Auth.MemberId != c.MemberId || in.Auth.SessionVersion != c.SessionVersion || !memberoauth.Equal(c.SessionHash, memberoauth.Hash(in.Auth.SessionId)) {
				return memberSessionExpiredError()
			}
			if _, err = validatePortalMemberTx(ctx, tx, in.Auth, true); err != nil {
				return err
			}
		}
		mac, err := memberSMSMAC(ctx, c, in.Code)
		if err != nil {
			return err
		}
		if !memberoauth.Equal(c.CodeMac, mac) {
			// 同一号码每小时输错的次数记在 Redis；Redis 重启清零也无妨，每个验证码本身最多只能输错 MaxAttempts 次。
			if rateErr := memberAuthRate(ctx, tenant, "sms-verify-failure", c.PhoneHash, memberSMSVerifyFailureLimit, 3600); rateErr != nil {
				if message, ok := inputerror.Message(rateErr); !ok || message.Key != "member_auth.auth_rate_limited" {
					return rateErr
				}
				failure = memberAuthError("member_auth.sms_rate_limited")
				return nil
			}
			data := do.TenantMemberSmsChallenge{Attempts: c.Attempts + 1}
			if c.Attempts+1 >= cfg.MaxAttempts {
				data.Status = "failed"
				data.CodeMac = ""
			}
			if err := pgmodel.RequireOne(dao.TenantMemberSmsChallenge.Ctx(ctx).TX(tx).Where(do.TenantMemberSmsChallenge{TenantId: tenant, Id: c.Id, Status: "active", Attempts: c.Attempts}).Data(data).Update()); err != nil {
				return err
			}
			failure = memberAuthError("member_auth.sms_code_invalid_or_expired")
			return nil
		}
		var private memberSMSPrivate
		if err = memberOpen(ctx, tenant, c.Id, "sms-phone", c.PhoneCipher, &private); err != nil {
			return err
		}
		var identity entity.TenantMemberPhoneIdentity
		// 删除满 30 天的会员释放的登录手机号不再算数，同一个号码可以注册新会员（uk_member_phone_subject 同口径）。
		if err := dao.TenantMemberPhoneIdentity.Ctx(ctx).TX(tx).Where(do.TenantMemberPhoneIdentity{TenantId: tenant, PhoneHash: c.PhoneHash}).WhereNot("status", "unlinked").WhereNull("released_at").Fields("id,member_id,status,security_version,phone_hash").Scan(&identity); err != nil && !pgmodel.IsNoRows(err) {
			return err
		}
		if identity.Id > 0 && identity.Status != "active" {
			failure = memberAuthError("member_auth.identity_unavailable")
		} else if c.Purpose == "login" && identity.Id > 0 {
			member, restored, err = memberLoginMemberTx(ctx, tx, tenant, identity.MemberId)
			if err != nil {
				failure = memberAuthError("member_auth.member_unavailable")
			} else {
				version, err = systemsession.EnsureMemberSessionVersionTx(ctx, tx, tenant, member.Id)
				if err != nil {
					return err
				}
				source = memberSessionSource{Method: "sms", IdentityID: identity.Id, IdentityVersion: identity.SecurityVersion, SourceVersion: cfg.SecurityVersion, Scene: "web"}
				if err = pgmodel.RequireOne(dao.TenantMember.Ctx(ctx).TX(tx).Where(do.TenantMember{TenantId: tenant, Id: member.Id}).Data(do.TenantMember{LastLoginAt: gtime.Now()}).Update()); err != nil {
					return err
				}
				if err = memberAuthAuditTx(ctx, tx, tenant, member.Id, identity.Id, "sms", "login", "success"); err != nil {
					return err
				}
			}
		} else if c.Purpose == "reauth" {
			if identity.Id == 0 || identity.MemberId != in.Auth.MemberId {
				failure = memberAuthError("member_auth.reauthentication_failed")
			} else {
				grant, err := memberIssueOperationTx(ctx, tx, in.Auth, private.Action, "sms", identity.Id, "")
				if err != nil {
					return err
				}
				result = &model.MemberAuthResult{Status: "reauthenticated", Grant: grant}
			}
		} else {
			if c.Purpose == "login" && !cfg.AllowRegistration {
				failure = memberAuthError("member_auth.registration_disabled")
			} else {
				grant, err := memberoauth.Random()
				if err != nil {
					return err
				}
				if err = pgmodel.RequireOne(dao.TenantMemberSmsChallenge.Ctx(ctx).TX(tx).Where(do.TenantMemberSmsChallenge{TenantId: tenant, Id: c.Id, Status: "active"}).Data(do.TenantMemberSmsChallenge{Status: "verified", CodeMac: "", OperationHash: memberoauth.Hash(grant), ConsumedAt: gtime.Now()}).Update()); err != nil {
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
		return pgmodel.RequireOne(dao.TenantMemberSmsChallenge.Ctx(ctx).TX(tx).Where(do.TenantMemberSmsChallenge{TenantId: tenant, Id: c.Id, Status: "active"}).Data(do.TenantMemberSmsChallenge{Status: "completed", CodeMac: "", PhoneCipher: "", ConsumedAt: gtime.Now()}).Update())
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
	return beginMemberLogin(ctx, tenant, member, version, source, restored)
}
