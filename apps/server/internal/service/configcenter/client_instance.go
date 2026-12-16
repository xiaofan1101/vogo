package configcenter

import (
	"context"
	"encoding/json"
	"sync"
	"time"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"

	"vogo/internal/dao"
	"vogo/internal/model"
	"vogo/internal/model/do"
	"vogo/utility/snowflake"
)

// 实例登记只服务后台“实例列表”的运维排查，每次成功读取都会触发，写入必须有界：
//   - configInstanceRefreshInterval：同一实例行在该间隔内重复上报且版本未变时不再更新。后台以最近 5 分钟有心跳判定在线，
//     60 秒的精度足够；版本变化时立即更新，发布后马上能看到哪些实例已拿到新版本。
//   - configInstanceCredentialLimit：每个 Token（按应用、环境、Key ID 计）最多登记的实例行数。一行最多约 25KB（20 个标签），
//     实例行默认保留 7 天，2000 行覆盖一个环境的服务实例在保留期内的地址变化；超出后新地址不再登记，已登记的实例照常刷新。
//     上限在事务内先计数后插入，并发的新实例可能略超，超出量不超过同时持有数据库连接的请求数。
//   - configInstanceLimitWarnInterval：达到上限后本进程对同一 Token 每个周期只记一次警告，避免每次读取都刷日志。
const (
	configInstanceRefreshInterval   = 60 * time.Second
	configInstanceCredentialLimit   = 2000
	configInstanceLimitWarnInterval = time.Hour
)

// configInstanceCredential 是实例上限的计数范围：一个 Token 在其绑定的应用和环境里登记的实例行。
type configInstanceCredential struct {
	tenantID             string
	appID, environmentID int64
	keyID                string
}

// configInstanceLimitWarnings 记录本进程上次为某个 Token 记录实例上限警告的时间；条目数不超过达到上限的 Token 数。
var configInstanceLimitWarnings sync.Map

// configCenterInstanceReport 是一次成功读取要登记的实例信息。
type configCenterInstanceReport struct {
	Cluster, DataCenter, Namespace, ClientIP, ReleaseKey string
	Labels                                               map[string]string
}

// registerConfigCenterInstance 登记 Token 客户端的实例状态。公开接口凭地址里的 publicKey 就能调用，
// 任何人换着地址读取都会新增一行，所以公开读取不登记实例；Token 客户端的写入受刷新间隔和每个 Token 的行数上限约束。
// 租户恢复数据（维护中）时也不登记：恢复事务锁着实例表的行，登记要等恢复提交，读配置的请求也跟着卡住。
func registerConfigCenterInstance(ctx context.Context, tx gdb.TX, identity model.ConfigCenterClientIdentity, report configCenterInstanceReport) error {
	if identity.ManagedAccess != nil && (identity.ManagedAccess.Public || identity.ManagedAccess.TenantInMaintenance) {
		return nil
	}
	labels, err := json.Marshal(report.Labels)
	if err != nil {
		return err
	}
	credential := configInstanceCredential{tenantID: identity.TenantId, appID: identity.AppId, environmentID: identity.EnvironmentId, keyID: identity.KeyId}
	refreshed, err := refreshConfigCenterInstance(ctx, tx, credential, report, labels)
	if err != nil || refreshed {
		return err
	}
	// 没有刷新：要么实例行在刷新间隔内且版本未变，要么还没有登记。
	exists, err := dao.ConfigInstance.Ctx(ctx).TX(tx).Where(do.ConfigInstance{
		TenantId: credential.tenantID, AppId: credential.appID, EnvironmentId: credential.environmentID, ClusterName: report.Cluster,
		DataCenter: report.DataCenter, NamespaceName: report.Namespace, KeyId: credential.keyID, ClientIp: report.ClientIP,
	}).Exist()
	if err != nil || exists {
		return err
	}
	registered, err := dao.ConfigInstance.Ctx(ctx).TX(tx).Where(do.ConfigInstance{
		TenantId: credential.tenantID, AppId: credential.appID, EnvironmentId: credential.environmentID, KeyId: credential.keyID,
	}).Count()
	if err != nil {
		return err
	}
	if registered >= configInstanceCredentialLimit {
		warnConfigInstanceLimit(ctx, credential)
		return nil
	}
	return insertConfigCenterInstance(ctx, tx, credential, report, labels)
}

// refreshConfigCenterInstance 只在实例行超过刷新间隔或版本变化时更新，返回是否更新了已有行。
func refreshConfigCenterInstance(ctx context.Context, tx gdb.TX, credential configInstanceCredential, report configCenterInstanceReport, labels []byte) (bool, error) {
	result, err := tx.ExecContext(ctx, `
		UPDATE config_instance SET labels=$1::jsonb,release_key=$2,last_seen_at=NOW(),updated_at=NOW()
		WHERE tenant_id=$3 AND app_id=$4 AND environment_id=$5 AND cluster_name=$6 AND data_center=$7 AND namespace_name=$8 AND key_id=$9 AND client_ip=$10
			AND (last_seen_at < NOW() - make_interval(secs => $11) OR release_key <> $2)`,
		string(labels), report.ReleaseKey, credential.tenantID, credential.appID, credential.environmentID,
		report.Cluster, report.DataCenter, report.Namespace, credential.keyID, report.ClientIP, configInstanceRefreshInterval.Seconds(),
	)
	if err != nil {
		return false, err
	}
	affected, err := result.RowsAffected()
	return affected > 0, err
}

// insertConfigCenterInstance 新增实例行；同一实例的并发请求已经先插入时保留那一行，不再覆盖。
func insertConfigCenterInstance(ctx context.Context, tx gdb.TX, credential configInstanceCredential, report configCenterInstanceReport, labels []byte) error {
	_, err := tx.ExecContext(ctx, `
		INSERT INTO config_instance
			(id,tenant_id,app_id,environment_id,cluster_name,data_center,namespace_name,key_id,client_ip,labels,release_key,last_seen_at,created_at,updated_at)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10::jsonb,$11,NOW(),NOW(),NOW())
		ON CONFLICT (tenant_id,app_id,environment_id,cluster_name,data_center,namespace_name,key_id,client_ip) DO NOTHING`,
		snowflake.GenID(), credential.tenantID, credential.appID, credential.environmentID, report.Cluster, report.DataCenter, report.Namespace,
		credential.keyID, report.ClientIP, string(labels), report.ReleaseKey,
	)
	return err
}

// warnConfigInstanceLimit 记录 Token 的实例行已达上限；本进程对同一 Token 每个周期只记一次。
func warnConfigInstanceLimit(ctx context.Context, credential configInstanceCredential) {
	now := time.Now()
	if last, ok := configInstanceLimitWarnings.Load(credential); ok {
		if warnedAt, ok := last.(time.Time); ok && now.Sub(warnedAt) < configInstanceLimitWarnInterval {
			return
		}
	}
	configInstanceLimitWarnings.Store(credential, now)
	g.Log().Warningf(ctx, "配置中心实例登记已达上限，新实例不再登记 tenant=%s app=%d environment=%d key=%s limit=%d",
		credential.tenantID, credential.appID, credential.environmentID, credential.keyID, configInstanceCredentialLimit)
}
