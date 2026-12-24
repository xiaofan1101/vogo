package config

import (
	"context"
	"encoding/json"
	"strings"
	"time"

	"github.com/gogf/gf/v2/frame/g"

	"vogo/internal/consts"
	"vogo/internal/library/bizctx"
	"vogo/internal/library/portalread"
	"vogo/internal/library/safelog"
)

const (
	publicProfileCachePrefix = "vogo:config:public-profile:"
	// publicProfileVersionPrefix 存平台和各租户的版本号，保存品牌或页脚后加一。
	publicProfileVersionPrefix = "vogo:config:public-profile-version:"
	publicProfileCacheTTL      = 5 * time.Minute
)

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

// Footer 是租户自己的页脚信息；版权所有方为空时由调用方使用系统名称。
type Footer struct {
	CopyrightOwner string
	ICP            string
	ServicePhone   string
	ServiceEmail   string
}

// PublicProfile 是登录页和官网共用的品牌与页脚信息，按租户缓存。
type PublicProfile struct {
	Brand  Brand
	Footer Footer
	// PlatformICP 是平台的备案号：租户没有绑定自有域名、在平台域名下访问时使用。
	PlatformICP string
}

// PublicProfileForTenant 返回租户生效的品牌与页脚信息，按租户缓存，保存相关设置时清除。
// 品牌：套餐允许时取租户自己的值，没有设置的项继承平台，不允许时整套使用平台品牌。
// 页脚：租户自己的值优先，备案号以外的项继承平台。存储的值不合法时按默认值处理。
func (s *Service) PublicProfileForTenant(ctx context.Context, tenantId string) (PublicProfile, error) {
	tenantId = bizctx.NormalizeTenantID(tenantId)
	cacheKey, cacheable := publicProfileCacheKey(ctx, tenantId)
	if cacheable {
		if profile, ok := cachedPublicProfile(ctx, cacheKey); ok {
			return profile, nil
		}
	}
	allowed, err := s.customBrandAllowed(ctx, tenantId)
	if err != nil {
		return PublicProfile{}, err
	}
	brand, _, err := s.effectiveValuesForTenant(ctx, tenantId, BrandGroup, allowed)
	if err != nil {
		return PublicProfile{}, err
	}
	footer, platformFooter, err := s.effectiveValuesForTenant(ctx, tenantId, FooterGroup, true)
	if err != nil {
		return PublicProfile{}, err
	}
	profile := PublicProfile{
		Brand: Brand{
			SystemName: brand[BrandSystemNameKey], Logo: brand[BrandLogoKey], LogoDark: brand[BrandLogoDarkKey],
			Favicon: brand[BrandFaviconKey], PrimaryColor: brand[BrandPrimaryColorKey],
			DefaultAppearance: brand[BrandDefaultAppearanceKey], LoginSlogan: brand[BrandLoginSloganKey],
			LoginImage: brand[BrandLoginImageKey],
		},
		Footer: Footer{
			CopyrightOwner: footer[FooterCopyrightOwnerKey], ICP: footer[FooterICPKey],
			ServicePhone: footer[FooterServicePhoneKey], ServiceEmail: footer[FooterServiceEmailKey],
		},
		PlatformICP: platformFooter[FooterICPKey],
	}
	if cacheable {
		cachePublicProfile(ctx, cacheKey, profile)
	}
	return profile, nil
}

// InvalidatePublicProfile 让租户的品牌与页脚缓存失效：加大版本号，旧版本的缓存不再被读取、到期后自然清除。
// 平台的版本号在所有租户的缓存键里，平台的变化影响所有租户。
func (s *Service) InvalidatePublicProfile(ctx context.Context, tenantId string) {
	tenantId = bizctx.NormalizeTenantID(tenantId)
	portalread.Invalidate(ctx, tenantId)
	if _, err := g.Redis().Incr(ctx, publicProfileVersionPrefix+tenantId); err != nil {
		g.Log().Warningf(ctx, "清除品牌与页脚缓存失败 tenant=%s error=%s", tenantId, safelog.DiagnosticError(err))
	}
}

