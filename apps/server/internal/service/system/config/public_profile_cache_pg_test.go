package config

import (
	"context"
	"testing"

	"vogo/internal/testutil/pgtest"
)

// 登录页的请求在保存前读到旧值、在保存清缓存之后才写入缓存时，旧值不能被之后的请求读到。
func TestStalePublicProfileWritesAreIgnoredAfterInvalidationPostgres(t *testing.T) {
	tenantID := pgtest.NewTenant(t)
	ctx := context.Background()
	key, ok := publicProfileCacheKey(ctx, tenantID)
	if !ok {
		t.Fatal("the cache key must be available with Redis")
	}
	Config().InvalidatePublicProfile(ctx, tenantID)
	cachePublicProfile(ctx, key, PublicProfile{Brand: Brand{SystemName: "保存前读到的旧名称"}})
	profile, err := Config().PublicProfileForTenant(ctx, tenantID)
	if err != nil {
		t.Fatal(err)
	}
	if profile.Brand.SystemName == "保存前读到的旧名称" {
		t.Fatal("a profile written after the invalidation from a read before it must not be served")
	}
}
