package configcenter

import (
	"context"
	"fmt"
	"testing"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/encoding/gjson"

	"vogo/internal/dao"
	"vogo/internal/model"
	"vogo/internal/model/do"
	"vogo/utility/snowflake"
)

// instanceFixture 是一个已发布 application 命名空间的应用环境，用来观察客户端读取时的实例登记。
type instanceFixture struct {
	tenantID      string
	appID         int64
	environmentID int64
	namespaceID   int64
}

func newInstanceFixture(ctx context.Context, tx gdb.TX, tenantID string) (instanceFixture, error) {
	fx := instanceFixture{tenantID: tenantID, appID: snowflake.GenID(), environmentID: snowflake.GenID(), namespaceID: snowflake.GenID()}
	clusterID, releaseID := snowflake.GenID(), snowflake.GenID()
	err := insertClientFixtures(ctx, tx, []clientFixtureRow{
		{dao.ConfigApp.Table(), do.ConfigApp{Id: fx.appID, TenantId: tenantID, AppId: "instance-test", Name: "instance test", Status: 1}},
		{dao.ConfigEnvironment.Table(), do.ConfigEnvironment{Id: fx.environmentID, TenantId: tenantID, AppId: fx.appID, Code: "DEV", Name: "dev", Status: 1}},
		{dao.ConfigCluster.Table(), do.ConfigCluster{Id: clusterID, TenantId: tenantID, EnvironmentId: fx.environmentID, Code: "default", Name: "default", Status: 1}},
		{dao.ConfigNamespace.Table(), do.ConfigNamespace{Id: fx.namespaceID, TenantId: tenantID, AppId: fx.appID, ClusterId: clusterID, Name: "application", Format: "properties", CurrentReleaseId: releaseID, Status: 1}},
		fx.release(releaseID, 1, "release-1"),
	})
	return fx, err
}

func (fx instanceFixture) release(id int64, version int, releaseKey string) clientFixtureRow {
	return clientFixtureRow{dao.ConfigRelease.Table(), do.ConfigRelease{Id: id, TenantId: fx.tenantID, NamespaceId: fx.namespaceID, ReleaseKey: releaseKey, Version: version, Title: "test", Checksum: "test", Status: "published",
		Snapshot: gjson.New(configCenterSnapshot{"key": {Value: "value", ValueType: "string"}})}}
}

func (fx instanceFixture) identity(keyID string, public bool) model.ConfigCenterClientIdentity {
	return model.ConfigCenterClientIdentity{
		TenantId: fx.tenantID, AppId: fx.appID, AppCode: "instance-test", EnvironmentId: fx.environmentID, KeyId: keyID,
		ManagedAccess: &model.OpenAPIAccess{TenantId: fx.tenantID, Key: keyID, Public: public},
	}
}

func (fx instanceFixture) read(ctx context.Context, tx gdb.TX, identity model.ConfigCenterClientIdentity, clientIP string) error {
	_, err := ConfigCenter().clientConfigInTenant(ctx, tx, identity, model.ConfigCenterClientConfigInput{
		AppCode: identity.AppCode, Namespace: "application", ClientIp: clientIP, Labels: map[string]string{"zone": "a"},
	})
	return err
}

func (fx instanceFixture) count(ctx context.Context, tx gdb.TX, keyID string) (int, error) {
	return dao.ConfigInstance.Ctx(ctx).TX(tx).Where(do.ConfigInstance{TenantId: fx.tenantID, AppId: fx.appID, EnvironmentId: fx.environmentID, KeyId: keyID}).Count()
}

// instanceRowState 读取实例行的物理位置和时间；UPDATE 总会写出新的行版本，ctid 不变说明这次读取没有更新该行。
type instanceRowState struct {
	Ctid       string `json:"ctid"`
	ReleaseKey string `json:"release_key"`
	SeenAgoSec int64  `json:"seen_ago_sec"`
}

func (fx instanceFixture) row(tx gdb.TX, keyID, clientIP string) (instanceRowState, error) {
	var state instanceRowState
	err := tx.GetScan(&state, `SELECT ctid::text AS ctid, release_key, EXTRACT(EPOCH FROM NOW() - last_seen_at)::bigint AS seen_ago_sec
		FROM config_instance WHERE tenant_id=$1 AND app_id=$2 AND environment_id=$3 AND key_id=$4 AND client_ip=$5`,
		fx.tenantID, fx.appID, fx.environmentID, keyID, clientIP)
	return state, err
}

func (fx instanceFixture) ageRow(tx gdb.TX, keyID, clientIP string, seconds int) error {
	_, err := tx.Exec(`UPDATE config_instance SET last_seen_at=NOW() - make_interval(secs => $6) WHERE tenant_id=$1 AND app_id=$2 AND environment_id=$3 AND key_id=$4 AND client_ip=$5`,
		fx.tenantID, fx.appID, fx.environmentID, keyID, clientIP, seconds)
	return err
}

// 公开接口凭地址里的 publicKey 就能调用，换着 IPv6 地址读取也不能往实例表里写行。
func TestClientConfigDoesNotRegisterPublicKeyInstancesPostgres(t *testing.T) {
	withClientTenant(t, func(ctx context.Context, tx gdb.TX, tenantID string) error {
		fx, err := newInstanceFixture(ctx, tx, tenantID)
		if err != nil {
			return err
		}
		public := fx.identity("public-key", true)
		for i := 1; i <= 5; i++ {
			if err := fx.read(ctx, tx, public, fmt.Sprintf("2001:db8::%x", i)); err != nil {
				return err
			}
		}
		if count, err := fx.count(ctx, tx, "public-key"); err != nil || count != 0 {
			t.Errorf("public reads registered %d instance rows (err=%v), want none", count, err)
		}
		if err := fx.read(ctx, tx, fx.identity("token-key", false), "10.0.0.1"); err != nil {
			return err
		}
		if count, err := fx.count(ctx, tx, "token-key"); err != nil || count != 1 {
			t.Errorf("token read registered %d instance rows (err=%v), want 1", count, err)
		}
		return nil
	})
}

