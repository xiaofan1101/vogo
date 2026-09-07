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
	"github.com/gogf/gf/v2/os/gtime"

	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/model"
	"vogo/internal/model/do"
	"vogo/internal/model/entity"
	coreservice "vogo/internal/service"
	"vogo/utility"
)

type configCenterKeyLocator struct {
	TenantId      string `json:"tenant_id"`
	AppId         int64  `json:"app_id"`
	EnvironmentId int64  `json:"environment_id"`
	Status        int    `json:"status"`
	TenantStatus  int    `json:"tenant_status"`
}

type configCenterClientCluster struct {
	Id     int64  `json:"id"`
	Code   string `json:"code"`
	AppId  string `json:"app_id"`
	Format string `json:"format"`
}

func (s *Service) AuthenticateClient(ctx context.Context, token string) (model.ConfigCenterClientIdentity, error) {
	var identity model.ConfigCenterClientIdentity
	keyID, err := parseConfigCenterAccessToken(strings.TrimSpace(token))
	if err != nil {
		return identity, configCenterPermissionError(err.Error())
	}
	var locator configCenterKeyLocator
	err = g.DB().Ctx(ctx).Model("public.config_access_key_locator").As("l").
		InnerJoin("public.tenant t", "t.id=l.tenant_id AND t.deleted_at IS NULL").
		Where("l.key_id", keyID).
		Fields("l.tenant_id,l.app_id,l.environment_id,l.status,t.status AS tenant_status").Scan(&locator)
	if err != nil && !isConfigCenterNoRows(err) {
		return identity, err
	}
	if locator.TenantId == "" || locator.Status != 1 || locator.TenantStatus == consts.TenantStatusDisabled {
		return identity, configCenterPermissionError("配置中心接入令牌无效或已停用")
	}
	err = coreservice.Tenant().WithTenantContext(ctx, locator.TenantId, func(ctx context.Context, tx gdb.TX) error {
		var key entity.ConfigAccessKey
		if queryErr := dao.ConfigAccessKey.Ctx(ctx).TX(tx).
			Where(do.ConfigAccessKey{TenantId: locator.TenantId, KeyId: keyID, AppId: locator.AppId, EnvironmentId: locator.EnvironmentId, Status: 1}).
			Scan(&key); queryErr != nil && !isConfigCenterNoRows(queryErr) {
			return queryErr
		}
		if key.Id == 0 || !verifyConfigCenterAccessToken(token, key.SecretHash) {
			return configCenterPermissionError("配置中心接入令牌无效或已停用")
		}
		if key.ExpiresAt != nil && !key.ExpiresAt.After(gtime.Now()) {
			return configCenterPermissionError("配置中心接入令牌已过期")
		}
		var app struct {
			AppCode string `json:"app_code"`
		}
		if queryErr := dao.ConfigEnvironment.Ctx(ctx).TX(tx).As("e").
			InnerJoin("config_app a", "a.id=e.app_id AND a.tenant_id=e.tenant_id AND a.deleted_at IS NULL").
			Where("e.tenant_id", locator.TenantId).Where("e.id", locator.EnvironmentId).Where("e.app_id", locator.AppId).
			Where("e.status", 1).Where("a.status", 1).Fields("a.app_id AS app_code").Scan(&app); queryErr != nil && !isConfigCenterNoRows(queryErr) {
			return queryErr
		}
		if app.AppCode == "" {
			return configCenterPermissionError("令牌绑定的应用或环境已停用")
		}
		scopes := make([]string, 0)
		if key.NamespaceScopes != nil && !key.NamespaceScopes.IsNil() {
			_ = key.NamespaceScopes.Scan(&scopes)
		}
		identity = model.ConfigCenterClientIdentity{
			TenantId: locator.TenantId, AppId: locator.AppId, AppCode: app.AppCode,
			EnvironmentId: locator.EnvironmentId, KeyId: keyID, Scopes: scopes, APIRoleId: key.ApiRoleId,
		}
		_, queryErr := dao.ConfigAccessKey.Ctx(ctx).TX(tx).Where(do.ConfigAccessKey{TenantId: locator.TenantId, Id: key.Id}).
			Data(do.ConfigAccessKey{LastUsedAt: gtime.Now()}).Update()
		return queryErr
	})
	return identity, err
}

