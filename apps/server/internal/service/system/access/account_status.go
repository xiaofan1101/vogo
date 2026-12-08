package access

import (
	"time"

	"github.com/gogf/gf/v2/os/gtime"

	"vogo/internal/consts"
	"vogo/internal/library/inputerror"
)

func AuthSessionExpiredError() error {
	return inputerror.New(consts.CodeNotLoggedIn, "auth.session_expired")
}

func AccountSessionUnavailableError(status string) error {
	return inputerror.New(consts.CodeNotLoggedIn, AccountEffectiveStatusKey(status))
}

func AccountEffectiveStatusAt(now time.Time, status int, validFrom, validUntil *gtime.Time) string {
	return effectiveStatusAt(now, status, validFrom, validUntil)
}

func AccountEffectiveStatusKey(status string) string {
	switch status {
	case AccountEffectiveStatusNotStarted:
		return "auth.account_not_started"
	case AccountEffectiveStatusExpired:
		return "auth.account_expired"
	case AccountEffectiveStatusDisabled:
		return "auth.account_disabled"
	default:
		return "auth.session_expired"
	}
}

func RoleEffectiveStatusAt(now time.Time, status int, validFrom, validUntil *gtime.Time) string {
	return effectiveStatusAt(now, status, validFrom, validUntil)
}

func ValidateRoleValidityWindow(validFrom, validUntil *time.Time) error {
	if validFrom != nil && validUntil != nil && validUntil.Before(*validFrom) {
		return inputerror.New(consts.CodeParamInvalid, "role.valid_until_before_from")
	}
	return nil
}

// ActiveAt 判断账号或角色在 now 是否生效：已启用且在有效期内。
func ActiveAt(now time.Time, status int, validFrom, validUntil *gtime.Time) bool {
	return effectiveStatusAt(now, status, validFrom, validUntil) == AccountEffectiveStatusActive
}

func effectiveStatusAt(now time.Time, status int, validFrom, validUntil *gtime.Time) string {
	if status != consts.StatusEnabled {
		return AccountEffectiveStatusDisabled
	}
	if validFrom != nil && now.Before(validFrom.Time) {
		return AccountEffectiveStatusNotStarted
	}
	if validUntil != nil && now.After(validUntil.Time) {
		return AccountEffectiveStatusExpired
	}
	return AccountEffectiveStatusActive
}

func RoleValidAt(now time.Time, validFrom, validUntil *time.Time) bool {
	return (validFrom == nil || !now.Before(*validFrom)) &&
		(validUntil == nil || !now.After(*validUntil))
}

func ValidateAccountValidityWindow(validFrom, validUntil *gtime.Time) error {
	if validFrom != nil && validUntil != nil && validUntil.Time.Before(validFrom.Time) {
		return inputerror.New(consts.CodeParamInvalid, "user.valid_until_before_from")
	}
	return nil
}

const (
	AccountEffectiveStatusActive     = "active"
	AccountEffectiveStatusNotStarted = "notStarted"
	AccountEffectiveStatusExpired    = "expired"
	AccountEffectiveStatusDisabled   = "disabled"
)
