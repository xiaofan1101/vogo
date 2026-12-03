package dbmigrate

import (
	"strings"
	"testing"
)

// 参考值由 Python hashlib.pbkdf2_hmac / hmac 按 RFC 5802 与 PostgreSQL 的摘要格式独立算出。
func TestScramVerifierMatchesReference(t *testing.T) {
	salt := make([]byte, 16)
	for i := range salt {
		salt[i] = byte(i)
	}
	want := "SCRAM-SHA-256$4096:AAECAwQFBgcICQoLDA0ODw==$zHCdol2044/ZyWzPLi7oxApCkamKw9Z+E4U/QApd/5Y=:dd5peBOitVnLNFu7VmwP+HiDaaw4OUCv396eVCWhYiE="

	got, err := scramVerifier("pencil", salt)

	if err != nil || got != want {
		t.Fatalf("scramVerifier() = %q, %v; want %q", got, err, want)
	}
}

func TestRoleVerifiersRejectUnusablePasswords(t *testing.T) {
	for name, password := range map[string]string{"empty": "", "non-ascii": "密码123", "control char": "abc\n"} {
		t.Run(name, func(t *testing.T) {
			_, err := roleVerifiers([]RolePassword{{Role: "vogo_app", Password: password}})
			if err == nil || !strings.Contains(err.Error(), "vogo_app") || (password != "" && strings.Contains(err.Error(), password)) {
				t.Fatalf("roleVerifiers() error = %v; want an error naming the role", err)
			}
		})
	}
	verifiers, err := roleVerifiers([]RolePassword{{Role: "vogo_app", Password: "pencil"}})
	if err != nil || len(verifiers) != 1 || strings.Contains(verifiers[0], "pencil") {
		t.Fatalf("roleVerifiers() = %v, %v; want one verifier without the plain password", verifiers, err)
	}
}
