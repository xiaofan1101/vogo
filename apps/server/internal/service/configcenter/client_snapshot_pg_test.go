package configcenter

import (
	"context"
	"maps"
	"strings"
	"testing"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/encoding/gjson"

	"vogo/internal/dao"
	"vogo/internal/model"
	"vogo/internal/model/do"
	"vogo/utility"
)

const clientSnapshotTestAppCode = "snapshot-test"

type clientSnapshotFixture struct {
	appID, environmentID int64
}

// insertClientSnapshotFixture 建一个本地命名空间（全量版本加一个按 IP 命中的灰度版本），并关联一个同名的共享命名空间。
func insertClientSnapshotFixture(ctx context.Context, tx gdb.TX, tenantID string) (clientSnapshotFixture, error) {
	fixture := clientSnapshotFixture{appID: utility.GenID(), environmentID: utility.GenID()}
	sourceAppID, sourceEnvironmentID := utility.GenID(), utility.GenID()
	clusterID, sourceClusterID := utility.GenID(), utility.GenID()
	localID, sharedID := utility.GenID(), utility.GenID()
	fullID, grayID, sharedReleaseID := utility.GenID(), utility.GenID(), utility.GenID()
	release := func(id, namespaceID, version int64, key, releaseType string, grayRule any, snapshot configCenterSnapshot) clientFixtureRow {
		return clientFixtureRow{dao.ConfigRelease.Table(), do.ConfigRelease{Id: id, TenantId: tenantID, NamespaceId: namespaceID, ReleaseKey: key, Version: version, Title: "test",
			Checksum: "test", Status: "published", ReleaseType: releaseType, GrayRule: gjson.New(grayRule), Snapshot: gjson.New(snapshot)}}
	}
	item := func(value string) configCenterSnapshotItem {
		return configCenterSnapshotItem{Value: value, ValueType: "string"}
	}
	rows := []clientFixtureRow{
		{dao.ConfigApp.Table(), do.ConfigApp{Id: fixture.appID, TenantId: tenantID, AppId: clientSnapshotTestAppCode, Name: "snapshot test", Status: 1}},
		{dao.ConfigApp.Table(), do.ConfigApp{Id: sourceAppID, TenantId: tenantID, AppId: "snapshot-source", Name: "snapshot source", Status: 1}},
		{dao.ConfigEnvironment.Table(), do.ConfigEnvironment{Id: fixture.environmentID, TenantId: tenantID, AppId: fixture.appID, Code: "DEV", Name: "dev", Status: 1}},
		{dao.ConfigEnvironment.Table(), do.ConfigEnvironment{Id: sourceEnvironmentID, TenantId: tenantID, AppId: sourceAppID, Code: "DEV", Name: "dev", Status: 1}},
		{dao.ConfigCluster.Table(), do.ConfigCluster{Id: clusterID, TenantId: tenantID, EnvironmentId: fixture.environmentID, Code: "default", Name: "default", Status: 1}},
		{dao.ConfigCluster.Table(), do.ConfigCluster{Id: sourceClusterID, TenantId: tenantID, EnvironmentId: sourceEnvironmentID, Code: "default", Name: "default", Status: 1}},
		{dao.ConfigNamespace.Table(), do.ConfigNamespace{Id: localID, TenantId: tenantID, AppId: fixture.appID, ClusterId: clusterID, Name: "application", Format: "properties",
			CurrentReleaseId: fullID, CurrentGrayReleaseId: grayID, Status: 1}},
		{dao.ConfigNamespace.Table(), do.ConfigNamespace{Id: sharedID, TenantId: tenantID, AppId: sourceAppID, ClusterId: sourceClusterID, Name: "common", Format: "properties",
			IsPublic: true, CurrentReleaseId: sharedReleaseID, Status: 1}},
		{dao.ConfigNamespaceLink.Table(), do.ConfigNamespaceLink{Id: utility.GenID(), TenantId: tenantID, TargetClusterId: clusterID, SourceNamespaceId: sharedID, NamespaceName: "application", Status: 1}},
		release(fullID, localID, 1, "full-release", "normal", map[string]any{}, configCenterSnapshot{"a": item("local"), "shared.key": item("local")}),
		release(grayID, localID, 2, "gray-release", "gray", configCenterGrayRule{IPs: []string{"10.0.0.9"}}, configCenterSnapshot{"a": item("gray")}),
		release(sharedReleaseID, sharedID, 1, "shared-release", "normal", map[string]any{}, configCenterSnapshot{"shared.key": item("shared"), "only.shared": item("shared")}),
	}
	return fixture, insertClientFixtures(ctx, tx, rows)
}

