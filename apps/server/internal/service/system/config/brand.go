package config

import (
	"context"
	"net/url"
	"regexp"
	"strings"
	"unicode"

	"github.com/gogf/gf/v2/database/gdb"

	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/dbmodel"
	"vogo/internal/inputerror"
	"vogo/internal/tenancy"
)

// BrandGroup 是品牌设置分组；租户能否修改由套餐的「允许自定义品牌」决定，平台的品牌是所有租户的默认品牌。
const BrandGroup = "brand"

const (
	BrandLogoKey              = "brand.logo"
	BrandLogoDarkKey          = "brand.logoDark"
	BrandFaviconKey           = "brand.favicon"
	BrandPrimaryColorKey      = "brand.primaryColor"
	BrandDefaultAppearanceKey = "brand.defaultAppearance"
	BrandLoginSloganKey       = "brand.loginSlogan"
	BrandLoginBackgroundKey   = "brand.loginBackground"
)

var colorPattern = regexp.MustCompile(`^#[0-9a-fA-F]{6}$`)

// isImageAddress 与官网图片的校验规则一致：https 地址，或以 / 开头、不含空白和反斜杠的站内路径。
func isImageAddress(value string) bool {
	if strings.IndexFunc(value, func(r rune) bool { return unicode.IsSpace(r) || unicode.IsControl(r) }) >= 0 {
		return false
	}
	if strings.HasPrefix(value, "/") {
		return !strings.HasPrefix(value, "//") && !strings.Contains(value, "\\")
	}
	parsed, err := url.Parse(value)
	return err == nil && parsed.Scheme == "https" && parsed.Host != "" && parsed.User == nil
}

// customBrandAllowed 判断租户的套餐是否允许自定义品牌；平台租户始终允许。在独立的平台事务里查询，不改变调用方事务。
func (s *sConfig) customBrandAllowed(ctx context.Context, tenantId string) (bool, error) {
	if tenantId == consts.DefaultTenantId {
		return true, nil
	}
	scope, err := tenancy.Service().GetTenantScope(ctx, consts.DefaultTenantId)
	if err != nil {
		return false, err
	}
	var allowed bool
	err = tenancy.Service().WithResolvedTenantContext(ctx, scope, gdb.PropagationRequiresNew, func(ctx context.Context, tx gdb.TX) error {
		value, err := dbmodel.PublicTX(ctx, tx, dao.Tenant).As("t").
			InnerJoin("public."+dao.TenantPackage.Table()+" p", "p.id=t.package_id AND p.deleted_at IS NULL").
			Where("t.id", tenantId).WhereNull("t.deleted_at").Value("p.allow_custom_brand")
		allowed = value.Bool()
		return err
	})
	return allowed, err
}

// brandLocked 判断租户的品牌设置是否被套餐锁定；平台租户不锁定。
func (s *sConfig) brandLocked(ctx context.Context, tenant string) (bool, error) {
	allowed, err := s.customBrandAllowed(ctx, tenant)
	return !allowed, err
}

// checkCustomBrandAllowed 套餐不允许自定义品牌时拒绝保存品牌设置；恢复默认不受限制。
func (s *sConfig) checkCustomBrandAllowed(ctx context.Context, tenant string, values map[string]string) error {
	for key := range values {
		if def, _ := DefinitionFor(key); def.Group != BrandGroup {
			continue
		}
		allowed, err := s.customBrandAllowed(ctx, tenant)
		if err != nil {
			return err
		}
		if !allowed {
			return inputerror.Invalid("当前套餐不支持自定义品牌")
		}
		return nil
	}
	return nil
}
