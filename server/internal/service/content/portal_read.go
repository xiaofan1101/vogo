package content

import (
	"context"
	"strconv"
	"strings"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"

	"vogo/internal/library/portalread"
	"vogo/internal/library/tenancy"
	"vogo/internal/model"
	tenantruntime "vogo/internal/service/tenant/runtime"
)

// readPortal 读官网的一项公开内容：先按 tenantID 或 host 找到租户（规则见 PublicConfig），再用 load 查库。
// kind 和 params 是决定结果的全部参数，相同的在内存里共用一份（见 portalread）；kind 为空时不缓存，只受官网同时查库的上限约束。
// 返回值由多个请求共用，调用方不能修改。
func readPortal[T any](ctx context.Context, s *Service, tenantID, host, kind string, params []string, load func(ctx context.Context, site *model.TenantPublicConfigOutput) (T, error)) (T, error) {
	host = tenantruntime.PublicHost(ctx, host)
	loadSite := func(ctx context.Context) (portalread.Loaded[T], error) {
		var loaded portalread.Loaded[T]
		site, err := s.tenantRuntimeSvc.PublicConfig(ctx, &model.TenantPublicConfigInput{TenantId: tenantID, Host: host})
		if err != nil {
			return loaded, err
		}
		// 版本在查内容之前取：查的过程中后台保存了新内容时，这份旧内容不会再被使用。
		version, ok := portalread.Version(ctx, site.TenantId)
		loaded.TenantID, loaded.Version, loaded.Cacheable = site.TenantId, version, ok && !site.Partial
		loaded.Value, err = load(ctx, site)
		return loaded, err
	}
	// 已经在事务里（未提交的数据）时直接读，既不放进缓存，也不占官网的名额。
	if gdb.TXFromCtx(ctx, g.DB().GetGroup()) != nil {
		loaded, err := loadSite(ctx)
		return loaded.Value, err
	}
	key := ""
	if kind != "" {
		key = strings.Join(append([]string{kind, tenantID, host}, params...), "\x00")
	}
	return portalread.Read(ctx, key, loadSite)
}

func pageParams(page, pageSize int) []string {
	return []string{strconv.Itoa(page), strconv.Itoa(pageSize)}
}

// writePortalContent 在租户事务里修改会显示在官网上的内容，提交后让官网的缓存失效。
func writePortalContent(ctx context.Context, tenantID string, fn func(ctx context.Context, tx gdb.TX) error) error {
	if err := tenancy.WithTenantContext(ctx, tenantID, fn); err != nil {
		return err
	}
	tenancy.AfterCommit(ctx, func(ctx context.Context) { portalread.Invalidate(ctx, tenantID) })
	return nil
}