// clientSnapshotReads 返回读取发布快照的 SQL；判断灰度命中和比较版本只读 id、gray_rule、release_key 等列，不算在内。
func clientSnapshotReads(sqls []string) []string {
	reads := make([]string, 0)
	for _, sql := range sqls {
		lower := strings.ToLower(sql)
		if !strings.Contains(lower, "config_release") || strings.Contains(lower, "config_release_message") {
			continue
		}
		if strings.Contains(lower, "snapshot") || strings.Contains(lower, "select *") {
			reads = append(reads, sql)
		}
	}
	return reads
}

// useFreshClientSnapshotCache 换上一个空的快照缓存，测试结束时恢复；返回的缓存可以检查有没有写入或读取。
func useFreshClientSnapshotCache(t *testing.T) *clientSnapshotCache {
	t.Helper()
	previous := clientSnapshots
	clientSnapshots = newClientSnapshotCache(clientSnapshotCacheMaxBytes, clientSnapshotCacheMaxEntries)
	t.Cleanup(func() { clientSnapshots = previous })
	return clientSnapshots
}

func clientSnapshotCacheSize(cache *clientSnapshotCache) (entries, loading int) {
	cache.mu.Lock()
	defer cache.mu.Unlock()
	return len(cache.entries), len(cache.loading)
}

// clientConfigReader 在嵌套事务（保存点）里读取客户端配置并捕获执行的 SQL：绑定事务的查询使用事务自身的 ctx，
// 只有在保存点里才能换成捕获 SQL 的 ctx。
func clientConfigReader(ctx context.Context, tx gdb.TX, identity model.ConfigCenterClientIdentity) func(ip, releaseKey string) ([]string, *model.ConfigCenterClientConfigOutput, error) {
	read := clientConditionalConfigReader(ctx, tx, identity)
	return func(ip, releaseKey string) ([]string, *model.ConfigCenterClientConfigOutput, error) {
		return read(ip, releaseKey, "")
	}
}

// clientConditionalConfigReader 同 clientConfigReader，另外带上 controller 解析好的 If-None-Match 版本。
func clientConditionalConfigReader(ctx context.Context, tx gdb.TX, identity model.ConfigCenterClientIdentity) func(ip, releaseKey, ifNoneMatch string) ([]string, *model.ConfigCenterClientConfigOutput, error) {
	return func(ip, releaseKey, ifNoneMatch string) ([]string, *model.ConfigCenterClientConfigOutput, error) {
		var output *model.ConfigCenterClientConfigOutput
		sqls, err := gdb.CatchSQL(ctx, func(ctx context.Context) error {
			return tx.Transaction(ctx, func(ctx context.Context, tx gdb.TX) error {
				var readErr error
				output, readErr = ConfigCenter().clientConfigInTenant(ctx, tx, identity, model.ConfigCenterClientConfigInput{
					AppCode: identity.AppCode, Namespace: "application", ClientIp: ip, ReleaseKey: releaseKey, IfNoneMatch: ifNoneMatch,
				})
				return readErr
			})
		})
		return sqls, output, err
	}
}

var clientSnapshotTestClients = []struct {
	name, ip string
	want     map[string]string
}{
	{"full release", "10.0.0.1", map[string]string{"a": "local", "shared.key": "local", "only.shared": "shared"}},
	{"gray release", "10.0.0.9", map[string]string{"a": "gray", "shared.key": "shared", "only.shared": "shared"}},
}

