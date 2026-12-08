package configcenter

import (
	"context"

	"github.com/gogf/gf/v2/database/gdb"

	"vogo/internal/dao"
	"vogo/internal/model/do"
	systemaccess "vogo/internal/service/system/access"
	systemopenapi "vogo/internal/service/system/openapi"
)

// 加密配置的明文只交给 Token，签发读配置 Token 要求“下发加密配置”（见 system/open_api_permission.go）。
// 密文只绑定租户和配置键，同步到其他环境、通过公开和关联交给其他应用后，那里的 Token 都能读到明文，
// 所以这些操作同样要求操作人持有“下发加密配置”。

// configSecretHoldingPath 在发布快照中查找任一 secret 为 true 的配置项。
const configSecretHoldingPath = `$.* ? (@.secret == true)`

// 缺少“下发加密配置”时的提示编码。
const (
	syncSecretDeniedKey    = "config_center.sync_secret_denied"
	publishSecretDeniedKey = "config_center.publish_secret_denied"
	linkSecretDeniedKey    = "config_center.link_secret_denied"
)

func requireConfigSecretRead(ctx context.Context, key string) error {
	allowed, err := systemaccess.HasAnyAccessCode(ctx, userIDFromContext(ctx), []string{systemopenapi.ConfigSecretReadPermission})
	if err != nil {
		return err
	}
	if !allowed {
		return configCenterPermissionError(key)
	}
	return nil
}

func configCenterSyncItemsHoldSecret(items []configCenterSyncItem) bool {
	for _, item := range items {
		if item.IsSecret {
			return true
		}
	}
	return false
}

// namespaceHoldsSecretTx 草稿（含回收站）或任一发布快照里有加密配置都算：客户端读的是发布快照，
// 回滚和回收站恢复都能把历史里的加密配置重新带回来。
func namespaceHoldsSecretTx(ctx context.Context, tx gdb.TX, tenantID string, namespaceID int64) (bool, error) {
	holds, err := dao.ConfigItem.Ctx(ctx).TX(tx).Unscoped().Where(do.ConfigItem{TenantId: tenantID, NamespaceId: namespaceID, IsSecret: true}).Exist()
	if err != nil || holds {
		return holds, err
	}
	return dao.ConfigRelease.Ctx(ctx).TX(tx).Where(do.ConfigRelease{TenantId: tenantID, NamespaceId: namespaceID}).
		Where("jsonb_path_exists(snapshot, ?::jsonpath)", configSecretHoldingPath).Exist()
}

// requireSecretReadToShareTx 命名空间从其他应用不可读变为可读（设为公开、建立或重新启用关联）且含加密配置时，
// 要求操作人持有“下发加密配置”；已共享状态下的其他修改和取消共享不受限制。
func requireSecretReadToShareTx(ctx context.Context, tx gdb.TX, tenantID string, namespaceID int64, wasShared, shared bool, key string) error {
	if !shared || wasShared {
		return nil
	}
	holds, err := namespaceHoldsSecretTx(ctx, tx, tenantID, namespaceID)
	if err != nil || !holds {
		return err
	}
	return requireConfigSecretRead(ctx, key)
}

// namespaceSharedVisible 公开且启用的命名空间才能被其他应用关联和读取。
func namespaceSharedVisible(isPublic bool, status int) bool {
	return isPublic && status == 1
}
