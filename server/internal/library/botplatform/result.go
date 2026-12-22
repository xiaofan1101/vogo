package botplatform

import (
	"regexp"
	"time"

	"vogo/internal/library/i18n"
)

// 发送结果。StatusRetry 只用于限速：平台明确说太频繁，消息确定没有发出，过一会儿再发就行。
const (
	StatusSent    = "sent"
	StatusFailed  = "failed"
	StatusRetry   = "retry"
	StatusUnknown = "unknown"
)

// Result 是一次发送的结果。Reason 是给人看的原因编码，不含平台返回的原文（里面可能带请求参数）。
type Result struct {
	Status     string
	Reason     i18n.Message
	RetryAfter time.Duration
	// Temporary 表示消息确定没有发出，过一会儿再发可能成功。限速另用 StatusRetry。
	Temporary bool
	// Permanent 表示再发也一样会失败，各发送队列不再自动重试。
	Permanent bool
	// InvalidUser 表示平台说这个用户编号不存在或不可用，保存的账号对应应当作废重查。
	InvalidUser bool
	// tokenRejected 表示令牌失效，重取一次令牌后可以再发。
	tokenRejected bool
}

func sent() Result { return Result{Status: StatusSent} }

func failed(reason i18n.Message) Result { return Result{Status: StatusFailed, Reason: reason} }

func unconfirmed() Result {
	return Result{Status: StatusUnknown, Reason: i18n.M("bot.reason_unconfirmed")}
}

// defaultRetryAfter 是平台没说多久以后可以再发时的等待时间。各平台的限额大多按分钟计。
const defaultRetryAfter = time.Minute

func rateLimited(after time.Duration) Result {
	if after <= 0 {
		after = defaultRetryAfter
	}
	return Result{Status: StatusRetry, Reason: i18n.M("bot.reason_rate_limited"), RetryAfter: after}
}

func credentialsRejected() Result { return failed(i18n.M("bot.reason_credentials")) }

func userUnavailable() Result {
	result := failed(i18n.M("bot.reason_user_unavailable"))
	result.InvalidUser = true
	return result
}

func notInGroup() Result        { return failed(i18n.M("bot.reason_not_in_group")) }
func ipNotAllowed() Result      { return failed(i18n.M("bot.reason_ip_not_allowed")) }
func permissionMissing() Result { return failed(i18n.M("bot.reason_permission")) }
func contentRejected() Result   { return failed(i18n.M("bot.reason_content_rejected")) }
func webhookInvalid() Result    { return failed(i18n.M("bot.reason_webhook_invalid")) }
func webhookSecurity() Result   { return failed(i18n.M("bot.reason_webhook_security")) }
func limitedByPlatform() Result { return rateLimited(0) }
func platformBusy() Result {
	result := failed(i18n.M("bot.reason_platform_unavailable"))
	result.Temporary = true
	return result
}
func tokenRejectedOnce() Result {
	result := credentialsRejected()
	result.tokenRejected = true
	return result
}

// platformCodePattern 限定写进原因里的平台错误码：只有字母、数字和少数分隔符，不会夹带其他内容。
var platformCodePattern = regexp.MustCompile(`^[A-Za-z0-9._-]{1,64}$`)

// redirected 是平台要求跳转（3xx）：它没有处理这个请求，消息没有发出。
func redirected(status int) Result {
	result := failed(i18n.M("bot.reason_redirected", i18n.Params{"status": status}))
	result.Permanent = true
	return result
}

func rejected(code string) Result {
	if !platformCodePattern.MatchString(code) {
		code = "-"
	}
	return failed(i18n.M("bot.reason_rejected", i18n.Params{"code": code}))
}

// resultCodes 把平台错误码对应到结果，依据各平台官方文档（2026-12-22 核对）。没列出的一律按平台拒绝处理，原因里带错误码。
var resultCodes = map[string]map[string]func() Result{
	Feishu: feishuCodes,
	Lark:   feishuCodes,
	WeCom: {
		"-1": platformBusy, "40014": tokenRejectedOnce, "42001": tokenRejectedOnce, "41001": tokenRejectedOnce,
		"40001": credentialsRejected, "40013": credentialsRejected, "40056": credentialsRejected, "301002": credentialsRejected,
		"45009": limitedByPlatform, "45033": limitedByPlatform, "60020": ipNotAllowed, "48002": permissionMissing, "60011": permissionMissing,
		"40003": userUnavailable, "46004": userUnavailable, "60111": userUnavailable, "81013": userUnavailable,
		"86001": notInGroup, "86003": notInGroup, "86008": notInGroup, "93000": webhookInvalid,
	},
	DingTalk: {
		"InvalidAuthentication": tokenRejectedOnce, "token.notExisted": tokenRejectedOnce, "invalidParameter.token.invalid": tokenRejectedOnce,
		"40014": tokenRejectedOnce, "42001": tokenRejectedOnce, "invalidClientIdOrSecret": credentialsRejected,
		"invalidParameter.robotCode.auth": credentialsRejected, "invalidParameter.robotCode.invalid": credentialsRejected,
		"invalidParameter.robotCode.notExsit": credentialsRejected, "template.not.existed": credentialsRejected, "template.stopped": credentialsRejected,
		"send.too.fast": limitedByPlatform, "send.byToken.tooFast": limitedByPlatform, "too.many.group": limitedByPlatform, "too.many.people": limitedByPlatform,
		"410100": limitedByPlatform, "130101": limitedByPlatform, "-1": platformBusy,
		"group.disbanded": notInGroup, "bot.stopped": notInGroup, "invalid.openConversationId": notInGroup, "miss.openConversationId": notInGroup,
		"conversation.org.notMatch": notInGroup, "invalidParameter.robotCode.empty": notInGroup,
		"staffId.notExisted": userUnavailable, "robot.oto.notExist": userUnavailable, "chatbotId.notAllow.sendOTO": permissionMissing,
		"Forbidden.AccessDenied.IpNotInWhiteList": ipNotAllowed, "ip.not.match": ipNotAllowed,
		"Forbidden.AccessDenied.AccessTokenPermissionDenied": permissionMissing,
		"contain.unsafe.url": contentRejected, "contain.notAllowed.text": contentRejected, "contain.notAllowed.content": contentRejected,
		"430101": contentRejected, "430102": contentRejected, "430104": contentRejected,
		"400013": webhookInvalid, "400101": webhookInvalid, "400102": webhookInvalid, "400106": webhookInvalid, "310000": webhookSecurity,
	},
}

var feishuCodes = map[string]func() Result{
	"99991661": tokenRejectedOnce, "99991663": tokenRejectedOnce, "99991664": tokenRejectedOnce, "99991671": tokenRejectedOnce,
	"99991400": limitedByPlatform, "230020": limitedByPlatform, "230049": limitedByPlatform, "11232": limitedByPlatform, "11233": limitedByPlatform,
	"230002": notInGroup, "232009": notInGroup, "230006": permissionMissing, "230027": permissionMissing, "99991672": permissionMissing,
	"230018": permissionMissing, "230035": permissionMissing,
	"230013": userUnavailable, "230029": userUnavailable, "230034": userUnavailable, "230053": userUnavailable, "99992351": userUnavailable, "99992361": userUnavailable,
	"230022": contentRejected, "230028": contentRejected,
	"19001": webhookInvalid, "19002": webhookInvalid, "19021": webhookSecurity, "19022": webhookSecurity, "19024": webhookSecurity,
}
