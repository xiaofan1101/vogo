package system

import (
	"context"
	"crypto/rand"
	"math/big"
)

// TemporaryPasswordLength 是平台为用户生成的临时密码长度；租户要求的最小长度更长时按最小长度生成。
const TemporaryPasswordLength = 16

// 临时密码字符集：去掉容易看错的 0/O、1/l/I，特殊字符只用常见键盘符号。
const (
	temporaryPasswordUpper   = "ABCDEFGHJKLMNPQRSTUVWXYZ"
	temporaryPasswordLower   = "abcdefghijkmnopqrstuvwxyz"
	temporaryPasswordDigits  = "23456789"
	temporaryPasswordSpecial = "!@#$%^&*-_=+?"
)

// GenerateTemporaryPassword 用加密随机数生成一个满足 ctx 所属租户密码规则的临时密码：
// 大写、小写、数字、特殊字符各至少一个，长度取 TemporaryPasswordLength 与租户最小长度中较大的一个。
func GenerateTemporaryPassword(ctx context.Context) (string, error) {
	length := max(TemporaryPasswordLength, passwordPolicyFromContext(ctx).MinLength)
	sets := []string{temporaryPasswordUpper, temporaryPasswordLower, temporaryPasswordDigits, temporaryPasswordSpecial}
	all := temporaryPasswordUpper + temporaryPasswordLower + temporaryPasswordDigits + temporaryPasswordSpecial
	chars := make([]byte, 0, length)
	for _, set := range sets {
		c, err := randomChar(set)
		if err != nil {
			return "", err
		}
		chars = append(chars, c)
	}
	for len(chars) < length {
		c, err := randomChar(all)
		if err != nil {
			return "", err
		}
		chars = append(chars, c)
	}
	// 打乱顺序，让必选字符不总在开头。
	for i := len(chars) - 1; i > 0; i-- {
		n, err := rand.Int(rand.Reader, big.NewInt(int64(i+1)))
		if err != nil {
			return "", err
		}
		j := int(n.Int64())
		chars[i], chars[j] = chars[j], chars[i]
	}
	password := string(chars)
	if err := Auth().ValidatePassword(ctx, password); err != nil {
		return "", err
	}
	return password, nil
}

func randomChar(set string) (byte, error) {
	n, err := rand.Int(rand.Reader, big.NewInt(int64(len(set))))
	if err != nil {
		return 0, err
	}
	return set[n.Int64()], nil
}