func (s *Service) ClientConfig(ctx context.Context, identity model.ConfigCenterClientIdentity, in model.ConfigCenterClientConfigInput) (*model.ConfigCenterClientConfigOutput, error) {
	var output *model.ConfigCenterClientConfigOutput
	err := coreservice.Tenant().WithTenantContext(ctx, identity.TenantId, func(ctx context.Context, tx gdb.TX) error {
		var err error
		code := in.PermissionCode
		if code == "" {
			code = coreservice.OpenAPIConfigRead
		}
		if code != coreservice.OpenAPIConfigRead && code != coreservice.OpenAPIConfigRaw {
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
	timeoutSeconds := g.Cfg().MustGet(ctx, "configCenter.longPollTimeoutSeconds", 30).Int()
	if timeoutSeconds < 1 {
		timeoutSeconds = 1
	}
	if timeoutSeconds > 60 {
		timeoutSeconds = 60
	}
	timer := time.NewTimer(time.Duration(timeoutSeconds) * time.Second)
	defer timer.Stop()
	ticker := time.NewTicker(500 * time.Millisecond)
	defer ticker.Stop()

	for {
		var changed []model.ConfigCenterClientNotification
		err := coreservice.Tenant().WithTenantContext(ctx, identity.TenantId, func(ctx context.Context, tx gdb.TX) error {
			var queryErr error
			identity, queryErr = s.refreshClientPermissionTx(ctx, tx, identity, coreservice.OpenAPIConfigSubscribe)
			if queryErr != nil {
				return queryErr
			}
			changed, queryErr = clientNotificationState(ctx, tx, identity, appCode, cluster, dataCenter, notifications)
			return queryErr
		})
		if err != nil {
			return nil, false, err
		}
		if len(changed) > 0 {
			return changed, true, nil
		}
		select {
		case <-ctx.Done():
			return nil, false, ctx.Err()
		case <-timer.C:
			return []model.ConfigCenterClientNotification{}, false, nil
		case <-ticker.C:
		}
	}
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
	clusterID, err := loadClientClusterID(ctx, tx, identity, clusterCode, strings.TrimSpace(in.DataCenter))
	if err != nil {
		return nil, err
	}

	local, err := loadClientLocalNamespace(ctx, tx, identity, clusterID, namespaceName)
	if err != nil {
		return nil, err
	}
	shared, err := loadClientSharedNamespace(ctx, tx, identity.TenantId, clusterID, namespaceName)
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
	for key, item := range merged {
		value := item.Value
		if item.Secret {
			value, err = decryptConfigCenterValue(ctx, value)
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
	if err = upsertConfigCenterInstance(ctx, tx, identity, clusterCode, strings.TrimSpace(in.DataCenter), namespaceName, in.ClientIp, in.Labels, releaseKey); err != nil {
		return nil, err
	}
	return output, nil
}

func loadClientClusterID(ctx context.Context, tx gdb.TX, identity model.ConfigCenterClientIdentity, clusterCode, dataCenter string) (int64, error) {
	for _, candidate := range clientDataCenterCandidates(dataCenter) {
		var cluster configCenterClientCluster
		err := dao.ConfigCluster.Ctx(ctx).TX(tx).As("c").
			InnerJoin("config_environment e", "e.id=c.environment_id AND e.tenant_id=c.tenant_id AND e.deleted_at IS NULL").
			InnerJoin("config_app a", "a.id=e.app_id AND a.tenant_id=c.tenant_id AND a.deleted_at IS NULL").
			Where("c.tenant_id", identity.TenantId).Where("c.environment_id", identity.EnvironmentId).
			Where("a.id", identity.AppId).Where("a.app_id", identity.AppCode).Where("c.code", clusterCode).
			Where("c.data_center", candidate).
			Where("c.status", 1).Where("e.status", 1).Where("a.status", 1).
			Fields("c.id,c.code,a.app_id").Scan(&cluster)
		if err != nil && !isConfigCenterNoRows(err) {
			return 0, err
		}
		if cluster.Id > 0 {
			return cluster.Id, nil
		}
	}
	return 0, configCenterError("集群不存在")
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

func clientNotificationState(ctx context.Context, tx gdb.TX, identity model.ConfigCenterClientIdentity, appCode, clusterCode, dataCenter string, notifications []model.ConfigCenterClientNotification) ([]model.ConfigCenterClientNotification, error) {
	if appCode != identity.AppCode {
		return nil, configCenterPermissionError("令牌与请求应用不匹配")
	}
	if clusterCode == "" {
		clusterCode = "default"
	}
	clusterID, err := loadClientClusterID(ctx, tx, identity, clusterCode, strings.TrimSpace(dataCenter))
	if err != nil {
		return nil, err
	}
	changed := make([]model.ConfigCenterClientNotification, 0)
	for _, notification := range notifications {
		if !namespaceAllowed(identity.Scopes, notification.NamespaceName) {
			return nil, configCenterPermissionError("令牌无权订阅该命名空间")
		}
		local, err := loadClientLocalNamespace(ctx, tx, identity, clusterID, notification.NamespaceName)
		if err != nil {
			return nil, err
		}
		shared, err := loadClientSharedNamespace(ctx, tx, identity.TenantId, clusterID, notification.NamespaceName)
		if err != nil {
			return nil, err
		}
		namespaceIDs := make([]int64, 0, 2)
		if local.Id > 0 {
			namespaceIDs = append(namespaceIDs, local.Id)
		}
		if shared.Id > 0 {
			namespaceIDs = append(namespaceIDs, shared.Id)
		}
		if len(namespaceIDs) == 0 {
			return nil, configCenterError("命名空间不存在: " + notification.NamespaceName)
		}
		value, err := dao.ConfigReleaseMessage.Ctx(ctx).TX(tx).Where("tenant_id", identity.TenantId).WhereIn("namespace_id", namespaceIDs).Fields("COALESCE(MAX(id),0)").Value()
		if err != nil {
			return nil, err
		}
		latest := value.Int64()
		if latest > 0 && latest > notification.NotificationId {
			changed = append(changed, model.ConfigCenterClientNotification{NamespaceName: notification.NamespaceName, NotificationId: latest})
		}
	}
	return changed, nil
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
	case "xml":
		return "application/xml; charset=utf-8"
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
