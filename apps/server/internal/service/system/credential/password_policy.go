package credential

import (
	"context"
	"unicode"

	"golang.org/x/crypto/bcrypt"

	"vogo/internal/consts"
	"vogo/internal/library/i18n"
	"vogo/internal/library/inputerror"
	systemconfig "vogo/internal/service/system/config"
)

// HashPassword 对密码进行 bcrypt 哈希
func HashPassword(password string) (string, error) {
	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	return string(hash), err
}

// VerifyPassword 校验明文密码与 bcrypt 哈希是否匹配。
func VerifyPassword(hash, password string) error {
	if err := bcrypt.CompareHashAndPassword([]byte(hash), []byte(password)); err != nil {
		return inputerror.New(consts.CodePasswordWrong, "auth.old_password_incorrect")
	}
	return nil
}

func ValidatePassword(ctx context.Context, password string) error {
	return ValidatePasswordPolicy(password, passwordPolicyFromContext(ctx))
}

// maxPasswordBytes bcrypt 只接受 72 字节以内的密码。
const maxPasswordBytes = 72

type PasswordPolicy struct {
	MinLength        int
	RequireUppercase bool
	RequireLowercase bool
	RequireNumber    bool
	RequireSpecial   bool
}

func passwordPolicyError(key string, params ...i18n.Params) error {
	return inputerror.Invalid(key, params...)
}

func passwordPolicyFromContext(ctx context.Context) PasswordPolicy {
	return PasswordPolicy{
		MinLength:        systemconfig.Config().RuntimeInt(ctx, "security.password.minLength", 8),
		RequireUppercase: systemconfig.Config().RuntimeBool(ctx, "security.password.requireUppercase", false),
		RequireLowercase: systemconfig.Config().RuntimeBool(ctx, "security.password.requireLowercase", false),
		RequireNumber:    systemconfig.Config().RuntimeBool(ctx, "security.password.requireNumber", false),
		RequireSpecial:   systemconfig.Config().RuntimeBool(ctx, "security.password.requireSpecial", false),
	}
}

func ValidatePasswordPolicy(password string, policy PasswordPolicy) error {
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
