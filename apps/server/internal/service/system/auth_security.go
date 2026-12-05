package system

import (
	"context"
	"strings"
	"time"
	"unicode"

	"github.com/gogf/gf/v2/os/gtime"

	"vogo/internal/consts"
	"vogo/internal/fieldpolicy"
	"vogo/internal/i18n"
	"vogo/internal/inputerror"
	systemconfig "vogo/internal/service/system/config"
)

type passwordPolicy struct {
	MinLength        int
	RequireUppercase bool
	RequireLowercase bool
	RequireNumber    bool
	RequireSpecial   bool
}

const (
	AccountEffectiveStatusActive     = "active"
	AccountEffectiveStatusNotStarted = "notStarted"
	AccountEffectiveStatusExpired    = "expired"
	AccountEffectiveStatusDisabled   = "disabled"
)

// maxPasswordBytes bcrypt 只接受 72 字节以内的密码。
const maxPasswordBytes = 72

func passwordPolicyFromContext(ctx context.Context) passwordPolicy {
	return passwordPolicy{
		MinLength:        systemconfig.Config().RuntimeInt(ctx, "security.password.minLength", 8),
		RequireUppercase: systemconfig.Config().RuntimeBool(ctx, "security.password.requireUppercase", false),
		RequireLowercase: systemconfig.Config().RuntimeBool(ctx, "security.password.requireLowercase", false),
		RequireNumber:    systemconfig.Config().RuntimeBool(ctx, "security.password.requireNumber", false),
		RequireSpecial:   systemconfig.Config().RuntimeBool(ctx, "security.password.requireSpecial", false),
	}
}

func validatePasswordPolicy(password string, policy passwordPolicy) error {
	if policy.MinLength < 8 {
		policy.MinLength = 8
	}
	if len([]rune(password)) < policy.MinLength {
		return passwordPolicyError("auth.password_too_short", i18n.Params{"min": policy.MinLength})
	}
	if len(password) > maxPasswordBytes {
		return passwordPolicyError("auth.password_too_many_bytes", i18n.Params{"max": maxPasswordBytes})
	}

	var hasUpper, hasLower, hasNumber, hasSpecial bool
	for _, r := range password {
		switch {
		case unicode.IsUpper(r):
			hasUpper = true
		case unicode.IsLower(r):
			hasLower = true
		case unicode.IsDigit(r):
			hasNumber = true
		case unicode.IsPunct(r) || unicode.IsSymbol(r):
			hasSpecial = true
		}
	}
	if policy.RequireUppercase && !hasUpper {
		return passwordPolicyError("auth.password_needs_uppercase")
	}
	if policy.RequireLowercase && !hasLower {
		return passwordPolicyError("auth.password_needs_lowercase")
	}
	if policy.RequireNumber && !hasNumber {
		return passwordPolicyError("auth.password_needs_digit")
	}
	if policy.RequireSpecial && !hasSpecial {
		return passwordPolicyError("auth.password_needs_special")
	}
	return nil
}

func passwordPolicyError(key string, params ...i18n.Params) error {
	return inputerror.Invalid(key, params...)
}

func (s *sAuth) ValidatePassword(ctx context.Context, password string) error {
	return validatePasswordPolicy(password, passwordPolicyFromContext(ctx))
}

func roleValidAt(now time.Time, validFrom, validUntil *time.Time) bool {
	return (validFrom == nil || !now.Before(*validFrom)) &&
		(validUntil == nil || !now.After(*validUntil))
}

func ValidateRoleValidityWindow(validFrom, validUntil *time.Time) error {
	if validFrom != nil && validUntil != nil && validUntil.Before(*validFrom) {
		return inputerror.New(consts.CodeParamInvalid, "role.valid_until_before_from")
	}
	return nil
}

func AccountEffectiveStatusAt(now time.Time, status int, validFrom, validUntil *gtime.Time) string {
	return effectiveStatusAt(now, status, validFrom, validUntil)
}

