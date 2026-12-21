package member

import (
	"context"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/pem"
	"fmt"
	"testing"
	"time"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/os/gtime"

	"vogo/internal/dao"
	"vogo/internal/library/memberoauth"
	"vogo/internal/library/pgmodel"
	"vogo/internal/library/tenancy"
	"vogo/internal/model"
	"vogo/internal/model/do"
	"vogo/internal/model/entity"
	"vogo/internal/test/bizfixture"
	"vogo/utility/snowflake"
)

// 同一身份的撤销通知在原记录上推进时间。清理 180 天前的审计记录时不能一并删掉最近更新的撤销时间。
func TestMemberRevocationRetentionUsesLatestEventPostgres(t *testing.T) {
	memberAuthTestEnvironment(t)
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, _ bizfixture.Fixture) error {
		const tenant = "default"
		p, err := memberAuthTestProvider(ctx, tx, "alipay")
		if err != nil {
			return err
		}
		old := time.Now().Add(-181 * 24 * time.Hour)
		recent := time.Now().Add(-time.Minute)
		for _, subject := range []string{"still-expired", "renewed"} {
			event := memberUpstreamEvent{Subject: subject, Kind: "consent-revoked", At: old}
			if err := memberStoreEventWatermarkTx(ctx, tx, tenant, p.Config, event); err != nil {
				return err
			}
			hash, err := memberEventSubjectHash(ctx, p.Config, subject)
			if err != nil {
				return err
			}
			if err := pgmodel.RequireOne(dao.TenantMemberIdentityEvent.Ctx(ctx).TX(tx).Where(do.TenantMemberIdentityEvent{
				TenantId: tenant, IdentityId: 0, Provider: p.Config.Provider, Action: "consent_watermark", ResultCode: hash,
			}).Data(do.TenantMemberIdentityEvent{CreatedAt: gtime.New(old)}).Update()); err != nil {
				return err
			}
			if subject == "renewed" {
				event.At = recent
				if err := memberStoreEventWatermarkTx(ctx, tx, tenant, p.Config, event); err != nil {
					return err
				}
			}
		}
		if err := NewMemberAuthService().cleanupAuth(ctx, tenant); err != nil {
			return err
		}
		flow := entity.TenantMemberOauthFlow{TenantId: tenant, CreatedAt: gtime.New(old.Add(-time.Minute))}
		if err := memberCheckEventWatermarkTx(ctx, tx, flow, p.Config, "still-expired"); err != nil {
			return fmt.Errorf("expired consent watermark was retained: %w", err)
		}
		flow.CreatedAt = gtime.New(recent.Add(-time.Minute))
		if err := memberCheckEventWatermarkTx(ctx, tx, flow, p.Config, "renewed"); !hasErrorKey(err, "member_auth.authorization_revoked") {
			t.Fatalf("recent revocation must survive cleanup: %v", err)
		}
		return nil
	})
}

// platformAlipayAppTx 由平台建一个支付宝公共应用（RSA2 密钥对由测试生成），授权给默认租户，再让默认租户启用它作为登录方式。
// 返回公共应用编号、租户的登录配置和签通知用的私钥。
func platformAlipayAppTx(ctx context.Context, tx gdb.TX, clientID string) (int64, memberResolvedProvider, *rsa.PrivateKey, error) {
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		return 0, memberResolvedProvider{}, nil, err
	}
	public, err := x509.MarshalPKIXPublicKey(&key.PublicKey)
	if err != nil {
		return 0, memberResolvedProvider{}, nil, err
	}
	appID, err := NewMemberAuthService().ConfigCreate(ctx, model.MemberAuthConfigCreateInput{Provider: "alipay", Name: "platform alipay", ClientID: clientID, SubjectType: "open_id",
		PrivateKey: string(pem.EncodeToMemory(&pem.Block{Type: "RSA PRIVATE KEY", Bytes: x509.MarshalPKCS1PrivateKey(key)})),
		PublicKey:  string(pem.EncodeToMemory(&pem.Block{Type: "PUBLIC KEY", Bytes: public})), Status: 1}, true)
	if err != nil {
		return 0, memberResolvedProvider{}, nil, err
	}
	if err = NewMemberAuthService().GrantApp(ctx, appID, "default", true); err != nil {
		return 0, memberResolvedProvider{}, nil, err
	}
	providerID, err := NewMemberAuthService().ConfigCreate(ctx, model.MemberAuthConfigCreateInput{Provider: "alipay", Mode: "platform", PlatformAppID: appID, Status: 1, MigrationDays: 7}, false)
	if err != nil {
		return 0, memberResolvedProvider{}, nil, err
	}
	p, err := memberProviderTx(ctx, tx, "default", providerID, true, false)
	return appID, p, key, err
}

