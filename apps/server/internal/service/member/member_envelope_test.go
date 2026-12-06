package member

import (
	"context"
	"errors"
	"testing"

	"vogo/internal/model/entity"
	"vogo/internal/security/envelope"
)

// 第三方凭据、手机号等密文绑定租户、记录编号和用途：搬到别的记录或别的用途上解不开。
func TestMemberSealIsBoundToTenantRecordAndPurpose(t *testing.T) {
	ctx := context.Background()
	sealed, err := memberSeal(ctx, "tenant-a", 1, "login-phone", "+8613800000000")
	if err != nil {
		t.Fatal(err)
	}
	var phone string
	if err = memberOpen(ctx, "tenant-a", 1, "login-phone", sealed, &phone); err != nil || phone != "+8613800000000" {
		t.Fatalf("sealed phone must open for its own record: %q %v", phone, err)
	}
	for _, moved := range []struct {
		tenant  string
		id      int64
		purpose string
	}{{"tenant-b", 1, "login-phone"}, {"tenant-a", 2, "login-phone"}, {"tenant-a", 1, "sms-phone"}} {
		if err := memberOpen(ctx, moved.tenant, moved.id, moved.purpose, sealed, &phone); !hasErrorKey(err, "member_auth.member_auth_unavailable") {
			t.Fatalf("cipher moved to %+v must not open, got %v", moved, err)
		}
	}
}

// 短信验证码校验值绑定租户、用途、挑战编号和世代：同一个验证码换到别的挑战上不能通过。
func TestMemberSMSMACIsBoundToItsChallenge(t *testing.T) {
	ctx := context.Background()
	challenge := entity.TenantMemberSmsChallenge{Id: 1, TenantId: "tenant-a", PhoneHash: "phone", Purpose: "login", Generation: 1}
	mac, err := memberSMSMAC(ctx, challenge, "012345")
	if err != nil {
		t.Fatal(err)
	}
	for _, change := range []func(*entity.TenantMemberSmsChallenge){
		func(c *entity.TenantMemberSmsChallenge) { c.TenantId = "tenant-b" },
		func(c *entity.TenantMemberSmsChallenge) { c.Purpose = "bind_phone" },
		func(c *entity.TenantMemberSmsChallenge) { c.Id = 2 },
		func(c *entity.TenantMemberSmsChallenge) { c.Generation = 2 },
	} {
		other := challenge
		change(&other)
		replayed, err := memberSMSMAC(ctx, other, "012345")
		if err != nil {
			t.Fatal(err)
		}
		if replayed == mac {
			t.Fatalf("OTP replay accepted for challenge %+v", other)
		}
	}
}

// 手机号哈希按租户区分、同样输入结果不变（能按号码查到人）；子密钥标识固定为 16 位十六进制，能写进 key_version 列。
func TestMemberPhoneHashIsStablePerTenant(t *testing.T) {
	ctx := context.Background()
	first, err := memberPhoneHash(ctx, "tenant-a", "+8613800000000")
	if err != nil {
		t.Fatal(err)
	}
	again, _ := memberPhoneHash(ctx, "tenant-a", "+8613800000000")
	otherTenant, _ := memberPhoneHash(ctx, "tenant-b", "+8613800000000")
	if first != again || first == otherTenant || len(first) != 64 {
		t.Fatalf("phone hash must be stable per tenant and fit varchar(64): %q %q %q", first, again, otherTenant)
	}
	version, err := memberPhoneKeyVersion(ctx)
	if err != nil {
		t.Fatal(err)
	}
	versionAgain, _ := memberPhoneKeyVersion(ctx)
	if len(version) != 2*memberKeyVersionBytes || version != versionAgain {
		t.Fatalf("key version must be a stable %d-character value, got %q %q", 2*memberKeyVersionBytes, version, versionAgain)
	}
}

// 未配置加密主密钥时，会员手机号登录和第三方凭据保存原样报「未配置主密钥」，提示去配置。
func TestMemberAuthReportsMissingMasterKey(t *testing.T) {
	envelope.SetLoader(func(context.Context) (envelope.Settings, error) { return envelope.DefaultSettings(), nil })
	t.Cleanup(func() { envelope.SetLoader(nil) })
	ctx := context.Background()
	_, sealErr := memberSeal(ctx, "tenant-a", 1, "provider", map[string]string{"clientSecret": "secret"})
	_, hashErr := memberPhoneHash(ctx, "tenant-a", "+8613800000000")
	_, versionErr := memberPhoneKeyVersion(ctx)
	for name, err := range map[string]error{"seal": sealErr, "phone hash": hashErr, "key version": versionErr} {
		if !errors.Is(err, envelope.ErrMasterKeyMissing) {
			t.Fatalf("%s must report the missing master key, got %v", name, err)
		}
	}
}
