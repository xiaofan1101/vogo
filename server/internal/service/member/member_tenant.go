package member

import (
	"context"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/os/gtime"

	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/library/inputerror"
	"vogo/internal/library/pgmodel"
	"vogo/internal/model/do"
	"vogo/internal/model/entity"
)

// memberTenantUsable 是会员门户唯一的租户可用规则：租户启用且未到期。停用、已过期和宽限期的租户，会员不能登录、注册，
// 已登录的请求也拒绝。OAuth、短信、扫码入口（memberTenantForHost）、密码登录和注册、已登录请求的会话校验都按这一条判断；
// 官网文章、文档等公开页面不经过这里。
func memberTenantUsable(row entity.Tenant) bool {
	return row.Id != "" && row.Status == consts.TenantStatusEnabled && (row.ExpireAt == nil || !row.ExpireAt.Before(gtime.Now()))
}

// memberTenantUsableIn 用给定的查询读取未删除的租户并按 memberTenantUsable 判断；读不到租户按不可用处理。
func memberTenantUsableIn(query *gdb.Model, tenantId string) (bool, error) {
	var row entity.Tenant
	if err := query.Fields("id,status,expire_at").Where(do.Tenant{Id: tenantId}).WhereNull("deleted_at").Scan(&row); err != nil && !pgmodel.IsNoRows(err) {
		return false, err
	}
	return memberTenantUsable(row), nil
}

// ensureMemberTenantUsable 用于会员登录和注册：租户不可用时返回给会员看的提示。
func ensureMemberTenantUsable(ctx context.Context, tenantId string) error {
	usable, err := memberTenantUsableIn(pgmodel.Public(ctx, dao.Tenant), tenantId)
	if err != nil {
		return err
	}
	if !usable {
		return inputerror.Invalid("member.portal_unavailable")
	}
	return nil
}
