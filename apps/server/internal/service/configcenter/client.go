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
	"vogo/internal/library/i18n"
	"vogo/internal/library/tenancy"
	"vogo/internal/model"
	"vogo/internal/model/do"
	"vogo/internal/model/entity"
	systemopenapi "vogo/internal/service/system/openapi"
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
			code = systemopenapi.OpenAPIConfigRead
		}
		if code != systemopenapi.OpenAPIConfigRead && code != systemopenapi.OpenAPIConfigRaw {
			return configCenterPermissionError("config_center.open_api_capability_invalid")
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
		return nil, false, configCenterError("config_center.client_notifications_required")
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
		identity, queryErr = s.refreshClientPermissionTx(ctx, tx, identity, systemopenapi.OpenAPIConfigSubscribe)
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
		return identity, configCenterPermissionError("config_center.managed_access_missing")
	}
	access, err := lease.recheckPermission(ctx, *identity.ManagedAccess, systemopenapi.OpenAPIConfigSubscribe)
	if err != nil {
		return identity, err
	}
	if identity, err = applyRefreshedClientAccess(identity, access); err != nil {
		return identity, err
	}
	for _, notification := range notifications {
		if !namespaceAllowed(identity.Scopes, notification.NamespaceName) {
			return identity, configCenterPermissionError("config_center.token_cannot_subscribe_namespace")
		}
	}
	return identity, nil
}

func (s *Service) clientConfigInTenant(ctx context.Context, tx gdb.TX, identity model.ConfigCenterClientIdentity, in model.ConfigCenterClientConfigInput) (*model.ConfigCenterClientConfigOutput, error) {
	if in.AppCode != identity.AppCode {
		return nil, configCenterPermissionError("config_center.token_app_mismatch")
	}
	clusterCode := strings.TrimSpace(in.Cluster)
	if clusterCode == "" {
		clusterCode = "default"
	}
	namespaceName := strings.TrimSpace(in.Namespace)
	if !namespaceAllowed(identity.Scopes, namespaceName) {
		return nil, configCenterPermissionError("config_center.token_cannot_read_namespace")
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
		return nil, configCenterError("config_center.namespace_not_found")
	}

	releases := make([]clientRelease, 0, 2)
	format := "properties"
	// 共享命名空间在前、本地命名空间在后，合并时本地的同名配置覆盖共享配置。
	for _, namespace := range []entity.ConfigNamespace{shared, local} {
		if namespace.Id == 0 {
			continue
		}
		release, releaseErr := effectiveNamespaceRelease(ctx, tx, identity.TenantId, namespace, in.ClientIp, in.Labels)
		if releaseErr != nil {
			return nil, releaseErr
		}
		if release.Id > 0 {
			releases = append(releases, release)
			format = namespace.Format
		}
	}
	if len(releases) == 0 {
		return nil, configCenterError("config_center.namespace_not_released")
	}
	releaseKey := combinedClientReleaseKey(releases)
	// 客户端已有当前版本时只比较版本，不读取、解码快照，也不解密配置；controller 只按 NotModified 返回 304。
	known := clientKnownReleaseKey(in)
	notModified := known != "" && known == releaseKey
	var configurations map[string]string
	if !notModified {
		if configurations, err = clientConfigurations(ctx, tx, identity, releases); err != nil {
			return nil, err
		}
	}
	output := &model.ConfigCenterClientConfigOutput{
		AppId: identity.AppCode, Cluster: clusterCode, NamespaceName: namespaceName,
		Format: format, ReleaseKey: releaseKey, NotModified: notModified, Configurations: configurations,
	}
	// 实例登记使用实际命中集群的数据中心，客户端填写的 dataCenter 只用于选择集群。
	if err = registerConfigCenterInstance(ctx, tx, identity, configCenterInstanceReport{
		Cluster: clusterCode, DataCenter: cluster.DataCenter, Namespace: namespaceName,
		ClientIP: strings.TrimSpace(in.ClientIp), Labels: in.Labels, ReleaseKey: releaseKey,
	}); err != nil {
		return nil, err
	}
	return output, nil
}

