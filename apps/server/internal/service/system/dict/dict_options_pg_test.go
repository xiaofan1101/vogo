package dict

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"

	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/library/bizctx"
	"vogo/internal/library/tenancy"
	"vogo/internal/model"
	"vogo/internal/model/do"
	"vogo/internal/test/bizfixture"
	"vogo/internal/test/pgtest"
	"vogo/utility/snowflake"
)

func dictOptionValues(options []model.DictOption) string {
	values := make([]string, 0, len(options))
	for _, option := range options {
		values = append(values, option.Value)
	}
	return strings.Join(values, ",")
}

// 租户继承平台字典，可以用同编码字典覆盖平台的普通字典，停用后既不下发也不回退到平台字典。
// sys_ 开头的编码只给平台用：租户照样继承这些字典，但不能新建、导入或改出这个前缀的编码。
func TestDictOptionsInheritPlatformDictionariesPostgres(t *testing.T) {
	tenantID := pgtest.NewTenant(t)
	platformType := createPlatformDict(t, tenantID, "platform_dict")
	reservedType := createPlatformDict(t, tenantID, "sys_platform_dict")
	ctx := bizctx.WithValues(context.Background(), bizctx.Values{TenantID: tenantID, UserID: snowflake.GenID()})

	options, err := NewDictDataService().Options(ctx, []string{"sys_user_gender", platformType, reservedType, "missing_type"})
	if err != nil {
		t.Fatal(err)
	}
	if got := dictOptionValues(options["sys_user_gender"]); got != "0,1,2" {
		t.Fatalf("tenant must see the platform gender dictionary, got %q", got)
	}
	for _, inherited := range []string{platformType, reservedType} {
		if got := dictOptionValues(options[inherited]); got != "1" {
			t.Fatalf("tenant must see the platform dictionary %s, got %q", inherited, got)
		}
	}
	if missing, ok := options["missing_type"]; !ok || len(missing) != 0 {
		t.Fatalf("an unknown dictionary must come back empty, got %#v", options)
	}

	// 租户不能占用 sys_ 前缀：内置字典、平台的普通 sys_ 字典和平台还没有的 sys_ 编码，
	// 新建、导入、把自己的字典改成这种编码都要拒绝。
	ownType := fmt.Sprintf("own_dict_%d", snowflake.GenID())
	if err := NewDictTypeService().Create(ctx, &model.DictTypeCreateInput{Name: "自有字典", Type: ownType, Status: 1}); err != nil {
		t.Fatal(err)
	}
	ownId := dictTypeIdForTenant(t, ctx, tenantID, ownType)
	for _, reserved := range []string{"sys_user_gender", reservedType, fmt.Sprintf("sys_tenant_dict_%d", snowflake.GenID())} {
		attempts := map[string]func() error{
			"create": func() error {
				return NewDictTypeService().Create(ctx, &model.DictTypeCreateInput{Name: "平台编码", Type: reserved, Status: 1})
			},
			"import": func() error {
				_, err := NewDictTypeService().Import(ctx, &model.DictTransfer{Dictionaries: []model.DictTransferType{{Name: "平台编码", Type: reserved, Status: 1}}})
				return err
			},
			"rename": func() error {
				return NewDictTypeService().Update(ctx, &model.DictTypeUpdateInput{Id: ownId, DictTypeCreateInput: model.DictTypeCreateInput{Name: "自有字典", Type: reserved, Status: 1}})
			},
		}
		for name, attempt := range attempts {
			if err := attempt(); err == nil || !strings.Contains(err.Error(), "sys_") {
				t.Fatalf("a tenant must not %s a dictionary with the platform code %s, got %v", name, reserved, err)
			}
		}
	}
	if options, err = NewDictDataService().Options(ctx, []string{"sys_user_gender", reservedType}); err != nil {
		t.Fatal(err)
	}
	if got := dictOptionValues(options["sys_user_gender"]) + "|" + dictOptionValues(options[reservedType]); got != "0,1,2|1" {
		t.Fatalf("platform sys_ dictionaries must stay in effect, got %q", got)
	}

	// 租户建立同编码字典后覆盖平台的普通字典，缓存随之失效。
	if err := NewDictTypeService().Create(ctx, &model.DictTypeCreateInput{Name: "等级", Type: platformType, Status: 1}); err != nil {
		t.Fatal(err)
	}
	if err := NewDictDataService().Create(ctx, &model.DictDataCreateInput{DictType: platformType, Label: "特级", Value: "9", Status: 1}); err != nil {
		t.Fatal(err)
	}
	if options, err = NewDictDataService().Options(ctx, []string{platformType}); err != nil {
		t.Fatal(err)
	}
	if got := dictOptionValues(options[platformType]); got != "9" {
		t.Fatalf("tenant dictionary must override the platform one, got %q", got)
	}

	// 停用的字典类型不再下发数据，也不回退到平台字典。
	if err := NewDictTypeService().SetStatus(ctx, []int64{dictTypeIdForTenant(t, ctx, tenantID, platformType)}, 2); err != nil {
		t.Fatal(err)
	}
	if options, err = NewDictDataService().Options(ctx, []string{platformType}); err != nil {
		t.Fatal(err)
	}
	if got := dictOptionValues(options[platformType]); got != "" {
		t.Fatalf("a disabled dictionary must not be served, got %q", got)
	}
}