// 平台支付宝公共应用收到「取消授权」通知（scope=platform）：通知按平台范围分发到每个租户，用这个应用登录的同一支付宝账号的身份
// security_version 加 1（已发的会话随之失效），还没完成的同账号授权流程改成 failed；别的账号不受影响。同一条通知重发时
// 按回执去重，身份不再被改一次。
func TestPlatformAlipayRevocationReachesTenantIdentitiesAndPendingFlowsPostgres(t *testing.T) {
	memberAuthTestEnvironment(t)
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, _ bizfixture.Fixture) error {
		clientID := fmt.Sprintf("2021%d", snowflake.GenID())
		appID, p, key, err := platformAlipayAppTx(ctx, tx, clientID)
		if err != nil {
			return err
		}
		const revoked, bystander = "2088-revoked-subject", "2088-other-subject"
		identities := map[string]entity.TenantMemberIdentity{}
		flows := map[string]memberFlowFixture{}
		for _, subject := range []string{revoked, bystander} {
			m, err := memberCreatePasswordlessTx(ctx, tx, "default", "alipay", "", memberLegalAcceptance{})
			if err != nil {
				return err
			}
			if identities[subject], err = memberAttachExternalTx(ctx, tx, "default", m, p, memberoauth.Identity{Subject: subject}, gtime.Now()); err != nil {
				return err
			}
			// 通知到达前已向支付宝换到身份、还没完成登录的流程。
			if flows[subject], err = insertMemberFlowTx(ctx, tx, p, "verified", memberFlowPrivate{Identity: memberoauth.Identity{Subject: subject}}, 0); err != nil {
				return err
			}
		}
		values, err := signedAlipayRevocation(key, clientID, revoked)
		if err != nil {
			return err
		}
		for range 2 {
			if err = NewMemberAuthService().AlipayNotification(ctx, appID, "platform", values); err != nil {
				return err
			}
			// 平台范围的通知逐个进入每个租户的数据范围，之后的查询回到默认租户。
			if err = tenancy.SetTenantScopeTx(ctx, tx, "default"); err != nil {
				return err
			}
			row, err := memberIdentityRowTx(ctx, tx, identities[revoked].Id)
			if err != nil {
				return err
			}
			if row.Status != "active" || row.SecurityVersion != identities[revoked].SecurityVersion+1 {
				t.Fatalf("revoked consent must bump the identity once: status=%s version=%d", row.Status, row.SecurityVersion)
			}
		}
		row, err := memberIdentityRowTx(ctx, tx, identities[bystander].Id)
		if err != nil {
			return err
		}
		if row.SecurityVersion != identities[bystander].SecurityVersion {
			t.Fatal("revoking one Alipay account changed another account's identity")
		}
		for subject, want := range map[string]string{revoked: "failed", bystander: "verified"} {
			flow, err := memberFlowRowTx(ctx, tx, flows[subject].id)
			if err != nil {
				return err
			}
			if flow.Status != want {
				t.Fatalf("pending flow of %s: status %s, want %s", subject, flow.Status, want)
			}
		}
		receipts, err := dao.TenantMemberIdentityEvent.Ctx(ctx).TX(tx).Where(do.TenantMemberIdentityEvent{TenantId: "default", IdentityId: identities[revoked].Id, Action: "upstream_event"}).Count()
		if err != nil {
			return err
		}
		if receipts != 1 {
			t.Fatalf("upstream event receipts: got %d want 1", receipts)
		}
		return nil
	})
}

// 同一支付宝账号先后两次取消授权：水位推进到较晚的那次，期间开始的授权不能再用；迟到的较早通知不把水位往回拨。
func TestRevocationWatermarkOnlyMovesForwardPostgres(t *testing.T) {
	memberAuthTestEnvironment(t)
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, _ bizfixture.Fixture) error {
		p, err := memberAuthTestProvider(ctx, tx, "alipay")
		if err != nil {
			return err
		}
		const subject = "2088-watermark-subject"
		first := time.Now().Add(-10 * time.Minute)
		later := first.Add(5 * time.Minute)
		watermark := func() (time.Time, error) {
			hash, err := memberEventSubjectHash(ctx, p.Config, subject)
			if err != nil {
				return time.Time{}, err
			}
			value, err := dao.TenantMemberIdentityEvent.Ctx(ctx).TX(tx).Where(do.TenantMemberIdentityEvent{TenantId: "default", IdentityId: 0, Provider: "alipay",
				Action: "consent_watermark", ResultCode: hash}).Value("event_at")
			if err != nil {
				return time.Time{}, err
			}
			return value.Time(), nil
		}
		// 第一次取消授权之后、第二次之前开始的授权流程。
		between := entity.TenantMemberOauthFlow{TenantId: "default", CreatedAt: gtime.New(first.Add(time.Minute))}
		for _, step := range []struct {
			at   time.Time
			want time.Time
		}{{first, first}, {later, later}, {first.Add(-time.Minute), later}} {
			if err = memberStoreEventWatermarkTx(ctx, tx, "default", p.Config, memberUpstreamEvent{ID: "event", Subject: subject, Kind: "consent-revoked", At: step.at}); err != nil {
				return err
			}
			got, err := watermark()
			if err != nil {
				return err
			}
			if diff := got.Sub(step.want); diff > time.Millisecond || diff < -time.Millisecond {
				t.Fatalf("watermark after an event at %s: got %s want %s", step.at, got, step.want)
			}
		}
		if err = memberCheckEventWatermarkTx(ctx, tx, between, p.Config, subject); !hasErrorKey(err, "member_auth.authorization_revoked") {
			t.Fatalf("an authorization started before the latest revocation was accepted: %v", err)
		}
		return nil
	})
}
