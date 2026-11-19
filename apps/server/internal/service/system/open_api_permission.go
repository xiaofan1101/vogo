package system

import (
	"context"
	"slices"
	"time"

	"github.com/gogf/gf/v2/errors/gcode"
	"github.com/gogf/gf/v2/errors/gerror"
	"github.com/gogf/gf/v2/os/gtime"

	"vogo/internal/bizctx"
	"vogo/internal/consts"
	"vogo/internal/model"
)

const (
	OpenAPIConfigRead      = "openapi:config:read"
	OpenAPIConfigRaw       = "openapi:config:raw"
	OpenAPIConfigSubscribe = "openapi:config:subscribe"
	OpenAPIJobTrigger      = "openapi:job:trigger"
)

var openAPICatalog = []model.OpenAPIPermission{
	{Code: OpenAPIConfigRead, Service: "config", Name: "读取发布配置", NameEn: "Read published configuration", Method: "GET", Path: "/api/v1/configs/{appId}/{cluster}/{namespace}", Kind: "read", Credential: "config"},
	{Code: OpenAPIConfigRaw, Service: "config", Name: "读取原始格式配置", NameEn: "Read raw configuration", Method: "GET", Path: "/api/v1/configfiles/{format}/{appId}/{cluster}/{namespace}", Kind: "read", Credential: "config"},
	{Code: OpenAPIConfigSubscribe, Service: "config", Name: "订阅配置变更", NameEn: "Subscribe to configuration changes", Method: "GET", Path: "/api/v1/notifications/v2", Kind: "subscribe", Credential: "config"},
	{Code: OpenAPIJobTrigger, Service: "job", Name: "外部触发任务", NameEn: "Trigger a job", Method: "POST", Path: "/api/v1/job/trigger", Kind: "execute", Credential: "job"},
}

type openAPIRoleState struct {
	Id          int64
	Status      int
	ValidFrom   *gtime.Time
	ValidUntil  *gtime.Time
	Permissions []string `orm:"api_permissions"`
}

func validateOpenAPIPermissions(values []string) error {
	for _, code := range values {
		if !slices.ContainsFunc(openAPICatalog, func(item model.OpenAPIPermission) bool { return item.Code == code }) {
			return gerror.NewCode(gcode.New(consts.CodeParamInvalid, "", nil), "开放 API 权限未登记或不允许通配授权")
		}
	}
	return nil
}

func openAPIRoleAllows(role openAPIRoleState, code string, now time.Time) bool {
	return role.Id > 0 && RoleEffectiveStatusAt(now, role.Status, role.ValidFrom, role.ValidUntil) == AccountEffectiveStatusActive && slices.Contains(role.Permissions, code)
}

// 配置中心的后台业务权限。后台对所有人都把加密配置显示为 ******，只有“下发加密配置”才能把明文交给客户端。
const (
	configReleaseListPermission = "config-center:release:list"
	ConfigSecretReadPermission  = "config-center:secret:read"
)

// openAPIBusinessPermissions 是每个开放 API 对应的后台业务权限。签发、轮换、启用 Token，给角色加开放 API 权限，
// 都等同于把这项业务能力交出去，操作人自己必须有。Token 读配置会拿到加密配置的明文，对应“下发加密配置”；
// 订阅只返回发布版本号，对应查看发布的权限。
var openAPIBusinessPermissions = map[string]string{
	OpenAPIConfigRead:      ConfigSecretReadPermission,
	OpenAPIConfigRaw:       ConfigSecretReadPermission,
	OpenAPIConfigSubscribe: configReleaseListPermission,
	OpenAPIJobTrigger:      "job-center:job:trigger",
}

// publicOpenAPIBusinessPermissions 发布公开接口所需的业务权限。公开接口不返回加密配置，读配置只要求查看发布的权限。
var publicOpenAPIBusinessPermissions = map[string]string{
	OpenAPIConfigRead:      configReleaseListPermission,
	OpenAPIConfigRaw:       configReleaseListPermission,
	OpenAPIConfigSubscribe: configReleaseListPermission,
	OpenAPIJobTrigger:      "job-center:job:trigger",
}

// openAPIScopeCodes 返回业务范围能用到的开放 API：选了配置应用就能读配置，选了任务就能触发任务。
func openAPIScopeCodes(scope model.OpenAPIScope) []string {
	codes := []string{}
	if scope.ConfigAppId > 0 {
		codes = append(codes, OpenAPIConfigRead)
	}
	if scope.JobId > 0 {
		codes = append(codes, OpenAPIJobTrigger)
	}
	return codes
}

// ensureOpenAPICodesGrantable 操作人必须有每个开放 API 对应的后台业务权限，不能交出自己没有的能力。
func ensureOpenAPICodesGrantable(ctx context.Context, codes []string) error {
	return ensureOpenAPIBusinessPermissionsHeld(ctx, codes, openAPIBusinessPermissions)
}

// ensurePublicOpenAPIGrantable 启用的公开接口任何人都能调用，操作人必须有它对应的后台业务权限。
func ensurePublicOpenAPIGrantable(ctx context.Context, code string) error {
	return ensureOpenAPIBusinessPermissionsHeld(ctx, []string{code}, publicOpenAPIBusinessPermissions)
}

func ensureOpenAPIBusinessPermissionsHeld(ctx context.Context, codes []string, businessPermissions map[string]string) error {
	required := []string{}
	for _, code := range codes {
		business, ok := businessPermissions[code]
		if !ok {
			return gerror.NewCode(gcode.New(consts.CodeParamInvalid, "", nil), "开放 API 权限未登记或不允许通配授权")
		}
		if !slices.Contains(required, business) {
			required = append(required, business)
		}
	}
	for _, business := range required {
		allowed, err := Menu().HasAnyAccessCode(ctx, bizctx.UserID(ctx), []string{business})
		if err != nil {
			return err
		}
		if !allowed {
			return gerror.NewCode(gcode.New(consts.CodeNoPermission, "", nil), "不能授出自己没有的开放 API 能力：需要「"+business+"」权限")
		}
	}
	return nil
}

// ensureOpenAPITokenGrantable Token 的能力是绑定角色的开放 API 权限加上它的业务范围。
func ensureOpenAPITokenGrantable(ctx context.Context, role openAPIRoleState, scope model.OpenAPIScope) error {
	return ensureOpenAPICodesGrantable(ctx, append(slices.Clone(role.Permissions), openAPIScopeCodes(scope)...))
}