// 每个 Token 的实例行数有上限：达到上限后新地址不再登记，已登记的实例照常刷新，其他 Token 不受影响。
func TestClientConfigCapsInstancesPerTokenPostgres(t *testing.T) {
	withClientTenant(t, func(ctx context.Context, tx gdb.TX, tenantID string) error {
		fx, err := newInstanceFixture(ctx, tx, tenantID)
		if err != nil {
			return err
		}
		prefilled := make([]do.ConfigInstance, 0, configInstanceCredentialLimit-1)
		for i := 0; i < configInstanceCredentialLimit-1; i++ {
			prefilled = append(prefilled, do.ConfigInstance{
				Id: snowflake.GenID(), TenantId: tenantID, AppId: fx.appID, EnvironmentId: fx.environmentID, ClusterName: "default", DataCenter: "",
				NamespaceName: "application", KeyId: "token-key", ClientIp: fmt.Sprintf("2001:db8::1:%x", i), ReleaseKey: "release-1",
			})
		}
		if _, err := dao.ConfigInstance.Ctx(ctx).TX(tx).Data(prefilled).Batch(500).Insert(); err != nil {
			return err
		}
		token := fx.identity("token-key", false)
		if err := fx.read(ctx, tx, token, "10.0.0.1"); err != nil {
			return err
		}
		if count, err := fx.count(ctx, tx, "token-key"); err != nil || count != configInstanceCredentialLimit {
			t.Errorf("instance rows below the limit = %d (err=%v), want %d", count, err, configInstanceCredentialLimit)
		}
		for i := 2; i <= 4; i++ {
			if err := fx.read(ctx, tx, token, fmt.Sprintf("10.0.0.%d", i)); err != nil {
				return err
			}
		}
		if count, err := fx.count(ctx, tx, "token-key"); err != nil || count != configInstanceCredentialLimit {
			t.Errorf("instance rows beyond the limit = %d (err=%v), want %d", count, err, configInstanceCredentialLimit)
		}
		if err := fx.ageRow(tx, "token-key", "10.0.0.1", 3600); err != nil {
			return err
		}
		if err := fx.read(ctx, tx, token, "10.0.0.1"); err != nil {
			return err
		}
		if state, err := fx.row(tx, "token-key", "10.0.0.1"); err != nil || state.SeenAgoSec != 0 {
			t.Errorf("a registered instance must keep refreshing at the limit, seen %ds ago (err=%v)", state.SeenAgoSec, err)
		}
		if err := fx.read(ctx, tx, fx.identity("other-token", false), "10.0.0.5"); err != nil {
			return err
		}
		if count, err := fx.count(ctx, tx, "other-token"); err != nil || count != 1 {
			t.Errorf("another token must still register instances, rows=%d (err=%v)", count, err)
		}
		return nil
	})
}

// 同一实例在刷新间隔内重复读取且版本未变时不更新实例行；版本变化或超过间隔后才更新。
func TestClientConfigThrottlesInstanceRefreshPostgres(t *testing.T) {
	withClientTenant(t, func(ctx context.Context, tx gdb.TX, tenantID string) error {
		fx, err := newInstanceFixture(ctx, tx, tenantID)
		if err != nil {
			return err
		}
		token := fx.identity("token-key", false)
		const ip = "2001:db8::1"
		if err := fx.read(ctx, tx, token, ip); err != nil {
			return err
		}
		recent := int(configInstanceRefreshInterval.Seconds()) / 2
		if err := fx.ageRow(tx, "token-key", ip, recent); err != nil {
			return err
		}
		before, err := fx.row(tx, "token-key", ip)
		if err != nil {
			return err
		}
		for i := 0; i < 3; i++ {
			if err := fx.read(ctx, tx, token, ip); err != nil {
				return err
			}
		}
		after, err := fx.row(tx, "token-key", ip)
		if err != nil {
			return err
		}
		if after != before {
			t.Errorf("repeated reads within the refresh interval updated the row: before=%+v after=%+v", before, after)
		}

		// 发布了新版本：立即更新，后台马上能看到实例拿到的版本。
		releaseID := snowflake.GenID()
		if err := insertClientFixtures(ctx, tx, []clientFixtureRow{fx.release(releaseID, 2, "release-2")}); err != nil {
			return err
		}
		if _, err := dao.ConfigNamespace.Ctx(ctx).TX(tx).Where(do.ConfigNamespace{TenantId: tenantID, Id: fx.namespaceID}).Data(do.ConfigNamespace{CurrentReleaseId: releaseID}).Update(); err != nil {
			return err
		}
		if err := fx.read(ctx, tx, token, ip); err != nil {
			return err
		}
		if state, err := fx.row(tx, "token-key", ip); err != nil || state.ReleaseKey != "release-2" || state.SeenAgoSec != 0 {
			t.Errorf("a new release must refresh the row at once, got %+v (err=%v)", state, err)
		}

		stale := int(configInstanceRefreshInterval.Seconds()) * 2
		if err := fx.ageRow(tx, "token-key", ip, stale); err != nil {
			return err
		}
		if err := fx.read(ctx, tx, token, ip); err != nil {
			return err
		}
		if state, err := fx.row(tx, "token-key", ip); err != nil || state.SeenAgoSec != 0 {
			t.Errorf("a read after the refresh interval must refresh last_seen_at, got %+v (err=%v)", state, err)
		}
		return nil
	})
}
