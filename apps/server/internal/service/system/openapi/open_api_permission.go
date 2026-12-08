package openapi

import (
	"context"
	"slices"
	"strings"
	"time"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/os/gtime"

	"vogo/internal/consts"
	"vogo/internal/library/bizctx"
	"vogo/internal/library/i18n"
	"vogo/internal/library/inputerror"
	"vogo/internal/model"
	systemaccess "vogo/internal/service/system/access"
)

const (
	OpenAPIConfigRead      = "openapi:config:read"
	OpenAPIConfigRaw       = "openapi:config:raw"
	OpenAPIConfigSubscribe = "openapi:config:subscribe"
	OpenAPIJobTrigger      = "openapi:job:trigger"
)

var openAPICatalog = []model.OpenAPIPermission{
	{Code: OpenAPIConfigRead, Service: "config", Method: "GET", Path: "/api/v1/configs/{appId}/{cluster}/{namespace}", Kind: "read", Credential: "config"},
	{Code: OpenAPIConfigRaw, Service: "config", Method: "GET", Path: "/api/v1/configfiles/{format}/{appId}/{cluster}/{namespace}", Kind: "read", Credential: "config"},
	{Code: OpenAPIConfigSubscribe, Service: "config", Method: "GET", Path: "/api/v1/notifications/v2", Kind: "subscribe", Credential: "config"},
	{Code: OpenAPIJobTrigger, Service: "job", Method: "POST", Path: "/api/v1/job/trigger", Kind: "execute", Credential: "job"},
}

// openAPIDefaultNameKey 是内置开放 API 默认名称的编码，如 openapi:config:read → openapi.apis.config_read。
func openAPIDefaultNameKey(code string) string {
	return "openapi.apis." + strings.ReplaceAll(strings.TrimPrefix(code, "openapi:"), ":", "_")
}

// openAPIServiceNameKey 是开放 API 所属服务名称的编码。
func openAPIServiceNameKey(service string) string {
	return "openapi.services." + service
}

type openAPIRoleState struct {
	Id          int64
	Status      int
	ValidFrom   *gtime.Time
	ValidUntil  *gtime.Time
	Permissions []string `orm:"api_permissions"`
}

func ValidateOpenAPIPermissions(values []string) error {
	for _, code := range values {
		if !slices.ContainsFunc(openAPICatalog, func(item model.OpenAPIPermission) bool { return item.Code == code }) {
			return inputerror.New(consts.CodeParamInvalid, "openapi.permission_unregistered")
		}
	}
	return nil
}

func openAPIRoleAllows(role openAPIRoleState, code string, now time.Time) bool {
	return role.Id > 0 && systemaccess.RoleEffectiveStatusAt(now, role.Status, role.ValidFrom, role.ValidUntil) == systemaccess.AccountEffectiveStatusActive && slices.Contains(role.Permissions, code)
}

// 配置中心的后台业务权限。后台对所有人都把加密配置显示为 ******，只有“下发加密配置”才能把明文交给客户端。
const (
	configReleaseListPermission = "config-center:release:list"
	ConfigSecretReadPermission  = "config-center:secret:read"
)

// OpenAPIBusinessPermissions 是每个开放 API 对应的后台业务权限。签发、轮换、启用 Token，给角色加开放 API 权限，
// 都等同于把这项业务能力交出去，操作人自己必须有。Token 读配置会拿到加密配置的明文，对应“下发加密配置”；
// 订阅只返回发布版本号，对应查看发布的权限。
var OpenAPIBusinessPermissions = map[string]string{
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

// OpenAPIJobAuthorizer 由任务中心在包初始化时注册，把“能否触发这个任务”收敛到任务中心一处：
// 绑定任务（公开接口发布、Token 签发与轮换）和列出可绑定任务，都与后台手动触发使用同一套
// 数据范围与脚本权限判断。系统模块不能反向依赖任务中心，因此通过注册接入。
type OpenAPIJobAuthorizer interface {
	// AuthorizeJobBindingTx 校验当前操作人能否把任务绑定到开放 API；public 为 true 时还拒绝不允许公开触发的任务。
	AuthorizeJobBindingTx(ctx context.Context, tx gdb.TX, tenantID string, jobID int64, public bool) error
	// JobTriggerOptionsTx 列出当前操作人可绑定到开放 API 的任务。
	JobTriggerOptionsTx(ctx context.Context, tx gdb.TX, tenantID, keyword string, limit int) ([]model.OpenAPIOption, error)
}

var openAPIJobAuthorizer OpenAPIJobAuthorizer

// RegisterOpenAPIJobAuthorizer 只允许注册一次；未注册时绑定任务的操作一律拒绝。
func RegisterOpenAPIJobAuthorizer(authorizer OpenAPIJobAuthorizer) {
	if authorizer == nil || openAPIJobAuthorizer != nil {
		panic("invalid open API job authorizer registration")
	}
	openAPIJobAuthorizer = authorizer
}

// authorizeOpenAPIJobScopeTx 开放 API 范围绑定了任务时，按任务中心的触发授权检查操作人。
func authorizeOpenAPIJobScopeTx(ctx context.Context, tx gdb.TX, tenant string, scope model.OpenAPIScope, public bool) error {
	if scope.JobId <= 0 {
		return nil
	}
	if openAPIJobAuthorizer == nil {
		return managedAPIInvalid("openapi.job_center_not_ready_bind")
	}
	return openAPIJobAuthorizer.AuthorizeJobBindingTx(ctx, tx, tenant, scope.JobId, public)
}

// EnsureOpenAPICodesGrantable 操作人必须有每个开放 API 对应的后台业务权限，不能交出自己没有的能力。
func EnsureOpenAPICodesGrantable(ctx context.Context, codes []string) error {
	return ensureOpenAPIBusinessPermissionsHeld(ctx, codes, OpenAPIBusinessPermissions)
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
			return inputerror.New(consts.CodeParamInvalid, "openapi.permission_unregistered")
		}
		if !slices.Contains(required, business) {
			required = append(required, business)
		}
	}
	for _, business := range required {
		allowed, err := systemaccess.HasAnyAccessCode(ctx, bizctx.UserID(ctx), []string{business})
		if err != nil {
			return err
		}
		if !allowed {
			return inputerror.New(consts.CodeNoPermission, "openapi.grant_requires_permission", i18n.Params{"permission": business})
		}
	}
	return nil
}

// ensureOpenAPITokenGrantable Token 的能力是绑定角色的开放 API 权限加上它的业务范围。
func ensureOpenAPITokenGrantable(ctx context.Context, role openAPIRoleState, scope model.OpenAPIScope) error {
	return EnsureOpenAPICodesGrantable(ctx, append(slices.Clone(role.Permissions), openAPIScopeCodes(scope)...))
}