// activeAt 判断账号或角色在 now 是否生效：已启用且在有效期内。
func activeAt(now time.Time, status int, validFrom, validUntil *gtime.Time) bool {
	return effectiveStatusAt(now, status, validFrom, validUntil) == AccountEffectiveStatusActive
}

func RoleEffectiveStatusAt(now time.Time, status int, validFrom, validUntil *gtime.Time) string {
	return effectiveStatusAt(now, status, validFrom, validUntil)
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

func validateAccountValidityWindow(validFrom, validUntil *gtime.Time) error {
	if validFrom != nil && validUntil != nil && validUntil.Time.Before(validFrom.Time) {
		return inputerror.New(consts.CodeParamInvalid, "user.valid_until_before_from")
	}
	return nil
}

type fieldPermissionSet map[string]struct{}

func newFieldPermissionSet(values []string) fieldPermissionSet {
	trimmed := make([]string, 0, len(values))
	for _, value := range values {
		value = strings.TrimSpace(value)
		if value != "" {
			trimmed = append(trimmed, value)
		}
	}
	set := make(fieldPermissionSet, len(trimmed))
	for _, value := range trimmed {
		set[value] = struct{}{}
	}
	return set
}

func (s fieldPermissionSet) Allows(code string) bool {
	if _, ok := s["*"]; ok {
		return true
	}
	_, ok := s[code]
	return ok
}

func (s fieldPermissionSet) Mode(resource, field string) string {
	if _, ok := s["*"]; ok {
		return fieldPermissionEditable
	}
	base := resource + "." + field
	if _, ok := s[base+":"+fieldPermissionHidden]; ok {
		return fieldPermissionHidden
	}
	if _, ok := s[base+":"+fieldPermissionReadonly]; ok {
		return fieldPermissionReadonly
	}
	if _, ok := s[base+":"+fieldPermissionEditable]; ok {
		return fieldPermissionEditable
	}
	return defaultFieldPermissionMode(resource, field)
}

func (s fieldPermissionSet) CanView(resource, field string) bool {
	return s.policyFor(resource, field).CanView(resource, field)
}

func (s fieldPermissionSet) CanEdit(resource, field string) bool {
	return s.policyFor(resource, field).CanEdit(resource, field)
}

// Row serialization must not rebuild the entire catalog for every cell.
func (s fieldPermissionSet) policyFor(resource, field string) fieldpolicy.Policy {
	if s.Allows("*") {
		return fieldpolicy.Policy{"*": "editable"}
	}
	p := fieldpolicy.Policy{}
	var include func(string)
	include = func(ref string) {
		if _, seen := p[ref]; seen {
			return
		}
		i := strings.IndexByte(ref, '.')
		if i < 0 {
			return
		}
		p[ref] = s.Mode(ref[:i], ref[i+1:])
		if item, ok := fieldpolicy.FieldFor(ref); ok {
			for _, source := range item.Sources {
				include(source)
			}
		}
	}
	include(resource + "." + field)
	return p
}

func requestedIDsAllowed(requested, allowed []int64) bool {
	allowedSet := make(map[int64]struct{}, len(allowed))
	for _, id := range allowed {
		allowedSet[id] = struct{}{}
	}
	for _, id := range requested {
		if _, ok := allowedSet[id]; !ok {
			return false
		}
	}
	return true
}

func (s fieldPermissionSet) policy() fieldpolicy.Policy {
	p := fieldpolicy.Policy{}
	for code := range s {
		if code == "*" {
			p["*"] = "editable"
			continue
		}
		i := strings.LastIndexByte(code, ':')
		if i < 0 {
			continue
		}
		ref, mode := code[:i], code[i+1:]
		if p[ref] == "hidden" || p[ref] == "readonly" && mode == "editable" {
			continue
		}
		p[ref] = mode
	}
	return p
}