// publicProfileCacheKey 在读取配置之前取好带版本号的缓存键：保存前开始读取的请求即使在保存清缓存之后才写入，
// 写的也是旧版本的键，之后的请求不会读到旧值。Redis 不可用时不使用缓存。
func publicProfileCacheKey(ctx context.Context, tenantId string) (string, bool) {
	versionKeys := []string{publicProfileVersionPrefix + consts.DefaultTenantId}
	if tenantId != consts.DefaultTenantId {
		versionKeys = append(versionKeys, publicProfileVersionPrefix+tenantId)
	}
	versions, err := g.Redis().MGet(ctx, versionKeys...)
	if err != nil {
		g.Log().Warningf(ctx, "读取品牌与页脚缓存版本失败 error=%s", safelog.DiagnosticError(err))
		return "", false
	}
	key := publicProfileCachePrefix + tenantId
	for _, versionKey := range versionKeys {
		key += ":" + versions[versionKey].String()
	}
	return key, true
}

// effectiveValuesForTenant 一次读出一个分组的生效值和平台的值（平台、租户各查询一次）：
// useOwn 为 true 时租户自己的值优先，可继承的项没有自己的值时用平台的值，都没有或不合法时用默认值。
// 平台租户自己的值就是平台的值。
func (s *Service) effectiveValuesForTenant(ctx context.Context, tenantId, group string, useOwn bool) (map[string]string, map[string]string, error) {
	defs := make([]Definition, 0, len(definitions))
	keys := make([]string, 0, len(definitions))
	for _, def := range definitions {
		if def.Group == group {
			defs, keys = append(defs, def), append(keys, def.Key)
		}
	}
	platform, err := s.platformValues(ctx, keys)
	if err != nil {
		return nil, nil, err
	}
	own := map[string]string{}
	switch {
	case tenantId == consts.DefaultTenantId:
		own = platform
	case useOwn:
		if own, err = s.tenantValues(ctx, tenantId, keys); err != nil {
			return nil, nil, err
		}
	}
	values := make(map[string]string, len(defs))
	platformValid := make(map[string]string, len(defs))
	for _, def := range defs {
		platformValid[def.Key] = validOr(def, platform[def.Key], def.Default)
		values[def.Key] = def.Default
		if v, ok := own[def.Key]; ok && def.Validate(v) == nil {
			values[def.Key] = strings.TrimSpace(v)
		} else if def.Inherit {
			values[def.Key] = platformValid[def.Key]
		}
	}
	return values, platformValid, nil
}

func validOr(def Definition, value, fallback string) string {
	if value != "" && def.Validate(value) == nil {
		return strings.TrimSpace(value)
	}
	return fallback
}

// 缓存只是加速，读写失败时记录日志并直接查库。
func cachedPublicProfile(ctx context.Context, cacheKey string) (PublicProfile, bool) {
	value, err := g.Redis().Get(ctx, cacheKey)
	if err != nil {
		g.Log().Warningf(ctx, "读取品牌与页脚缓存失败 error=%s", safelog.DiagnosticError(err))
		return PublicProfile{}, false
	}
	if value.IsEmpty() {
		return PublicProfile{}, false
	}
	var profile PublicProfile
	if err := json.Unmarshal(value.Bytes(), &profile); err != nil {
		return PublicProfile{}, false
	}
	return profile, true
}

func cachePublicProfile(ctx context.Context, cacheKey string, profile PublicProfile) {
	raw, err := json.Marshal(profile)
	if err != nil {
		return
	}
	if err := g.Redis().SetEX(ctx, cacheKey, string(raw), int64(publicProfileCacheTTL.Seconds())); err != nil {
		g.Log().Warningf(ctx, "写入品牌与页脚缓存失败 error=%s", safelog.DiagnosticError(err))
	}
}
