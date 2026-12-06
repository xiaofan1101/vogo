package passwordreset

import (
	"context"
	"errors"
	"testing"
	"time"

	"vogo/internal/security/envelope"
)

// 未配置加密主密钥时，找回密码的各步骤都原样返回「未配置主密钥」，提示去配置，不报笼统的「不可用」，也不碰 Redis。
func TestCodeStepsReportMissingMasterKey(t *testing.T) {
	envelope.SetLoader(func(context.Context) (envelope.Settings, error) { return envelope.DefaultSettings(), nil })
	t.Cleanup(func() { envelope.SetLoader(nil) })
	ctx := context.Background()
	subject := Subject{Realm: RealmMember, TenantID: "default", Account: "member"}
	_, issueErr := Issue(ctx, subject, 1)
	for name, err := range map[string]error{
		"reserve": Reserve(ctx, subject),
		"issue":   issueErr,
		"verify":  Verify(ctx, subject, 1, "123456"),
		"consume": Consume(ctx, subject, 1, "123456"),
		"limitIP": LimitIP(ctx, RealmMember, "send", 1, time.Minute),
	} {
		if !errors.Is(err, envelope.ErrMasterKeyMissing) {
			t.Fatalf("%s must report the missing master key, got %v", name, err)
		}
	}
}

// Redis 键名里的账号摘要和验证码校验值用不同的签名子密钥：同样的字段在两个用途下结果不同。
func TestSubjectDigestAndCodeMACUseSeparateSigningKeys(t *testing.T) {
	ctx := context.Background()
	subject := Subject{Realm: RealmMember, TenantID: "default", Account: "member"}
	digest, err := subjectDigest(ctx, subject)
	if err != nil {
		t.Fatal(err)
	}
	sameFields, err := mac(ctx, codePurpose, subject.Realm, subject.TenantID, subject.Account)
	if err != nil {
		t.Fatal(err)
	}
	if digest == sameFields || len(digest) != 64 {
		t.Fatalf("subject digest must be a 64-character hex value from its own signing key, got %q", digest)
	}
}
