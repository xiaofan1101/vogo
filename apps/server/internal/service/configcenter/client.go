package configcenter

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"sort"
	"strings"
	"time"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"

	"vogo/internal/dao"
	"vogo/internal/model"
	"vogo/internal/model/do"
	"vogo/internal/model/entity"
	systemservice "vogo/internal/service/system"
	"vogo/internal/tenancy"
	"vogo/utility"
)

type configCenterClientCluster struct {
	Id         int64  `json:"id"`
	Code       string `json:"code"`
	DataCenter string `json:"data_center"`
	AppId      string `json:"app_id"`
	Format     string `json:"format"`
}

func (s *Service) ClientConfig(ctx context.Context, identity model.ConfigCenterClientIdentity, in model.ConfigCenterClientConfigInput) (*model.ConfigCenterClientConfigOutput, error) {
	var output *model.ConfigCenterClientConfigOutput
	err := tenancy.Service().WithTenantContext(ctx, identity.TenantId, func(ctx context.Context, tx gdb.TX) error {
		var err error
		code := in.PermissionCode
		if code == "" {
			code = systemservice.OpenAPIConfigRead
		}
		if code != systemservice.OpenAPIConfigRead && code != systemservice.OpenAPIConfigRaw {
			return configCenterPermissionError("开放 API 能力无效")
		}
		identity, err = s.refreshClientPermissionTx(ctx, tx, identity, code)
		if err != nil {
			return err
		}
		output, err = s.clientConfigInTenant(ctx, tx, identity, in)
		return err
	})
	return output, err
}

func (s *Service) ClientNotifications(ctx context.Context, identity model.ConfigCenterClientIdentity, appCode, cluster, dataCenter string, notifications []model.ConfigCenterClientNotification) ([]model.ConfigCenterClientNotification, bool, error) {
	if len(notifications) == 0 {
		return nil, false, configCenterError("notifications 不能为空")
	}
	// 并发名额在查库之前领取，超出上限立即拒绝；断开、超时、出错等任何返回路径都会归还名额。
	lease, err := clientLongPolls.acquire(ctx, identity)
	if err != nil {
		return nil, false, err
	}
	defer lease.release()
	timer := time.NewTimer(clientLongPollTimeout(ctx))
	defer timer.Stop()

	var (
		changed      []model.ConfigCenterClientNotification
		namespaceIDs map[string][]int64
	)
	err = tenancy.Service().WithTenantContext(ctx, identity.TenantId, func(ctx context.Context, tx gdb.TX) error {
		var queryErr error
		identity, queryErr = s.refreshClientPermissionTx(ctx, tx, identity, systemservice.OpenAPIConfigSubscribe)
		if queryErr != nil {
			return queryErr
		}
		changed, namespaceIDs, queryErr = clientNotificationState(ctx, tx, identity, appCode, cluster, dataCenter, notifications)
		return queryErr
	})
	if err != nil {
		return nil, false, err
	}
	if len(changed) > 0 {
		return changed, true, nil
	}
	return awaitClientNotifications(ctx, lease, identity, notifications, namespaceIDs, timer.C)
}

func clientLongPollTimeout(ctx context.Context) time.Duration {
	timeoutSeconds := g.Cfg().MustGet(ctx, "configCenter.longPollTimeoutSeconds", 30).Int()
	if timeoutSeconds < 1 {
		timeoutSeconds = 1
	}
	if timeoutSeconds > 60 {
		timeoutSeconds = 60
	}
	return time.Duration(timeoutSeconds) * time.Second
}

// awaitClientNotifications 等待期间不再逐连接查库：租户的变更观察者统一查询最新发布通知并广播，
// 每条长轮询用首次检查解析出的命名空间 ID 在内存里比较；授权按 clientPermissionRecheckInterval 复核。
func awaitClientNotifications(ctx context.Context, lease *clientLongPollLease, identity model.ConfigCenterClientIdentity, notifications []model.ConfigCenterClientNotification, namespaceIDs map[string][]int64, timeout <-chan time.Time) ([]model.ConfigCenterClientNotification, bool, error) {
	watch := lease.watch()
	recheck := time.NewTicker(lease.hub.recheckInterval)
	defer recheck.Stop()
	for {
		latest, changedSignal := watch.current()
		if changed := changedClientNotifications(notifications, namespaceIDs, latest); len(changed) > 0 {
			return changed, true, nil
		}
		select {
		case <-ctx.Done():
			return nil, false, ctx.Err()
		case <-timeout:
			return []model.ConfigCenterClientNotification{}, false, nil
		case <-changedSignal:
		case <-recheck.C:
			var err error
			if identity, err = recheckClientSubscription(ctx, lease, identity, notifications); err != nil {
				return nil, false, err
			}
		}
	}
}

