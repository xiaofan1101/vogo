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

// openAPIBusinessPermissions 是每个开放 API 对应的后台业务权限。签发、轮换、启用 Token，给角色加开放 API 权限，
// 发布公开接口，都等同于把这项业务能力交出去，操作人自己必须有。配置读取类接口返回的是已发布的配置，
// 对应后台“查看发布及详情”的权限。
var openAPIBusinessPermissions = map[string]string{
	OpenAPIConfigRead:      "config-center:release:list",
	OpenAPIConfigRaw:       "config-center:release:list",
	OpenAPIConfigSubscribe: "config-center:release:list",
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
	required := []string{}
	for _, code := range codes {
		business, ok := openAPIBusinessPermissions[code]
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