// createPlatformDict 在平台租户建立一个普通字典（只有字典项 1），测试结束时连同该租户的字典一起清理。
func createPlatformDict(t *testing.T, tenantID, codePrefix string) string {
	t.Helper()
	platformType := fmt.Sprintf("%s_%d", codePrefix, snowflake.GenID())
	t.Cleanup(func() {
		for _, cleanup := range []struct{ table, column string }{{"shared.sys_dict_data", "dict_type"}, {"shared.sys_dict_type", "type"}} {
			if _, err := g.DB().Exec(context.Background(), "DELETE FROM "+cleanup.table+" WHERE tenant_id=$1 OR (tenant_id=$2 AND "+cleanup.column+"=$3)", tenantID, consts.DefaultTenantId, platformType); err != nil {
				t.Errorf("cleanup dictionaries: %v", err)
			}
		}
	})
	platformCtx := bizctx.WithValues(context.Background(), bizctx.Values{TenantID: consts.DefaultTenantId, UserID: snowflake.GenID()})
	if err := NewDictTypeService().Create(platformCtx, &model.DictTypeCreateInput{Name: "平台等级", Type: platformType, Status: 1}); err != nil {
		t.Fatal(err)
	}
	if err := NewDictDataService().Create(platformCtx, &model.DictDataCreateInput{DictType: platformType, Label: "一级", Value: "1", Status: 1}); err != nil {
		t.Fatal(err)
	}
	return platformType
}

func dictTypeIdForTenant(t *testing.T, ctx context.Context, tenantID, dictType string) int64 {
	t.Helper()
	var typeId int64
	if err := tenancy.Service().WithTenantContext(ctx, tenantID, func(ctx context.Context, tx gdb.TX) error {
		value, err := dao.SysDictType.Ctx(ctx).TX(tx).Where(do.SysDictType{TenantId: tenantID, Type: dictType}).Value("id")
		typeId = value.Int64()
		return err
	}); err != nil {
		t.Fatal(err)
	}
	return typeId
}

func TestDictDataRejectsDuplicateValuePostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		dictType := fmt.Sprintf("dup_dict_%d", snowflake.GenID())
		if err := NewDictTypeService().Create(ctx, &model.DictTypeCreateInput{Name: "重复值测试", Type: dictType, Status: 1}); err != nil {
			return err
		}
		if err := NewDictDataService().Create(ctx, &model.DictDataCreateInput{DictType: dictType, Label: "一", Value: "1", Status: 1}); err != nil {
			return err
		}
		err := NewDictDataService().Create(ctx, &model.DictDataCreateInput{DictType: dictType, Label: "二", Value: "1", Status: 1})
		if err == nil || !strings.Contains(err.Error(), "字典值已存在") {
			t.Fatalf("duplicate dictionary value must be rejected, got %v", err)
		}
		return nil
	})
}

