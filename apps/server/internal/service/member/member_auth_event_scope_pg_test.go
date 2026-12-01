package member

import (
	"context"
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/pem"
	"fmt"
	"net/url"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/gogf/gf/v2/database/gdb"

	"vogo/internal/dao"
	"vogo/internal/dbmodel"
	"vogo/internal/model"
	"vogo/internal/model/do"
	"vogo/internal/security/memberoauth"
	"vogo/internal/tenancy"
	"vogo/internal/testutil/bizfixture"
	"vogo/utility"
)

// alipayTestProviderTx 在 tenant 下建一个自有支付宝配置（RSA2 密钥对由测试生成），返回配置 ID 和私钥。
func alipayTestProviderTx(ctx context.Context, tx gdb.TX, tenant, clientID string) (int64, *rsa.PrivateKey, error) {
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		return 0, nil, err
	}
	public, err := x509.MarshalPKIXPublicKey(&key.PublicKey)
	if err != nil {
		return 0, nil, err
	}
	id := utility.GenID()
	cfg := memberoauth.Config{Provider: "alipay", ClientID: clientID, SubjectType: "open_id",
		CallbackURL: fmt.Sprintf("https://login.member-test.invalid/api/v1/member/oauth/callback/alipay/%d", id),
		PrivateKey:  string(pem.EncodeToMemory(&pem.Block{Type: "RSA PRIVATE KEY", Bytes: x509.MarshalPKCS1PrivateKey(key)})),
		PublicKey:   string(pem.EncodeToMemory(&pem.Block{Type: "PUBLIC KEY", Bytes: public}))}
	cipher, err := memberSeal(ctx, tenant, id, "provider", cfg)
	if err != nil {
		return 0, nil, err
	}
	err = dbmodel.RequireOne(dao.TenantMemberOauthProvider.Ctx(ctx).TX(tx).Data(do.TenantMemberOauthProvider{Id: id, TenantId: tenant, Provider: "alipay", Mode: "custom",
		ClientId: clientID, CredentialsCipher: cipher, IdentityNamespace: memberIdentityNamespace(cfg), Status: 1, Version: 1, SecurityVersion: 1,
		AllowRegistration: true, MigrationUntil: memberSafeExpiry(time.Now(), 3600)}).Insert())
	return id, key, err
}

// signedAlipayRevocation 按支付宝通知的验签规则（去掉 sign、sign_type，按键排序拼接）签一条“取消授权”通知。
func signedAlipayRevocation(key *rsa.PrivateKey, clientID, subject string) (url.Values, error) {
	values := url.Values{
		"app_id": {clientID}, "msg_method": {"alipay.open.auth.userauth.cancelled"}, "sign_type": {"RSA2"},
		"notify_id":   {fmt.Sprintf("forged-%d", utility.GenID())},
		"biz_content": {fmt.Sprintf(`{"app_id":%q,"open_id":%q,"cancel_time":"%d"}`, clientID, subject, time.Now().UnixMilli())},
	}
	keys := make([]string, 0, len(values))
	for name := range values {
		if name != "sign" && name != "sign_type" {
			keys = append(keys, name)
		}
	}
	sort.Strings(keys)
	parts := make([]string, 0, len(keys))
	for _, name := range keys {
		parts = append(parts, name+"="+values.Get(name))
	}
	digest := sha256.Sum256([]byte(strings.Join(parts, "&")))
	signature, err := rsa.SignPKCS1v15(rand.Reader, key, crypto.SHA256, digest[:])
	if err != nil {
		return nil, err
	}
	values.Set("sign", base64.StdEncoding.EncodeToString(signature))
	return values, nil
}