// clientKnownReleaseKey 返回客户端声明已有的版本：查询参数 releaseKey 优先且原样比较，为空时才用 If-None-Match。
func clientKnownReleaseKey(in model.ConfigCenterClientConfigInput) string {
	if in.ReleaseKey != "" {
		return in.ReleaseKey
	}
	return in.IfNoneMatch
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
	return configCenterClientCluster{}, configCenterError("config_center.cluster_not_found")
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

// clientRelease 是客户端命中的一个发布版本，只含比较版本需要的列；快照在客户端没有这个版本时才读取。
type clientRelease struct {
	Id         int64  `json:"id"`
	ReleaseKey string `json:"release_key"`
}

// effectiveNamespaceRelease 返回客户端在命名空间上命中的生效版本：命中灰度规则时是灰度版本，否则是全量版本；没有生效版本时 Id 为 0。
func effectiveNamespaceRelease(ctx context.Context, tx gdb.TX, tenantID string, namespace entity.ConfigNamespace, ip string, labels map[string]string) (clientRelease, error) {
	releaseID := namespace.CurrentReleaseId
	if namespace.CurrentGrayReleaseId > 0 {
		// 这里只判断是否命中灰度规则，不读快照。
		var gray entity.ConfigRelease
		if err := dao.ConfigRelease.Ctx(ctx).TX(tx).Fields("id,gray_rule").Where(do.ConfigRelease{TenantId: tenantID, Id: namespace.CurrentGrayReleaseId, Status: "published", ReleaseType: "gray"}).Scan(&gray); err != nil && !isConfigCenterNoRows(err) {
			return clientRelease{}, err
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
		return clientRelease{}, nil
	}
	var release clientRelease
	if err := dao.ConfigRelease.Ctx(ctx).TX(tx).Fields("id,release_key").Where(do.ConfigRelease{TenantId: tenantID, Id: releaseID, Status: "published"}).Scan(&release); err != nil && !isConfigCenterNoRows(err) {
		return clientRelease{}, err
	}
	return release, nil
}

// clientConfigurations 合并命中版本的快照并解密敏感配置，只在客户端没有当前版本时调用。
func clientConfigurations(ctx context.Context, tx gdb.TX, identity model.ConfigCenterClientIdentity, releases []clientRelease) (map[string]string, error) {
	snapshots := make([]configCenterSnapshot, 0, len(releases))
	for _, release := range releases {
		snapshot, err := loadClientReleaseSnapshot(ctx, tx, identity.TenantId, release)
		if err != nil {
			return nil, err
		}
		snapshots = append(snapshots, snapshot)
	}
	// 缓存的快照由多个请求共用，合并生成新的映射，不修改原快照。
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
			var err error
			if value, err = decryptConfigCenterValue(ctx, identity.TenantId, key, value); err != nil {
				return nil, err
			}
		}
		configurations[key] = value
	}
	return configurations, nil
}

