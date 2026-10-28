// Package passwordcheck 校验登录密码，并让账号不存在时的耗时与真实校验一致。
package passwordcheck

import (
	"sync"

	"golang.org/x/crypto/bcrypt"
)

// equalizerHash 与真实密码使用相同代价，只用于在没有可比对的哈希时消耗同样的时间。
var equalizerHash = sync.OnceValue(func() []byte {
	hash, err := bcrypt.GenerateFromPassword([]byte("vogo-login-timing-equalizer"), bcrypt.DefaultCost)
	if err != nil {
		panic(err)
	}
	return hash
})

// Matches 判断密码是否与哈希一致；哈希为空（账号不存在或没有本地密码）时同样执行一次 bcrypt 并返回 false。
func Matches(hash, password string) bool {
	if hash == "" {
		_ = bcrypt.CompareHashAndPassword(equalizerHash(), []byte(password))
		return false
	}
	return bcrypt.CompareHashAndPassword([]byte(hash), []byte(password)) == nil
}