// recheckClientSubscription 复核等待中的长轮询：凭据仍有订阅权限，绑定的应用和环境未变，且仍允许订阅这些命名空间。
func recheckClientSubscription(ctx context.Context, lease *clientLongPollLease, identity model.ConfigCenterClientIdentity, notifications []model.ConfigCenterClientNotification) (model.ConfigCenterClientIdentity, error) {
	if identity.ManagedAccess == nil {
		return identity, configCenterPermissionError("缺少 API 管理授权")
	}
	access, err := lease.recheckPermission(ctx, *identity.ManagedAccess, systemservice.OpenAPIConfigSubscribe)
	if err != nil {
		return identity, err
	}
	if identity, err = applyRefreshedClientAccess(identity, access); err != nil {
		return identity, err
	}
	for _, notification := range notifications {
		if !namespaceAllowed(identity.Scopes, notification.NamespaceName) {
			return identity, configCenterPermissionError("令牌无权订阅该命名空间")
		}
	}
	return identity, nil
}

func (s *Service) clientConfigInTenant(ctx context.Context, tx gdb.TX, identity model.ConfigCenterClientIdentity, in model.ConfigCenterClientConfigInput) (*model.ConfigCenterClientConfigOutput, error) {
	if in.AppCode != identity.AppCode {
		return nil, configCenterPermissionError("令牌与请求应用不匹配")
	}
	clusterCode := strings.TrimSpace(in.Cluster)
	if clusterCode == "" {
		clusterCode = "default"
	}
	namespaceName := strings.TrimSpace(in.Namespace)
	if !namespaceAllowed(identity.Scopes, namespaceName) {
		return nil, configCenterPermissionError("令牌无权读取该命名空间")
	}
	cluster, err := loadClientCluster(ctx, tx, identity, clusterCode, strings.TrimSpace(in.DataCenter))
	if err != nil {
		return nil, err
	}

	local, err := loadClientLocalNamespace(ctx, tx, identity, cluster.Id, namespaceName)
	if err != nil {
		return nil, err
	}
	shared, err := loadClientSharedNamespace(ctx, tx, identity.TenantId, cluster.Id, namespaceName)
	if err != nil {
		return nil, err
	}
	if local.Id == 0 && shared.Id == 0 {
		return nil, configCenterError("命名空间不存在")
	}

	snapshots := make([]configCenterSnapshot, 0, 2)
	releaseKeys := make([]string, 0, 2)
	format := "properties"
	if shared.Id > 0 {
		snapshot, releaseKey, snapshotErr := effectiveNamespaceSnapshot(ctx, tx, identity.TenantId, shared, in.ClientIp, in.Labels)
		if snapshotErr != nil {
			return nil, snapshotErr
		}
		if releaseKey != "" {
			snapshots = append(snapshots, snapshot)
			releaseKeys = append(releaseKeys, releaseKey)
			format = shared.Format
		}
	}
	if local.Id > 0 {
		snapshot, releaseKey, snapshotErr := effectiveNamespaceSnapshot(ctx, tx, identity.TenantId, local, in.ClientIp, in.Labels)
		if snapshotErr != nil {
			return nil, snapshotErr
		}
		if releaseKey != "" {
			snapshots = append(snapshots, snapshot)
			releaseKeys = append(releaseKeys, releaseKey)
			format = local.Format
		}
	}
	if len(releaseKeys) == 0 {
		return nil, configCenterError("命名空间尚未发布")
	}
	merged := mergeConfigCenterSnapshots(snapshots...)
	configurations := make(map[string]string, len(merged))
	// 公开接口凭地址里的公开标识就能调用，不返回加密配置；加密配置只能用 Token 读取。
	public := identity.ManagedAccess != nil && identity.ManagedAccess.Public
	for key, item := range merged {
		if item.Secret && public {
			continue
		}
		value := item.Value
		if item.Secret {
			value, err = decryptConfigCenterValue(ctx, identity.TenantId, key, value)
			if err != nil {
				return nil, err
			}
		}
		configurations[key] = value
	}
	releaseKey := combinedReleaseKey(releaseKeys)
	output := &model.ConfigCenterClientConfigOutput{
		AppId: identity.AppCode, Cluster: clusterCode, NamespaceName: namespaceName,
		Format: format, ReleaseKey: releaseKey, Configurations: configurations,
	}
	// 实例登记使用实际命中集群的数据中心，客户端填写的 dataCenter 只用于选择集群。
	if err = upsertConfigCenterInstance(ctx, tx, identity, clusterCode, cluster.DataCenter, namespaceName, in.ClientIp, in.Labels, releaseKey); err != nil {
		return nil, err
	}
	return output, nil
}

