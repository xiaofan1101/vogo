package configcenter

import (
	"context"
	"errors"
	"os"
	"strconv"
	"strings"
	"testing"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/encoding/gjson"
	"github.com/gogf/gf/v2/frame/g"

	"vogo/internal/bizctx"
	"vogo/internal/dao"
	"vogo/internal/model"
	"vogo/internal/model/do"
	"vogo/internal/tenancy"
	"vogo/internal/testutil/pgtest"
	"vogo/utility"
)

type clientFixtureRow struct {
	table string
	data  any
}

// withClientTenant 建一个临时租户并在其租户事务里运行测试，结束时回滚夹具并删除租户。
func withClientTenant(t *testing.T, run func(ctx context.Context, tx gdb.TX, tenantID string) error) {
	t.Helper()
	if os.Getenv(pgtest.RunDBTestsEnv) != "1" {
		t.Skip("set VOGO_RUN_DB_TESTS=1 and VOGO_PG_INTEGRATION_DSN to run PostgreSQL regression tests")
	}
	restore, err := pgtest.ConfigureGoFrameDefaultFromEnv()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := restore(); err != nil {
			t.Error(err)
		}
	})
	tenantID := "cfg_client_" + strconv.FormatInt(utility.GenID(), 10)
	ctx := bizctx.WithValues(context.Background(), bizctx.Values{TenantID: tenantID})
	if _, err := g.DB().Exec(ctx, `INSERT INTO public.tenant (id, name) VALUES ($1, $2)`, tenantID, "config client regression"); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if _, err := g.DB().Exec(context.Background(), "DELETE FROM public.tenant WHERE id=$1", tenantID); err != nil {
			t.Error(err)
		}
	})
	rollback := errors.New("rollback config client fixtures")
	err = tenancy.Service().WithTenantContext(ctx, tenantID, func(ctx context.Context, tx gdb.TX) error {
		if err := run(ctx, tx, tenantID); err != nil {
			return err
		}
		return rollback
	})
	if !errors.Is(err, rollback) {
		t.Errorf("config client fixtures: %v", err)
	}
}

func insertClientFixtures(ctx context.Context, tx gdb.TX, rows []clientFixtureRow) error {
	for _, row := range rows {
		if _, err := tx.Model(row.table).Ctx(ctx).Data(row.data).Insert(); err != nil {
			return err
		}
	}
	return nil
}

