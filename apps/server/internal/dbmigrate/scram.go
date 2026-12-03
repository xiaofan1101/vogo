package dbmigrate

import (
	"crypto/hmac"
	"crypto/pbkdf2"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"fmt"
)

// scramIterations 与 PostgreSQL 默认的 scram_iterations 相同。
const scramIterations = 4096

const scramSaltBytes = 16

// scramVerifier 在本地算出 PostgreSQL 的 SCRAM-SHA-256 口令摘要（与 psql 的 \password 相同的做法），
// ALTER ROLE 只发送摘要，明文密码不会出现在数据库日志或 pg_stat_statements 里。
// 密码限定为可打印 ASCII，PostgreSQL 对它做 SASLprep 后不变，算出的摘要与服务端一致。
func scramVerifier(password string, salt []byte) (string, error) {
	salted, err := pbkdf2.Key(sha256.New, password, salt, scramIterations, sha256.Size)
	if err != nil {
		return "", fmt.Errorf("计算口令摘要失败: %w", err)
	}
	clientKey := hmacSHA256(salted, "Client Key")
	storedKey := sha256.Sum256(clientKey)
	serverKey := hmacSHA256(salted, "Server Key")
	encode := base64.StdEncoding.EncodeToString
	return fmt.Sprintf("SCRAM-SHA-256$%d:%s$%s:%s",
		scramIterations, encode(salt), encode(storedKey[:]), encode(serverKey)), nil
}

func newScramVerifier(password string) (string, error) {
	salt := make([]byte, scramSaltBytes)
	if _, err := rand.Read(salt); err != nil {
		return "", fmt.Errorf("生成口令盐失败: %w", err)
	}
	return scramVerifier(password, salt)
}

func hmacSHA256(key []byte, message string) []byte {
	mac := hmac.New(sha256.New, key)
	mac.Write([]byte(message))
	return mac.Sum(nil)
}
