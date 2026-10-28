package system

import (
	"testing"

	"vogo/internal/security/directory"
)

// 未填写的密钥沿用已保存的值；授权服务或目录服务地址变化后必须重新填写，
// 否则不知道密钥的管理员可以把它发往自己的服务器。
func TestIdentitySecretsAreOnlyKeptForTheSameAuthority(t *testing.T) {
	old := directory.Config{Kind: "ldap", LDAPURL: "ldaps://ldap.example.com", TLSMode: "ldaps", DirectorySecret: "bind-password",
		IssuerURL: "https://id.example.com", Secret: "client-secret"}

	kept, err := inheritIdentitySecrets("ldap", old, directory.Config{Kind: "ldap", LDAPURL: old.LDAPURL, TLSMode: old.TLSMode, IssuerURL: old.IssuerURL})
	if err != nil || kept.DirectorySecret != "bind-password" || kept.Secret != "client-secret" {
		t.Fatalf("unchanged authorities must keep secrets, got %+v err=%v", kept, err)
	}
	if _, err := inheritIdentitySecrets("ldap", old, directory.Config{Kind: "ldap", LDAPURL: "ldap://attacker.example", TLSMode: old.TLSMode, IssuerURL: old.IssuerURL}); err == nil {
		t.Fatal("a new directory URL without the bind password re-entered must be rejected")
	}
	if _, err := inheritIdentitySecrets("oidc", old, directory.Config{Kind: "oidc", LDAPURL: old.LDAPURL, TLSMode: old.TLSMode, IssuerURL: "https://attacker.example"}); err == nil {
		t.Fatal("a new issuer without the client secret re-entered must be rejected")
	}
	replaced, err := inheritIdentitySecrets("ldap", old, directory.Config{Kind: "ldap", LDAPURL: "ldaps://ldap2.example.com", TLSMode: "ldaps", DirectorySecret: "new-password", IssuerURL: old.IssuerURL})
	if err != nil || replaced.DirectorySecret != "new-password" {
		t.Fatalf("re-entered secrets must be accepted, got %+v err=%v", replaced, err)
	}
}