// loadClientReleaseSnapshot 读取并解码一个发布版本的快照，按版本缓存（clientSnapshots）。返回的快照只能读取。
func loadClientReleaseSnapshot(ctx context.Context, tx gdb.TX, tenantID string, release clientRelease) (configCenterSnapshot, error) {
	key := clientSnapshotCacheKey{tenantID: tenantID, releaseID: release.Id, releaseKey: release.ReleaseKey}
	return clientSnapshots.get(ctx, key, func() (configCenterSnapshot, int, error) {
		value, err := dao.ConfigRelease.Ctx(ctx).TX(tx).Fields("snapshot").
			Where(do.ConfigRelease{TenantId: tenantID, Id: release.Id, ReleaseKey: release.ReleaseKey, Status: "published"}).Value()
		if err != nil && !isConfigCenterNoRows(err) {
			return nil, 0, err
		}
		if value.IsNil() {
			// 比较版本之后发布记录被删除或下线：让客户端重试，不能把空快照当作这个版本返回。
			return nil, 0, configCenterError("config_center.release_version_changed")
		}
		// jsonb 列按原文读出，直接解码成快照，不经过通用 JSON 对象再转换一次。
		raw := value.Bytes()
		snapshot := configCenterSnapshot{}
		if err = json.Unmarshal(raw, &snapshot); err != nil {
			return nil, 0, err
		}
		if snapshot == nil {
			snapshot = configCenterSnapshot{}
		}
		return snapshot, len(raw), nil
	})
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

// combinedClientReleaseKey 返回客户端看到的版本：只命中一个版本时就是它的 releaseKey，同时命中共享和本地版本时是两者的摘要。
func combinedClientReleaseKey(releases []clientRelease) string {
	if len(releases) == 1 {
		return releases[0].ReleaseKey
	}
	keys := make([]string, 0, len(releases))
	for _, release := range releases {
		keys = append(keys, release.ReleaseKey)
	}
	sum := sha256.Sum256([]byte(strings.Join(keys, "\n")))
	return "merged-" + hex.EncodeToString(sum[:16])
}

// clientNotificationState 是长轮询的首次检查，只执行固定次数的查询：一次取本地命名空间、一次取共享关联、一次按命名空间取最新通知，
// 查询次数不随订阅的命名空间数增长。返回的命名空间 ID 供等待期间与变更观察者的结果比较。
func clientNotificationState(ctx context.Context, tx gdb.TX, identity model.ConfigCenterClientIdentity, appCode, clusterCode, dataCenter string, notifications []model.ConfigCenterClientNotification) ([]model.ConfigCenterClientNotification, map[string][]int64, error) {
	if appCode != identity.AppCode {
		return nil, nil, configCenterPermissionError("config_center.token_app_mismatch")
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
			return nil, nil, configCenterPermissionError("config_center.token_cannot_subscribe_namespace")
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
			return nil, nil, configCenterError("config_center.client_namespace_not_found", i18n.Params{"namespace": notification.NamespaceName})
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

// latestReleaseMessageFields 读命名空间上的最新发布通知 ID；变更观察者每秒都会执行。
const latestReleaseMessageFields = "n.id AS namespace_id, n.notification_id AS latest_id"

// loadLatestReleaseMessageIDs 取这些命名空间各自最新的发布通知 ID。
func loadLatestReleaseMessageIDs(ctx context.Context, tx gdb.TX, tenantID string, namespaceIDs []int64) (map[int64]int64, error) {
	return latestReleaseMessageIDs(dao.ConfigNamespace.Ctx(ctx).TX(tx).As("n").Where("n.tenant_id", tenantID).WhereIn("n.id", namespaceIDs))
}

// loadTenantLatestReleaseMessageIDs 取租户内每个命名空间的最新发布通知 ID，供变更观察者覆盖该租户的全部长轮询。
// 已删除的命名空间不再能被订阅，不用查。
func loadTenantLatestReleaseMessageIDs(ctx context.Context, tx gdb.TX, tenantID string) (map[int64]int64, error) {
	return latestReleaseMessageIDs(dao.ConfigNamespace.Ctx(ctx).TX(tx).As("n").Where("n.tenant_id", tenantID))
}

func latestReleaseMessageIDs(query *gdb.Model) (map[int64]int64, error) {
	var rows []struct {
		NamespaceId int64 `json:"namespace_id"`
		LatestId    int64 `json:"latest_id"`
	}
	if err := query.Fields(latestReleaseMessageFields).Scan(&rows); err != nil && !isConfigCenterNoRows(err) {
		return nil, err
	}
	latest := make(map[int64]int64, len(rows))
	for _, row := range rows {
		if row.LatestId > 0 {
			latest[row.NamespaceId] = row.LatestId
		}
	}
	return latest, nil
}

func RenderClientRawConfig(output *model.ConfigCenterClientConfigOutput, requestedFormat string) (string, string, error) {
	format := strings.ToLower(strings.TrimSpace(requestedFormat))
	if format == "" {
		format = output.Format
	}
	if format != output.Format && !(format == "properties" && output.Format == "properties") {
		return "", "", configCenterError("config_center.raw_format_mismatch")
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