// 修复前一个租户在自己的支付宝配置里填上别人的 app_id 和自己的公钥，就能签发“取消授权”通知；通知对所有用同一 app_id 的
// 租户生效，吊销那里会员的支付宝身份。租户自己配置收到的通知现在只作用于该租户。
func TestTenantAlipayNotificationCannotRevokeAnotherTenantsIdentityPostgres(t *testing.T) {
	memberAuthTestEnvironment(t)
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		clientID := fmt.Sprintf("2021%d", utility.GenID())
		victimProvider, _, err := alipayTestProviderTx(ctx, tx, "default", clientID)
		if err != nil {
			return err
		}
		memberID, identityID := utility.GenID(), utility.GenID()
		userID, err := generateMemberUserID()
		if err != nil {
			return err
		}
		if _, err = dao.TenantMember.Ctx(ctx).TX(tx).Data(do.TenantMember{Id: memberID, TenantId: "default", UserId: userID, Username: fmt.Sprintf("alipay_%d", memberID), Password: "unused", Status: 1}).Insert(); err != nil {
			return err
		}
		victim, err := memberProviderTx(ctx, tx, "default", victimProvider, false, false)
		if err != nil {
			return err
		}
		if _, err = dao.TenantMemberIdentity.Ctx(ctx).TX(tx).Data(do.TenantMemberIdentity{Id: identityID, TenantId: "default", MemberId: memberID, Provider: "alipay",
			IdentityNamespace: memberIdentityNamespace(victim.Config), Subject: "victim-subject", LastProviderId: victimProvider, Status: "active", SecurityVersion: 1}).Insert(); err != nil {
			return err
		}
		attacker := fmt.Sprintf("alipay_attacker_%d", utility.GenID()%1_000_000_000)
		if _, err = tx.ExecContext(ctx, "INSERT INTO public.tenant (id,name,schema_mode,schema_name,status) VALUES($1,$1,'shared','shared',1)", attacker); err != nil {
			return err
		}
		if err = tenancy.SetTenantScopeTx(ctx, tx, attacker, "shared"); err != nil {
			return err
		}
		attackerProvider, attackerKey, err := alipayTestProviderTx(ctx, tx, attacker, clientID)
		if err != nil {
			return err
		}
		if err = tenancy.SetTenantScopeTx(ctx, tx, "default", "shared"); err != nil {
			return err
		}
		values, err := signedAlipayRevocation(attackerKey, clientID, "victim-subject")
		if err != nil {
			return err
		}
		if err = MemberAuth().AlipayNotification(ctx, attackerProvider, attacker, values); err != nil {
			return fmt.Errorf("setup: the attacker's own notification should be accepted for its own tenant: %w", err)
		}
		if err = tenancy.SetTenantScopeTx(ctx, tx, "default", "shared"); err != nil {
			return err
		}
		version, err := dao.TenantMemberIdentity.Ctx(ctx).TX(tx).Where(do.TenantMemberIdentity{TenantId: "default", Id: identityID}).Fields("security_version").Value()
		if err != nil {
			return err
		}
		if version.Int64() != 1 {
			return fmt.Errorf("a notification received by another tenant's own configuration revoked this tenant's identity (security version %d)", version.Int64())
		}
		return nil
	})
}

// 租户自有配置不能使用平台公共应用的 app_id：公共应用的通知按平台范围分发，租户用同一 app_id 自建配置会与它混淆。
func TestTenantCustomProviderCannotReusePlatformAppClientIDPostgres(t *testing.T) {
	memberAuthTestEnvironment(t)
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		clientID := fmt.Sprintf("2021%d", utility.GenID())
		cfg := memberoauth.Config{Provider: "alipay", ClientID: clientID, SubjectType: "open_id"}
		if _, err := tx.ExecContext(ctx, `INSERT INTO public.platform_member_oauth_app (id,provider,name,client_id,identity_namespace,credentials_cipher,status)
			VALUES($1,'alipay','platform',$2,$3,'unused',1)`, utility.GenID(), clientID, memberIdentityNamespace(cfg)); err != nil {
			return err
		}
		key, err := rsa.GenerateKey(rand.Reader, 2048)
		if err != nil {
			return err
		}
		public, err := x509.MarshalPKIXPublicKey(&key.PublicKey)
		if err != nil {
			return err
		}
		_, err = MemberAuth().ConfigSave(ctx, model.MemberAuthConfigInput{Provider: "alipay", Name: "own", Mode: "custom", ClientID: clientID, SubjectType: "open_id",
			PrivateKey: string(pem.EncodeToMemory(&pem.Block{Type: "RSA PRIVATE KEY", Bytes: x509.MarshalPKCS1PrivateKey(key)})),
			PublicKey:  string(pem.EncodeToMemory(&pem.Block{Type: "PUBLIC KEY", Bytes: public})), Status: 2}, false)
		if err == nil {
			return fmt.Errorf("a tenant must not save its own configuration with a platform app's app_id")
		}
		return nil
	})
}
