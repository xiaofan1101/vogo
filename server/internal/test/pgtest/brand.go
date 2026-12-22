package pgtest

import (
	"context"
	"strconv"
	"testing"

	"github.com/gogf/gf/v2/frame/g"

	"vogo/utility/snowflake"
)

// AllowCustomBrand 给租户绑定一个允许自定义品牌的套餐并返回套餐 ID，测试结束后删除套餐。
func AllowCustomBrand(t *testing.T, tenantID string) string {
	t.Helper()
	ctx := context.Background()
	packageID := "brand_" + strconv.FormatInt(snowflake.GenID(), 10)
	if _, err := g.DB().Exec(ctx, `INSERT INTO public.tenant_package (id, name, code, allow_custom_brand)
		VALUES ($1, 'custom brand regression', $1, TRUE)`, packageID); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if _, err := g.DB().Exec(context.Background(), "DELETE FROM public.tenant_package WHERE id=$1", packageID); err != nil {
			t.Errorf("cleanup custom brand package: %v", err)
		}
	})
	if _, err := g.DB().Exec(ctx, "UPDATE public.tenant SET package_id=$1 WHERE id=$2", packageID, tenantID); err != nil {
		t.Fatal(err)
	}
	return packageID
}