// 长轮询每 500ms 检查一次全部订阅；每轮查询次数必须是常数，不能随订阅的命名空间数增长。
func TestClientNotificationStateQueryCountIsIndependentOfNamespacesPostgres(t *testing.T) {
	withClientTenant(t, func(ctx context.Context, tx gdb.TX, tenantID string) error {
		appID, sourceAppID, environmentID, sourceEnvironmentID, clusterID, sourceClusterID := utility.GenID(), utility.GenID(), utility.GenID(), utility.GenID(), utility.GenID(), utility.GenID()
		localNames := []string{"application", "ns-1", "ns-2", "ns-3", "ns-4"}
		namespaceIDs := map[string]int64{}
		rows := []clientFixtureRow{
			{dao.ConfigApp.Table(), do.ConfigApp{Id: appID, TenantId: tenantID, AppId: "notify-test", Name: "notify test", Status: 1}},
			{dao.ConfigApp.Table(), do.ConfigApp{Id: sourceAppID, TenantId: tenantID, AppId: "notify-source", Name: "notify source", Status: 1}},
			{dao.ConfigEnvironment.Table(), do.ConfigEnvironment{Id: environmentID, TenantId: tenantID, AppId: appID, Code: "DEV", Name: "dev", Status: 1}},
			{dao.ConfigEnvironment.Table(), do.ConfigEnvironment{Id: sourceEnvironmentID, TenantId: tenantID, AppId: sourceAppID, Code: "DEV", Name: "dev", Status: 1}},
			{dao.ConfigCluster.Table(), do.ConfigCluster{Id: clusterID, TenantId: tenantID, EnvironmentId: environmentID, Code: "default", Name: "default", Status: 1}},
			{dao.ConfigCluster.Table(), do.ConfigCluster{Id: sourceClusterID, TenantId: tenantID, EnvironmentId: sourceEnvironmentID, Code: "default", Name: "default", Status: 1}},
		}
		for _, name := range localNames {
			namespaceIDs[name] = utility.GenID()
			rows = append(rows, clientFixtureRow{dao.ConfigNamespace.Table(), do.ConfigNamespace{Id: namespaceIDs[name], TenantId: tenantID, AppId: appID, ClusterId: clusterID, Name: name, Format: "properties", Status: 1}})
		}
		// application 同时有本地命名空间和共享关联，最新通知取两者中较大的 ID。
		sharedID := utility.GenID()
		rows = append(rows,
			clientFixtureRow{dao.ConfigNamespace.Table(), do.ConfigNamespace{Id: sharedID, TenantId: tenantID, AppId: sourceAppID, ClusterId: sourceClusterID, Name: "common", Format: "properties", IsPublic: true, Status: 1}},
			clientFixtureRow{dao.ConfigNamespaceLink.Table(), do.ConfigNamespaceLink{Id: utility.GenID(), TenantId: tenantID, TargetClusterId: clusterID, SourceNamespaceId: sharedID, NamespaceName: "application", Status: 1}},
			clientFixtureRow{dao.ConfigNamespaceLink.Table(), do.ConfigNamespaceLink{Id: utility.GenID(), TenantId: tenantID, TargetClusterId: clusterID, SourceNamespaceId: sharedID, NamespaceName: "linked-only", Status: 1}},
		)
		message := func(namespaceID int64, name string) (int64, clientFixtureRow) {
			id := utility.GenID()
			return id, clientFixtureRow{dao.ConfigReleaseMessage.Table(), do.ConfigReleaseMessage{Id: id, TenantId: tenantID, AppId: appID, EnvironmentId: environmentID, ClusterId: clusterID, NamespaceId: namespaceID, NamespaceName: name, ReleaseId: utility.GenID()}}
		}
		_, localMessage := message(namespaceIDs["application"], "application")
		ns1Old, ns1OldMessage := message(namespaceIDs["ns-1"], "ns-1")
		ns1Latest, ns1LatestMessage := message(namespaceIDs["ns-1"], "ns-1")
		sharedLatest, sharedMessage := message(sharedID, "common")
		rows = append(rows, localMessage, ns1OldMessage, ns1LatestMessage, sharedMessage)
		if err := insertClientFixtures(ctx, tx, rows); err != nil {
			return err
		}

		identity := model.ConfigCenterClientIdentity{TenantId: tenantID, AppId: appID, AppCode: "notify-test", EnvironmentId: environmentID}
		all := []model.ConfigCenterClientNotification{
			{NamespaceName: "application", NotificationId: -1},
			{NamespaceName: "ns-1", NotificationId: ns1Old},
			{NamespaceName: "ns-2", NotificationId: -1},
			{NamespaceName: "ns-3", NotificationId: -1},
			{NamespaceName: "ns-4", NotificationId: -1},
			{NamespaceName: "linked-only", NotificationId: sharedLatest},
		}
		// 绑定事务的查询使用事务自身的 ctx，需要在嵌套事务（保存点）里换成捕获 SQL 的 ctx；两次对比的保存点语句数量相同。
		catch := func(notifications []model.ConfigCenterClientNotification) ([]string, []model.ConfigCenterClientNotification, error) {
			var changed []model.ConfigCenterClientNotification
			sqls, err := gdb.CatchSQL(ctx, func(ctx context.Context) error {
				return tx.Transaction(ctx, func(ctx context.Context, tx gdb.TX) error {
					var stateErr error
					changed, stateErr = clientNotificationState(ctx, tx, identity, identity.AppCode, "", "", notifications)
					return stateErr
				})
			})
			return sqls, changed, err
		}
		// 预热表结构缓存，避免把字段元数据查询算进对比。
		if _, _, err := catch(all); err != nil {
			return err
		}
		single, _, err := catch(all[:1])
		if err != nil {
			return err
		}
		multiple, changed, err := catch(all)
		if err != nil {
			return err
		}
		if len(single) == 0 {
			t.Errorf("no SQL statement was captured")
		}
		if len(multiple) != len(single) {
			t.Errorf("query count grows with namespaces: 1 namespace=%d queries, %d namespaces=%d queries\n%s", len(single), len(all), len(multiple), strings.Join(multiple, "\n"))
		}
		want := map[string]int64{"application": sharedLatest, "ns-1": ns1Latest}
		if len(changed) != len(want) {
			t.Errorf("changed notifications = %+v, want %v", changed, want)
		}
		for _, item := range changed {
			if want[item.NamespaceName] != item.NotificationId {
				t.Errorf("notification %s = %d, want %d", item.NamespaceName, item.NotificationId, want[item.NamespaceName])
			}
		}

		if _, err := clientNotificationState(ctx, tx, identity, identity.AppCode, "", "", append(all, model.ConfigCenterClientNotification{NamespaceName: "missing", NotificationId: -1})); err == nil || !strings.Contains(err.Error(), "命名空间不存在: missing") {
			t.Errorf("missing namespace must be rejected, got %v", err)
		}
		scoped := identity
		scoped.Scopes = []string{"application", "ns-1"}
		if _, err := clientNotificationState(ctx, tx, scoped, identity.AppCode, "", "", all); err == nil || !strings.Contains(err.Error(), "令牌无权订阅该命名空间") {
			t.Errorf("namespace outside token scope must be rejected, got %v", err)
		}
		return nil
	})
}