// 客户端带着当前版本的 releaseKey 读取时 controller 返回 304：服务端只比较版本，不读取、不解码发布快照，也不解密配置。
// 本地命名空间、共享命名空间和灰度版本合并后的版本同样如此；304 读取照常登记实例，实例列表的心跳不受影响。
func TestClientConfigWithCurrentReleaseKeySkipsSnapshotPostgres(t *testing.T) {
	withClientTenant(t, func(ctx context.Context, tx gdb.TX, tenantID string) error {
		fixture, err := insertClientSnapshotFixture(ctx, tx, tenantID)
		if err != nil {
			return err
		}
		identity := model.ConfigCenterClientIdentity{TenantId: tenantID, AppId: fixture.appID, AppCode: clientSnapshotTestAppCode, EnvironmentId: fixture.environmentID, KeyId: "snapshot-key"}
		read := clientConfigReader(ctx, tx, identity)
		for _, client := range clientSnapshotTestClients {
			useFreshClientSnapshotCache(t)
			sqls, first, err := read(client.ip, "")
			if err != nil {
				return err
			}
			if first.NotModified || !maps.Equal(first.Configurations, client.want) {
				t.Errorf("%s: notModified=%t configurations = %v, want %v", client.name, first.NotModified, first.Configurations, client.want)
			}
			if len(clientSnapshotReads(sqls)) == 0 {
				t.Errorf("%s: a read without releaseKey must load the snapshot; captured SQL:\n%s", client.name, strings.Join(sqls, "\n"))
			}
			// 换上空缓存，确认 304 路径本身不读快照，而不是命中了上一次读取留下的缓存。
			cache := useFreshClientSnapshotCache(t)
			sqls, current, err := read(client.ip, first.ReleaseKey)
			if err != nil {
				return err
			}
			if reads := clientSnapshotReads(sqls); len(reads) > 0 {
				t.Errorf("%s: a read with the current releaseKey must not load the snapshot:\n%s", client.name, strings.Join(reads, "\n"))
			}
			if entries, loading := clientSnapshotCacheSize(cache); entries != 0 || loading != 0 {
				t.Errorf("%s: a read with the current releaseKey decoded snapshots: cached=%d loading=%d", client.name, entries, loading)
			}
			if !current.NotModified || current.ReleaseKey != first.ReleaseKey || len(current.Configurations) != 0 {
				t.Errorf("%s: not-modified read = notModified %t key %q configurations %v, want key %q without configurations", client.name, current.NotModified, current.ReleaseKey, current.Configurations, first.ReleaseKey)
			}
		}

		// 客户端带着本地缓存的版本重启，第一次读取就是 304，也要登记实例。
		restarted := identity
		restarted.KeyId = "snapshot-restarted-key"
		_, current, err := read("10.0.0.1", "")
		if err != nil {
			return err
		}
		if _, err = ConfigCenter().clientConfigInTenant(ctx, tx, restarted, model.ConfigCenterClientConfigInput{
			AppCode: identity.AppCode, Namespace: "application", ClientIp: "10.0.0.2", ReleaseKey: current.ReleaseKey,
		}); err != nil {
			return err
		}
		registered, err := dao.ConfigInstance.Ctx(ctx).TX(tx).Where(do.ConfigInstance{TenantId: tenantID, KeyId: restarted.KeyId, ClientIp: "10.0.0.2", ReleaseKey: current.ReleaseKey}).Count()
		if err != nil {
			return err
		}
		if registered != 1 {
			t.Errorf("a not-modified read must still register the instance, rows=%d", registered)
		}
		return nil
	})
}

