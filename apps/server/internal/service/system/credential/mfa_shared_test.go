package credential

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/gogf/gf/v2/encoding/gjson"
	"github.com/gogf/gf/v2/os/gtime"

	"vogo/internal/dao"
	"vogo/internal/security/accountmfa"
	"vogo/internal/security/envelope"
)

// 二次验证密钥存成信封并绑定主体：本主体能核对动态码，搬到别的账号或会员主体上解不开。
func TestMfaSecretIsSealedAndBoundToItsSubject(t *testing.T) {
	ctx := context.Background()
	secret, sealed, err := NewMfaSecret(ctx, "tenant-a", 42)
	if err != nil {
		t.Fatal(err)
	}
	if !envelope.IsEnvelope(sealed) || strings.Contains(sealed, accountmfa.EncodeSecret(secret)) {
		t.Fatalf("MFA secret must be stored as an envelope, got %q", sealed)
	}
	code := accountmfa.CodeAt(secret, accountmfa.StepAt(time.Now()))
	subject := MfaSubject{AADTenant: "tenant-a", Id: 42, MfaSecret: sealed}
	data, ok, err := MatchMfaTotp(ctx, subject, code)
	if err != nil || !ok || data[dao.AdminUser.Columns().MfaLastUsedStep] == nil {
		t.Fatalf("own subject must verify its code: data=%v ok=%v err=%v", data, ok, err)
	}
	if len(data) != 1 {
		t.Fatalf("a verified code must only record the used step, got %v", data)
	}
	for _, other := range []MfaSubject{
		{AADTenant: "tenant-a", Id: 43, MfaSecret: sealed},
		{AADTenant: MemberMfaTenant("tenant-a"), Id: 42, MfaSecret: sealed},
	} {
		if _, _, err = MatchMfaTotp(ctx, other, code); err == nil {
			t.Fatalf("a secret copied to %s/%d must not decrypt", other.AADTenant, other.Id)
		}
	}
}

// 恢复码只存哈希，核对通过后从剩余列表里删掉用掉的那个。
func TestMfaRecoveryCodeIsConsumedOnce(t *testing.T) {
	ctx := context.Background()
	_, sealed, err := NewMfaSecret(ctx, "tenant-a", 42)
	if err != nil {
		t.Fatal(err)
	}
	codes, hashesJSON, err := NewMfaRecoveryCodes(ctx, "tenant-a", 42)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(hashesJSON, codes[0]) {
		t.Fatal("recovery codes must be stored only as hashes")
	}
	subject := MfaSubject{AADTenant: "tenant-a", Id: 42, MfaSecret: sealed, MfaEnabledAt: gtime.Now(), MfaRecoveryCodes: gjson.New(hashesJSON)}
	data, usedRecovery, ok, err := MatchMfaCode(ctx, subject, codes[2], true)
	if err != nil || !ok || !usedRecovery {
		t.Fatalf("recovery code must match: ok=%v recovery=%v err=%v", ok, usedRecovery, err)
	}
	remaining := gjson.New(data[dao.AdminUser.Columns().MfaRecoveryCodes]).Var().Strings()
	if len(remaining) != len(codes)-1 {
		t.Fatalf("the used recovery code must be removed, %d left", len(remaining))
	}
	subject.MfaRecoveryCodes = gjson.New(remaining)
	if _, _, ok, err = MatchMfaCode(ctx, subject, codes[2], true); err != nil || ok {
		t.Fatalf("a used recovery code must not match again: ok=%v err=%v", ok, err)
	}
	if _, _, ok, err = MatchMfaCode(ctx, subject, codes[3], false); err != nil || ok {
		t.Fatalf("recovery codes must be rejected when not allowed: ok=%v err=%v", ok, err)
	}
}

// 没有配置加密主密钥时不能开启二次验证，原样返回「未配置主密钥」。
func TestMfaSetupRequiresMasterKey(t *testing.T) {
	envelope.SetLoader(func(context.Context) (envelope.Settings, error) { return envelope.DefaultSettings(), nil })
	t.Cleanup(func() { envelope.SetLoader(nil) })
	ctx := context.Background()
	if _, _, err := NewMfaSecret(ctx, "tenant-a", 42); !errors.Is(err, envelope.ErrMasterKeyMissing) {
		t.Fatalf("MFA secret without a master key = %v, want ErrMasterKeyMissing", err)
	}
	if _, _, err := NewMfaRecoveryCodes(ctx, "tenant-a", 42); !errors.Is(err, envelope.ErrMasterKeyMissing) {
		t.Fatalf("recovery codes without a master key = %v, want ErrMasterKeyMissing", err)
	}
}
