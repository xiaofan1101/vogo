package config

import (
	"context"
	"net/url"
	"regexp"
	"strings"
	"unicode"

	"github.com/gogf/gf/v2/database/gdb"

	"vogo/internal/bizctx"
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
	BrandLoginImageKey        = "brand.loginImage"
)

// 页脚信息分组：不受白标开关限制，备案号跟着域名走，使用自有域名的租户必须能填自己的备案号。
const (
	FooterGroup             = "footer"
	FooterCopyrightOwnerKey = "footer.copyrightOwner"
	FooterICPKey            = "footer.icp"
	FooterServicePhoneKey   = "footer.servicePhone"
	FooterServiceEmailKey   = "footer.serviceEmail"
)

var colorPattern = regexp.MustCompile(`^#[0-9a-fA-F]{6}$`)

var emailPattern = regexp.MustCompile(`^[^@\s]+@[^@\s]+\.[^@\s]+$`)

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

// Brand 是租户当前生效的品牌。
type Brand struct {
	SystemName        string
	Logo              string
	LogoDark          string
	Favicon           string
	PrimaryColor      string
	DefaultAppearance string
	LoginSlogan       string
	LoginImage        string
}

// BrandForTenant 一次读出租户生效的品牌：套餐允许时取租户自己的值，没有设置的项继承平台，平台也没有时用默认值；
// 存储的值不合法（例如从备份恢复）时按默认值处理。套餐不允许时整套使用平台品牌。
func (s *sConfig) BrandForTenant(ctx context.Context, tenantId string) (Brand, error) {
	tenantId = bizctx.NormalizeTenantID(tenantId)
	keys := make([]string, 0, len(definitions))
	for _, def := range definitions {
		if def.Group == BrandGroup {
			keys = append(keys, def.Key)
		}
	}
	platform, err := s.platformValues(ctx, keys)
	if err != nil {
		return Brand{}, err
	}
	own := map[string]string{}
	if tenantId != consts.DefaultTenantId {
		allowed, err := s.customBrandAllowed(ctx, tenantId)
		if err != nil {
			return Brand{}, err
		}
		if allowed {
			if own, err = s.tenantValues(ctx, tenantId, keys); err != nil {
				return Brand{}, err
			}
		}
	}
	value := func(key string) string {
		def, _ := DefinitionFor(key)
		for _, source := range []map[string]string{own, platform} {
			if v, ok := source[key]; ok && def.Validate(v) == nil {
				return strings.TrimSpace(v)
			}
		}
		return def.Default
	}
	return Brand{
		SystemName: value(BrandSystemNameKey), Logo: value(BrandLogoKey), LogoDark: value(BrandLogoDarkKey),
		Favicon: value(BrandFaviconKey), PrimaryColor: value(BrandPrimaryColorKey),
		DefaultAppearance: value(BrandDefaultAppearanceKey), LoginSlogan: value(BrandLoginSloganKey),
		LoginImage: value(BrandLoginImageKey),
	}, nil
}
