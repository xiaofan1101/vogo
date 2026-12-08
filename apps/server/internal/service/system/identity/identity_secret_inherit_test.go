package identity

import (
	"testing"

	"vogo/internal/security/directory"
)

// 未填写的密钥沿用已保存的值；密钥发往的地址（授权服务、目录服务、LDAP 地址及加密方式）变化后必须重新填写，
// 否则不知道密钥的管理员可以把它发往自己的服务器。
func TestIdentitySecretsAreOnlyKeptForTheSameAuthority(t *testing.T) {
	ldap := directory.Config{Kind: "ldap", LDAPURL: "ldaps://ldap.example.com", TLSMode: "ldaps", Secret: "bind-password"}
	kept, err := inheritIdentitySecrets("ldap", ldap, directory.Config{Kind: "ldap", LDAPURL: ldap.LDAPURL, TLSMode: ldap.TLSMode})
	if err != nil || kept.Secret != "bind-password" {
		t.Fatalf("an unchanged directory must keep the bind password, got %+v err=%v", kept, err)
	}
	if _, err := inheritIdentitySecrets("ldap", ldap, directory.Config{Kind: "ldap", LDAPURL: "ldaps://attacker.example", TLSMode: ldap.TLSMode}); err == nil {
		t.Fatal("a new LDAP address without the bind password re-entered must be rejected")
	}
	if _, err := inheritIdentitySecrets("ldap", ldap, directory.Config{Kind: "ldap", LDAPURL: ldap.LDAPURL, TLSMode: "none"}); err == nil {
		t.Fatal("dropping LDAP encryption without the bind password re-entered must be rejected")
	}
	replaced, err := inheritIdentitySecrets("ldap", ldap, directory.Config{Kind: "ldap", LDAPURL: "ldaps://ldap2.example.com", TLSMode: "ldaps", Secret: "new-password"})
	if err != nil || replaced.Secret != "new-password" {
		t.Fatalf("re-entered secrets must be accepted, got %+v err=%v", replaced, err)
	}

	okta := directory.Config{Kind: "okta", IssuerURL: "https://corp.okta.com", Secret: "client-secret", DirectorySecret: "ssws-token"}
	if _, err := inheritIdentitySecrets("okta", okta, directory.Config{Kind: "okta", IssuerURL: "https://attacker.example", Secret: "anything"}); err == nil {
		t.Fatal("a new issuer without the directory token re-entered must be rejected")
	}
	if _, err := inheritIdentitySecrets("okta", okta, directory.Config{Kind: "okta", IssuerURL: "https://attacker.example", DirectorySecret: "anything"}); err == nil {
		t.Fatal("a new issuer without the client secret re-entered must be rejected")
	}
	kept, err = inheritIdentitySecrets("okta", okta, directory.Config{Kind: "okta", IssuerURL: okta.IssuerURL})
	if err != nil || kept.Secret != "client-secret" || kept.DirectorySecret != "ssws-token" {
		t.Fatalf("an unchanged issuer must keep both secrets, got %+v err=%v", kept, err)
	}
}