// loadClientCluster 优先匹配请求的数据中心，找不到时回退到默认数据中心集群。
func loadClientCluster(ctx context.Context, tx gdb.TX, identity model.ConfigCenterClientIdentity, clusterCode, dataCenter string) (configCenterClientCluster, error) {
	for _, candidate := range clientDataCenterCandidates(dataCenter) {
		var cluster configCenterClientCluster
		err := dao.ConfigCluster.Ctx(ctx).TX(tx).As("c").
			InnerJoin("config_environment e", "e.id=c.environment_id AND e.tenant_id=c.tenant_id AND e.deleted_at IS NULL").
			InnerJoin("config_app a", "a.id=e.app_id AND a.tenant_id=c.tenant_id AND a.deleted_at IS NULL").
			Where("c.tenant_id", identity.TenantId).Where("c.environment_id", identity.EnvironmentId).
			Where("a.id", identity.AppId).Where("a.app_id", identity.AppCode).Where("c.code", clusterCode).
			Where("c.data_center", candidate).
			Where("c.status", 1).Where("e.status", 1).Where("a.status", 1).
			Fields("c.id,c.code,c.data_center,a.app_id").Scan(&cluster)
		if err != nil && !isConfigCenterNoRows(err) {
			return configCenterClientCluster{}, err
		}
		if cluster.Id > 0 {
			return cluster, nil
		}
	}
	return configCenterClientCluster{}, configCenterError("集群不存在")
}

func clientDataCenterCandidates(dataCenter string) []string {
	dataCenter = strings.TrimSpace(dataCenter)
	if dataCenter == "" {
		return []string{""}
	}
	return []string{dataCenter, ""}
}

func loadClientLocalNamespace(ctx context.Context, tx gdb.TX, identity model.ConfigCenterClientIdentity, clusterID int64, name string) (entity.ConfigNamespace, error) {
	var namespace entity.ConfigNamespace
	err := dao.ConfigNamespace.Ctx(ctx).TX(tx).Where(do.ConfigNamespace{
		TenantId: identity.TenantId, AppId: identity.AppId, ClusterId: clusterID, Name: name, Status: 1,
	}).Scan(&namespace)
	if isConfigCenterNoRows(err) {
		return namespace, nil
	}
	return namespace, err
}

func loadClientSharedNamespace(ctx context.Context, tx gdb.TX, tenantID string, clusterID int64, alias string) (entity.ConfigNamespace, error) {
	var namespace entity.ConfigNamespace
	err := dao.ConfigNamespaceLink.Ctx(ctx).TX(tx).As("l").
		InnerJoin("config_namespace n", "n.id=l.source_namespace_id AND n.tenant_id=l.tenant_id AND n.deleted_at IS NULL AND n.is_public=TRUE AND n.status=1").
		Where("l.tenant_id", tenantID).Where("l.target_cluster_id", clusterID).Where("l.namespace_name", alias).Where("l.status", 1).
		Fields("n.*").Scan(&namespace)
	if isConfigCenterNoRows(err) {
		return namespace, nil
	}
	return namespace, err
}

func effectiveNamespaceSnapshot(ctx context.Context, tx gdb.TX, tenantID string, namespace entity.ConfigNamespace, ip string, labels map[string]string) (configCenterSnapshot, string, error) {
	releaseID := namespace.CurrentReleaseId
	if namespace.CurrentGrayReleaseId > 0 {
		var gray entity.ConfigRelease
		if err := dao.ConfigRelease.Ctx(ctx).TX(tx).Where(do.ConfigRelease{TenantId: tenantID, Id: namespace.CurrentGrayReleaseId, Status: "published", ReleaseType: "gray"}).Scan(&gray); err != nil && !isConfigCenterNoRows(err) {
			return nil, "", err
		}
		if gray.Id > 0 {
			var rule configCenterGrayRule
			if gray.GrayRule != nil && !gray.GrayRule.IsNil() {
				_ = gray.GrayRule.Scan(&rule)
			}
			if matchConfigCenterGrayRule(rule, ip, labels) {
				releaseID = gray.Id
			}
		}
	}
	if releaseID == 0 {
		return configCenterSnapshot{}, "", nil
	}
	var release entity.ConfigRelease
	if err := dao.ConfigRelease.Ctx(ctx).TX(tx).Where(do.ConfigRelease{TenantId: tenantID, Id: releaseID, Status: "published"}).Scan(&release); err != nil && !isConfigCenterNoRows(err) {
		return nil, "", err
	}
	if release.Id == 0 {
		return configCenterSnapshot{}, "", nil
	}
	snapshot, err := decodeConfigCenterSnapshot(release.Snapshot)
	return snapshot, release.ReleaseKey, err
}

