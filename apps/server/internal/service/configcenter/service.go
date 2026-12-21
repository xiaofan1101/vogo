package configcenter

import (
	"context"
	"errors"
	"regexp"

	"github.com/lib/pq"

	"vogo/internal/consts"
	"vogo/internal/library/bizctx"
	"vogo/internal/library/envelope"
	"vogo/internal/library/i18n"
	"vogo/internal/library/inputerror"
)

var (
	appCodePattern       = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{1,63}$`)
	environmentPattern   = regexp.MustCompile(`^[A-Z][A-Z0-9_-]{1,31}$`)
	clusterPattern       = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{0,63}$`)
	namespaceNamePattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{0,127}$`)
	itemKeyPattern       = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{0,255}$`)
)

type Service struct{}

func New() *Service { return &Service{} }

func tenantIDFromContext(ctx context.Context) string {
	return bizctx.TenantID(ctx)
}

func userIDFromContext(ctx context.Context) int64 {
	return bizctx.UserID(ctx)
}

// configCenterError 创建参数或业务校验不通过的报错；key 是翻译表里的编码（config_center.*）。
func configCenterError(key string, params ...i18n.Params) error {
	return inputerror.Invalid(key, params...)
}

// configReleaseReviewPermission 是审批配置发布的按钮权限，关闭环境审批同样要求它。
const configReleaseReviewPermission = "config-center:release:review"

// configNamespaceManagePermission 是新建、修改、删除命名空间的权限，跨环境同步要新建目标命名空间时也要它。
const configNamespaceManagePermission = "config-center:namespace:manage"

// configCenterPermissionError 创建缺少权限的报错；key 是翻译表里的编码（config_center.*）。
func configCenterPermissionError(key string) error {
	return inputerror.New(consts.CodeNoPermission, key)
}

func isUniqueViolation(err error) bool {
	var pqErr *pq.Error
	return errors.As(err, &pqErr) && pqErr.Code == "23505"
}

func normalizePage(page, pageSize int) (int, int) {
	if page < 1 {
		page = 1
	}
	if pageSize < 1 {
		pageSize = 20
	}
	if pageSize > 200 {
		pageSize = 200
	}
	return page, pageSize
}

// configCenterValuePurpose 是敏感配置值的用途前缀，后接配置键：密文绑定租户和配置键，复制到其他租户或其他配置键的密文无法解密。
// 同步、回滚等在同一租户内按相同配置键复制密文的流程不受影响；把密文带到其他环境或其他应用另需“下发加密配置”权限，见 secret_scope.go。
const configCenterValuePurpose = "config_center.item"

func init() {
	envelope.RegisterField(envelope.Field{Table: "shared.config_item", Column: "value"})
	envelope.RegisterField(envelope.Field{Table: "shared.config_release", Column: "snapshot", JSON: true})
}

func ItemPurpose(itemKey string) string {
	return configCenterValuePurpose + ":" + itemKey
}

func encryptConfigCenterValue(ctx context.Context, tenantID, itemKey, plain string) (string, error) {
	return envelope.EncryptText(ctx, tenantID, 0, ItemPurpose(itemKey), plain)
}

func decryptConfigCenterValue(ctx context.Context, tenantID, itemKey, encrypted string) (string, error) {
	return envelope.DecryptText(ctx, tenantID, 0, ItemPurpose(itemKey), encrypted)
}