// 实例登记的数据中心取实际命中集群的数据中心，客户端随意填写的 dataCenter 不能新增实例行。
func TestClientConfigRegistersInstanceWithMatchedClusterDataCenterPostgres(t *testing.T) {
	withClientTenant(t, func(ctx context.Context, tx gdb.TX, tenantID string) error {
		appID, environmentID := utility.GenID(), utility.GenID()
		rows := []clientFixtureRow{
			{dao.ConfigApp.Table(), do.ConfigApp{Id: appID, TenantId: tenantID, AppId: "instance-test", Name: "instance test", Status: 1}},
			{dao.ConfigEnvironment.Table(), do.ConfigEnvironment{Id: environmentID, TenantId: tenantID, AppId: appID, Code: "DEV", Name: "dev", Status: 1}},
		}
		for _, dataCenter := range []string{"", "dc-a"} {
			clusterID, namespaceID, releaseID := utility.GenID(), utility.GenID(), utility.GenID()
			rows = append(rows,
				clientFixtureRow{dao.ConfigCluster.Table(), do.ConfigCluster{Id: clusterID, TenantId: tenantID, EnvironmentId: environmentID, Code: "default", Name: "default", DataCenter: dataCenter, Status: 1}},
				clientFixtureRow{dao.ConfigNamespace.Table(), do.ConfigNamespace{Id: namespaceID, TenantId: tenantID, AppId: appID, ClusterId: clusterID, Name: "application", Format: "properties", CurrentReleaseId: releaseID, Status: 1}},
				clientFixtureRow{dao.ConfigRelease.Table(), do.ConfigRelease{Id: releaseID, TenantId: tenantID, NamespaceId: namespaceID, ReleaseKey: "release-" + dataCenter, Version: 1, Title: "test", Checksum: "test", Status: "published",
					Snapshot: gjson.New(configCenterSnapshot{"key": {Value: "value", ValueType: "string"}})}},
			)
		}
		if err := insertClientFixtures(ctx, tx, rows); err != nil {
			return err
		}
		identity := model.ConfigCenterClientIdentity{TenantId: tenantID, AppId: appID, AppCode: "instance-test", EnvironmentId: environmentID, KeyId: "instance-key"}
		for _, requested := range []string{"random-1", "random-2", "", "dc-a"} {
			if _, err := ConfigCenter().clientConfigInTenant(ctx, tx, identity, model.ConfigCenterClientConfigInput{
				AppCode: identity.AppCode, Namespace: "application", DataCenter: requested, ClientIp: "10.0.0.1",
			}); err != nil {
				return err
			}
		}
		dataCenters, err := dao.ConfigInstance.Ctx(ctx).TX(tx).Where(do.ConfigInstance{TenantId: tenantID, AppId: appID}).OrderAsc("data_center").Array("data_center")
		if err != nil {
			return err
		}
		got := make([]string, 0, len(dataCenters))
		for _, value := range dataCenters {
			got = append(got, value.String())
		}
		if strings.Join(got, ",") != ",dc-a" {
			t.Errorf("instance data centers = %q, want the matched clusters [\"\" \"dc-a\"]", got)
		}
		return nil
	})
}