func namespaceAllowed(scopes []string, namespace string) bool {
	if len(scopes) == 0 {
		return true
	}
	for _, scope := range scopes {
		if scope == namespace {
			return true
		}
	}
	return false
}

func combinedReleaseKey(keys []string) string {
	if len(keys) == 1 {
		return keys[0]
	}
	sum := sha256.Sum256([]byte(strings.Join(keys, "\n")))
	return "merged-" + hex.EncodeToString(sum[:16])
}

func upsertConfigCenterInstance(ctx context.Context, tx gdb.TX, identity model.ConfigCenterClientIdentity, cluster, dataCenter, namespace, ip string, labels map[string]string, releaseKey string) error {
	labelsJSON, err := json.Marshal(labels)
	if err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx, `
		INSERT INTO config_instance
			(id,tenant_id,app_id,environment_id,cluster_name,data_center,namespace_name,key_id,client_ip,labels,release_key,last_seen_at,created_at,updated_at)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10::jsonb,$11,NOW(),NOW(),NOW())
		ON CONFLICT (tenant_id,app_id,environment_id,cluster_name,data_center,namespace_name,key_id,client_ip)
		DO UPDATE SET labels=EXCLUDED.labels,release_key=EXCLUDED.release_key,last_seen_at=NOW(),updated_at=NOW()`,
		utility.GenID(), identity.TenantId, identity.AppId, identity.EnvironmentId, cluster, dataCenter, namespace,
		identity.KeyId, strings.TrimSpace(ip), string(labelsJSON), releaseKey,
	)
	return err
}

// clientNotificationState 是长轮询的首次检查，只执行固定次数的查询：一次取本地命名空间、一次取共享关联、一次按命名空间取最新通知，
// 查询次数不随订阅的命名空间数增长。返回的命名空间 ID 供等待期间与变更观察者的结果比较。
func clientNotificationState(ctx context.Context, tx gdb.TX, identity model.ConfigCenterClientIdentity, appCode, clusterCode, dataCenter string, notifications []model.ConfigCenterClientNotification) ([]model.ConfigCenterClientNotification, map[string][]int64, error) {
	if appCode != identity.AppCode {
		return nil, nil, configCenterPermissionError("令牌与请求应用不匹配")
	}
	if clusterCode == "" {
		clusterCode = "default"
	}
	cluster, err := loadClientCluster(ctx, tx, identity, clusterCode, strings.TrimSpace(dataCenter))
	if err != nil {
		return nil, nil, err
	}
	names := make([]string, 0, len(notifications))
	for _, notification := range notifications {
		if !namespaceAllowed(identity.Scopes, notification.NamespaceName) {
			return nil, nil, configCenterPermissionError("令牌无权订阅该命名空间")
		}
		names = append(names, notification.NamespaceName)
	}
	namespaceIDs, err := loadClientNamespaceIDs(ctx, tx, identity, cluster.Id, names)
	if err != nil {
		return nil, nil, err
	}
	allIDs := make([]int64, 0, len(namespaceIDs))
	for _, notification := range notifications {
		ids := namespaceIDs[notification.NamespaceName]
		if len(ids) == 0 {
			return nil, nil, configCenterError("命名空间不存在: " + notification.NamespaceName)
		}
		allIDs = append(allIDs, ids...)
	}
	latestByNamespace, err := loadLatestReleaseMessageIDs(ctx, tx, identity.TenantId, allIDs)
	if err != nil {
		return nil, nil, err
	}
	return changedClientNotifications(notifications, namespaceIDs, latestByNamespace), namespaceIDs, nil
}

// changedClientNotifications 返回最新通知 ID 大于客户端已知 ID 的命名空间；本地和共享命名空间取两者中较大的 ID。
func changedClientNotifications(notifications []model.ConfigCenterClientNotification, namespaceIDs map[string][]int64, latestByNamespace map[int64]int64) []model.ConfigCenterClientNotification {
	changed := make([]model.ConfigCenterClientNotification, 0)
	for _, notification := range notifications {
		var latest int64
		for _, id := range namespaceIDs[notification.NamespaceName] {
			latest = max(latest, latestByNamespace[id])
		}
		if latest > 0 && latest > notification.NotificationId {
			changed = append(changed, model.ConfigCenterClientNotification{NamespaceName: notification.NamespaceName, NotificationId: latest})
		}
	}
	return changed
}