// 修改字典只加大版本号让旧缓存失效，不 SCAN 整个 Redis 去删键；旧版本的缓存到期后自然清除。
func TestDictOptionsInvalidationBumpsVersionWithoutScanningRedisPostgres(t *testing.T) {
	tenantID := pgtest.NewTenant(t)
	ctx := context.Background()
	versionKey := dictOptionsVersionPrefix + tenantID
	planted := dictOptionsCachePrefix + tenantID + ":planted_marker"
	t.Cleanup(func() {
		if _, err := g.Redis().Del(context.Background(), planted, versionKey); err != nil {
			t.Errorf("cleanup dictionary cache keys: %v", err)
		}
	})
	if err := g.Redis().SetEX(ctx, planted, "[]", 60); err != nil {
		t.Fatal(err)
	}
	InvalidateDictOptions(ctx, tenantID)
	InvalidateDictOptions(ctx, tenantID)
	exists, err := g.Redis().Exists(ctx, planted)
	if err != nil {
		t.Fatal(err)
	}
	if exists != 1 {
		t.Fatal("invalidating a tenant must not delete cache keys by pattern")
	}
	version, err := g.Redis().Get(ctx, versionKey)
	if err != nil {
		t.Fatal(err)
	}
	if version.Int64() != 2 {
		t.Fatalf("each invalidation must bump the tenant version, got %q", version.String())
	}
}

// 平台字典变化后，已经缓存了该字典的继承租户立即读到新值。
func TestDictOptionsPlatformChangeReachesInheritingTenantsPostgres(t *testing.T) {
	tenantID := pgtest.NewTenant(t)
	platformType := createPlatformDict(t, tenantID, "inherit_cache")
	ctx := bizctx.WithValues(context.Background(), bizctx.Values{TenantID: tenantID, UserID: snowflake.GenID()})

	options, err := NewDictDataService().Options(ctx, []string{platformType})
	if err != nil {
		t.Fatal(err)
	}
	if got := dictOptionValues(options[platformType]); got != "1" {
		t.Fatalf("tenant must see the platform dictionary, got %q", got)
	}
	scope, cacheable := dictOptionsCacheScope(ctx, tenantID)
	if !cacheable {
		t.Fatal("the dictionary cache must be available in the integration environment")
	}
	cached := dictOptionsCacheKey(scope, platformType)
	t.Cleanup(func() { _, _ = g.Redis().Del(context.Background(), cached) })
	if exists, err := g.Redis().Exists(ctx, cached); err != nil || exists != 1 {
		t.Fatalf("the tenant must have cached the inherited dictionary, exists=%d err=%v", exists, err)
	}
	platformCtx := bizctx.WithValues(context.Background(), bizctx.Values{TenantID: consts.DefaultTenantId, UserID: snowflake.GenID()})
	if err := NewDictDataService().Create(platformCtx, &model.DictDataCreateInput{DictType: platformType, Label: "二级", Value: "2", Sort: new(1), Status: 1}); err != nil {
		t.Fatal(err)
	}
	if options, err = NewDictDataService().Options(ctx, []string{platformType}); err != nil {
		t.Fatal(err)
	}
	if got := dictOptionValues(options[platformType]); got != "1,2" {
		t.Fatalf("a platform change must reach the cached tenant, got %q", got)
	}
}

// 不存在的字典类型不写缓存，否则任何登录用户都能用随意的编码填满缓存。
func TestDictOptionsCacheOnlyDefinedTypesPostgres(t *testing.T) {
	tenantID := pgtest.NewTenant(t)
	ctx := bizctx.WithValues(context.Background(), bizctx.Values{TenantID: tenantID, UserID: snowflake.GenID()})

	unknown := fmt.Sprintf("missing_%d", snowflake.GenID())
	options, err := NewDictDataService().Options(ctx, []string{unknown, "sys_user_gender"})
	if err != nil {
		t.Fatal(err)
	}
	if len(options[unknown]) != 0 {
		t.Fatalf("an unknown dictionary must come back empty, got %#v", options[unknown])
	}
	scope, cacheable := dictOptionsCacheScope(ctx, tenantID)
	if !cacheable {
		t.Fatal("the dictionary cache must be available in the integration environment")
	}
	t.Cleanup(func() { _, _ = g.Redis().Del(context.Background(), dictOptionsCacheKey(scope, "sys_user_gender")) })
	for dictType, want := range map[string]int64{unknown: 0, "sys_user_gender": 1} {
		exists, err := g.Redis().Exists(ctx, dictOptionsCacheKey(scope, dictType))
		if err != nil {
			t.Fatal(err)
		}
		if exists != want {
			t.Fatalf("cache entry for %s: exists=%d, want %d", dictType, exists, want)
		}
	}
	if _, err := NewDictDataService().Options(ctx, []string{"Bad Type!"}); err == nil {
		t.Fatal("a dictionary code outside the allowed characters must be rejected")
	}
}
