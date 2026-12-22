package openapi

import (
	"errors"

	"vogo/internal/consts"
	"vogo/internal/library/inputerror"
)

// DenyReason 是开放接口调用被拒的原因编码。对外一律返回无权限（按应用限流和配额返回 429），不区分原因，
// 不给猜测凭据的人线索；原因写进调用日志，管理员和应用所属的开发者能看到。
type DenyReason string

const (
	ReasonCredentialInvalid  DenyReason = "credential_invalid"
	ReasonCredentialNotFound DenyReason = "credential_not_found"
	ReasonTenantUnavailable  DenyReason = "tenant_unavailable"
	ReasonTokenDisabled      DenyReason = "token_disabled"
	ReasonTokenExpired       DenyReason = "token_expired"
	ReasonAppPending         DenyReason = "app_pending"
	ReasonAppDisabled        DenyReason = "app_disabled"
	ReasonDeveloperDisabled  DenyReason = "developer_disabled"
	ReasonIPNotAllowed       DenyReason = "ip_not_allowed"
	ReasonAPINotRegistered   DenyReason = "api_not_registered"
	ReasonAPIDisabled        DenyReason = "api_disabled"
	ReasonAPIModeMismatch    DenyReason = "api_mode_mismatch"
	ReasonAPINotGranted      DenyReason = "api_not_granted"
	ReasonScopeUnavailable   DenyReason = "scope_unavailable"
	ReasonScopeMismatch      DenyReason = "scope_mismatch"
	ReasonRateLimited        DenyReason = "rate_limited"
	ReasonQuotaExceeded      DenyReason = "quota_exceeded"
)

// DenyReasons 是全部被拒原因，调用日志的筛选项和说明文字按它列。
var DenyReasons = []DenyReason{
	ReasonCredentialInvalid, ReasonCredentialNotFound, ReasonTenantUnavailable, ReasonTokenDisabled, ReasonTokenExpired,
	ReasonAppPending, ReasonAppDisabled, ReasonDeveloperDisabled, ReasonIPNotAllowed, ReasonAPINotRegistered, ReasonAPIDisabled,
	ReasonAPIModeMismatch, ReasonAPINotGranted, ReasonScopeUnavailable, ReasonScopeMismatch, ReasonRateLimited, ReasonQuotaExceeded,
}

// deniedError 是带被拒原因的报错：错误码和文案来自里面的统一报错，原因只在服务端读取。
type deniedError struct {
	reason DenyReason
	err    error
}

func (e *deniedError) Error() string { return e.err.Error() }
func (e *deniedError) Unwrap() error { return e.err }

// denied 返回对外统一的「无权限」，带上被拒原因。
func denied(reason DenyReason) error {
	return &deniedError{reason: reason, err: managedAPIDenied()}
}

// limited 返回按应用限流或配额的拒绝：对外是 429，和外层限流一致。
func limited(reason DenyReason) error {
	return &deniedError{reason: reason, err: inputerror.New(consts.CodeTooManyRequests, "access.too_many_requests")}
}

// ReasonOf 取出报错里的被拒原因；不是门禁的拒绝时返回空。
func ReasonOf(err error) DenyReason {
	var target *deniedError
	if errors.As(err, &target) {
		return target.reason
	}
	return ""
}

// WithScopeMismatch 把业务层判定的「请求超出业务范围」标成 scope_mismatch，对外报错不变。
func WithScopeMismatch(err error) error {
	if err == nil || ReasonOf(err) != "" {
		return err
	}
	return &deniedError{reason: ReasonScopeMismatch, err: err}
}