// 版本变化时才读取并解码快照，解码结果按版本缓存：同一版本再次读取（例如另一个持有旧版本的客户端）不再读快照，配置内容不变。
func TestClientConfigCachesDecodedSnapshotsPerReleasePostgres(t *testing.T) {
	withClientTenant(t, func(ctx context.Context, tx gdb.TX, tenantID string) error {
		fixture, err := insertClientSnapshotFixture(ctx, tx, tenantID)
		if err != nil {
			return err
		}
		identity := model.ConfigCenterClientIdentity{TenantId: tenantID, AppId: fixture.appID, AppCode: clientSnapshotTestAppCode, EnvironmentId: fixture.environmentID, KeyId: "snapshot-cache-key"}
		read := clientConfigReader(ctx, tx, identity)
		cache := useFreshClientSnapshotCache(t)
		for _, client := range clientSnapshotTestClients {
			if _, _, err = read(client.ip, ""); err != nil {
				return err
			}
			sqls, again, err := read(client.ip, "stale-release")
			if err != nil {
				return err
			}
			if reads := clientSnapshotReads(sqls); len(reads) > 0 {
				t.Errorf("%s: a cached release was read again:\n%s", client.name, strings.Join(reads, "\n"))
			}
			if !maps.Equal(again.Configurations, client.want) {
				t.Errorf("%s: cached configurations = %v, want %v", client.name, again.Configurations, client.want)
			}
		}
		// 全量、灰度和共享三个版本各缓存一份，两个客户端共用共享版本。
		if entries, loading := clientSnapshotCacheSize(cache); entries != 3 || loading != 0 {
			t.Errorf("cached releases = %d (loading %d), want 3", entries, loading)
		}
		return nil
	})
}

// If-None-Match 只在查询参数 releaseKey 为空时使用：只带 If-None-Match 头且版本一致的请求同样不读取、不解码快照；
// 查询参数非空时以它为准；NotModified 为 false 时返回完整配置。
func TestClientConfigNotModifiedHonoursIfNoneMatchPostgres(t *testing.T) {
	withClientTenant(t, func(ctx context.Context, tx gdb.TX, tenantID string) error {
		fixture, err := insertClientSnapshotFixture(ctx, tx, tenantID)
		if err != nil {
			return err
		}
		identity := model.ConfigCenterClientIdentity{TenantId: tenantID, AppId: fixture.appID, AppCode: clientSnapshotTestAppCode, EnvironmentId: fixture.environmentID, KeyId: "snapshot-etag-key"}
		read := clientConditionalConfigReader(ctx, tx, identity)
		client := clientSnapshotTestClients[0]
		_, first, err := read(client.ip, "", "")
		if err != nil {
			return err
		}
		current := first.ReleaseKey
		for _, step := range []struct {
			name                    string
			releaseKey, ifNoneMatch string
			notModified             bool
		}{
			{"only If-None-Match with the current release", "", current, true},
			{"only releaseKey with the current release", current, "", true},
			{"releaseKey takes precedence over If-None-Match", "stale-release", current, false},
			{"stale If-None-Match", "", "stale-release", false},
		} {
			cache := useFreshClientSnapshotCache(t)
			sqls, output, err := read(client.ip, step.releaseKey, step.ifNoneMatch)
			if err != nil {
				return err
			}
			if output.NotModified != step.notModified || output.ReleaseKey != current {
				t.Errorf("%s: notModified=%t key=%q, want notModified=%t key=%q", step.name, output.NotModified, output.ReleaseKey, step.notModified, current)
				continue
			}
			reads := clientSnapshotReads(sqls)
			entries, _ := clientSnapshotCacheSize(cache)
			if step.notModified && (len(reads) > 0 || entries > 0 || len(output.Configurations) != 0) {
				t.Errorf("%s: a not-modified read loaded snapshots (cached=%d) or returned configurations %v:\n%s", step.name, entries, output.Configurations, strings.Join(reads, "\n"))
			}
			if !step.notModified && !maps.Equal(output.Configurations, client.want) {
				t.Errorf("%s: configurations = %v, want %v", step.name, output.Configurations, client.want)
			}
		}
		return nil
	})
}