// loadClientNamespaceIDs 一次查出这些名称对应的本地命名空间和共享关联的源命名空间，按客户端使用的名称分组。
func loadClientNamespaceIDs(ctx context.Context, tx gdb.TX, identity model.ConfigCenterClientIdentity, clusterID int64, names []string) (map[string][]int64, error) {
	type namespaceRef struct {
		Id   int64  `json:"id"`
		Name string `json:"name"`
	}
	var local, shared []namespaceRef
	if err := dao.ConfigNamespace.Ctx(ctx).TX(tx).Where(do.ConfigNamespace{
		TenantId: identity.TenantId, AppId: identity.AppId, ClusterId: clusterID, Status: 1,
	}).WhereIn("name", names).Fields("id,name").Scan(&local); err != nil && !isConfigCenterNoRows(err) {
		return nil, err
	}
	if err := dao.ConfigNamespaceLink.Ctx(ctx).TX(tx).As("l").
		InnerJoin("config_namespace n", "n.id=l.source_namespace_id AND n.tenant_id=l.tenant_id AND n.deleted_at IS NULL AND n.is_public=TRUE AND n.status=1").
		Where("l.tenant_id", identity.TenantId).Where("l.target_cluster_id", clusterID).WhereIn("l.namespace_name", names).Where("l.status", 1).
		Fields("n.id AS id,l.namespace_name AS name").Scan(&shared); err != nil && !isConfigCenterNoRows(err) {
		return nil, err
	}
	ids := make(map[string][]int64, len(names))
	for _, refs := range [][]namespaceRef{local, shared} {
		for _, ref := range refs {
			ids[ref.Name] = append(ids[ref.Name], ref.Id)
		}
	}
	return ids, nil
}

// loadLatestReleaseMessageIDs 一次按命名空间分组取最新的发布通知 ID。
func loadLatestReleaseMessageIDs(ctx context.Context, tx gdb.TX, tenantID string, namespaceIDs []int64) (map[int64]int64, error) {
	return latestReleaseMessageIDs(dao.ConfigReleaseMessage.Ctx(ctx).TX(tx).Where("tenant_id", tenantID).WhereIn("namespace_id", namespaceIDs))
}

// loadTenantLatestReleaseMessageIDs 一次取租户内每个命名空间的最新发布通知 ID，供变更观察者覆盖该租户的全部长轮询。
func loadTenantLatestReleaseMessageIDs(ctx context.Context, tx gdb.TX, tenantID string) (map[int64]int64, error) {
	return latestReleaseMessageIDs(dao.ConfigReleaseMessage.Ctx(ctx).TX(tx).Where("tenant_id", tenantID))
}

func latestReleaseMessageIDs(query *gdb.Model) (map[int64]int64, error) {
	var rows []struct {
		NamespaceId int64 `json:"namespace_id"`
		LatestId    int64 `json:"latest_id"`
	}
	if err := query.Fields("namespace_id,MAX(id) AS latest_id").Group("namespace_id").Scan(&rows); err != nil && !isConfigCenterNoRows(err) {
		return nil, err
	}
	latest := make(map[int64]int64, len(rows))
	for _, row := range rows {
		latest[row.NamespaceId] = row.LatestId
	}
	return latest, nil
}

func RenderClientRawConfig(output *model.ConfigCenterClientConfigOutput, requestedFormat string) (string, string, error) {
	format := strings.ToLower(strings.TrimSpace(requestedFormat))
	if format == "" {
		format = output.Format
	}
	if format != output.Format && !(format == "properties" && output.Format == "properties") {
		return "", "", configCenterError("请求格式与命名空间格式不一致")
	}
	if format != "properties" {
		return output.Configurations["content"], rawContentType(format), nil
	}
	keys := make([]string, 0, len(output.Configurations))
	for key := range output.Configurations {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	var builder strings.Builder
	for _, key := range keys {
		builder.WriteString(escapeProperty(key))
		builder.WriteByte('=')
		builder.WriteString(escapeProperty(output.Configurations[key]))
		builder.WriteByte('\n')
	}
	return builder.String(), "text/plain; charset=utf-8", nil
}

func rawContentType(format string) string {
	switch format {
	case "json":
		return "application/json; charset=utf-8"
	case "yaml", "yml":
		return "application/yaml; charset=utf-8"
	default:
		return "text/plain; charset=utf-8"
	}
}

func escapeProperty(value string) string {
	replacer := strings.NewReplacer("\\", "\\\\", "\n", "\\n", "\r", "\\r", "=", "\\=", ":", "\\:")
	return replacer.Replace(value)
}
