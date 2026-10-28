package system

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"

	"vogo/internal/bizctx"
	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/model"
	"vogo/internal/model/do"
	"vogo/internal/tenancy"
	"vogo/internal/testutil/bizfixture"
	"vogo/internal/testutil/pgtest"
	"vogo/utility"
)

func dictOptionValues(options []model.DictOption) string {
	values := make([]string, 0, len(options))
	for _, option := range options {
		values = append(values, option.Value)
	}
	return strings.Join(values, ",")
}

// 租户继承平台字典，可以用同编码字典覆盖平台的普通字典，停用后既不下发也不回退到平台字典。
// 系统内置字典被页面按固定值使用，租户不能新建、导入或改出同编码字典绕开内置限制。
func TestDictOptionsInheritPlatformDictionariesPostgres(t *testing.T) {
	tenantID := pgtest.NewTenant(t)
	platformType := createPlatformDict(t, tenantID)
	ctx := bizctx.WithValues(context.Background(), bizctx.Values{TenantID: tenantID, UserID: utility.GenID()})

	options, err := DictData().Options(ctx, []string{"sys_user_gender", platformType, "missing_type"})
	if err != nil {
		t.Fatal(err)
	}
	if got := dictOptionValues(options["sys_user_gender"]); got != "0,1,2" {
		t.Fatalf("tenant must see the platform gender dictionary, got %q", got)
	}
	if got := dictOptionValues(options[platformType]); got != "1" {
		t.Fatalf("tenant must see the platform dictionary, got %q", got)
	}
	if missing, ok := options["missing_type"]; !ok || len(missing) != 0 {
		t.Fatalf("an unknown dictionary must come back empty, got %#v", options)
	}

	// 内置字典的编码不能被租户占用：新建、导入、把自己的字典改成该编码都要拒绝。
	if err := DictType().Edit(ctx, &model.DictTypeEditInput{Name: "性别", Type: "sys_user_gender", Status: 1}); err == nil {
		t.Fatal("a tenant must not create a dictionary with a builtin platform code")
	}
	if _, err := DictType().Import(ctx, &model.DictTransfer{Dictionaries: []model.DictTransferType{{Name: "性别", Type: "sys_user_gender", Status: 1}}}); err == nil {
		t.Fatal("a tenant must not import a dictionary with a builtin platform code")
	}
	ownType := fmt.Sprintf("own_dict_%d", utility.GenID())
	if err := DictType().Edit(ctx, &model.DictTypeEditInput{Name: "自有字典", Type: ownType, Status: 1}); err != nil {
		t.Fatal(err)
	}
	ownId := dictTypeIdForTenant(t, ctx, tenantID, ownType)
	if err := DictType().Edit(ctx, &model.DictTypeEditInput{Id: ownId, Name: "自有字典", Type: "sys_user_gender", Status: 1}); err == nil {
		t.Fatal("a tenant must not rename its dictionary to a builtin platform code")
	}
	if options, err = DictData().Options(ctx, []string{"sys_user_gender"}); err != nil {
		t.Fatal(err)
	}
	if got := dictOptionValues(options["sys_user_gender"]); got != "0,1,2" {
		t.Fatalf("the builtin gender dictionary must stay in effect, got %q", got)
	}

	// 租户建立同编码字典后覆盖平台的普通字典，缓存随之失效。
	if err := DictType().Edit(ctx, &model.DictTypeEditInput{Name: "等级", Type: platformType, Status: 1}); err != nil {
		t.Fatal(err)
	}
	if err := DictData().Edit(ctx, &model.DictDataEditInput{DictType: platformType, Label: "特级", Value: "9", Status: 1}); err != nil {
		t.Fatal(err)
	}
	if options, err = DictData().Options(ctx, []string{platformType}); err != nil {
		t.Fatal(err)
	}
	if got := dictOptionValues(options[platformType]); got != "9" {
		t.Fatalf("tenant dictionary must override the platform one, got %q", got)
	}

	// 停用的字典类型不再下发数据，也不回退到平台字典。
	if err := DictType().SetStatus(ctx, []int64{dictTypeIdForTenant(t, ctx, tenantID, platformType)}, 2); err != nil {
		t.Fatal(err)
	}
	if options, err = DictData().Options(ctx, []string{platformType}); err != nil {
		t.Fatal(err)
	}
	if got := dictOptionValues(options[platformType]); got != "" {
		t.Fatalf("a disabled dictionary must not be served, got %q", got)
	}
}

// createPlatformDict 在平台租户建立一个普通字典（只有字典项 1），测试结束时连同该租户的字典一起清理。
func createPlatformDict(t *testing.T, tenantID string) string {
	t.Helper()
	platformType := fmt.Sprintf("platform_dict_%d", utility.GenID())
	t.Cleanup(func() {
		for _, cleanup := range []struct{ table, column string }{{"shared.sys_dict_data", "dict_type"}, {"shared.sys_dict_type", "type"}} {
			if _, err := g.DB().Exec(context.Background(), "DELETE FROM "+cleanup.table+" WHERE tenant_id=$1 OR (tenant_id=$2 AND "+cleanup.column+"=$3)", tenantID, consts.DefaultTenantId, platformType); err != nil {
				t.Errorf("cleanup dictionaries: %v", err)
			}
		}
	})
	platformCtx := bizctx.WithValues(context.Background(), bizctx.Values{TenantID: consts.DefaultTenantId, UserID: utility.GenID()})
	if err := DictType().Edit(platformCtx, &model.DictTypeEditInput{Name: "平台等级", Type: platformType, Status: 1}); err != nil {
		t.Fatal(err)
	}
	if err := DictData().Edit(platformCtx, &model.DictDataEditInput{DictType: platformType, Label: "一级", Value: "1", Status: 1}); err != nil {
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
		dictType := fmt.Sprintf("dup_dict_%d", utility.GenID())
		if err := DictType().Edit(ctx, &model.DictTypeEditInput{Name: "重复值测试", Type: dictType, Status: 1}); err != nil {
			return err
		}
		if err := DictData().Edit(ctx, &model.DictDataEditInput{DictType: dictType, Label: "一", Value: "1", Status: 1}); err != nil {
			return err
		}
		err := DictData().Edit(ctx, &model.DictDataEditInput{DictType: dictType, Label: "二", Value: "1", Status: 1})
		if err == nil || !strings.Contains(err.Error(), "字典值已存在") {
			t.Fatalf("duplicate dictionary value must be rejected, got %v", err)
		}
		return nil
	})
}

// 不存在的字典类型不写缓存，否则任何登录用户都能用随意的编码填满缓存。
func TestDictOptionsCacheOnlyDefinedTypesPostgres(t *testing.T) {
	tenantID := pgtest.NewTenant(t)
	ctx := bizctx.WithValues(context.Background(), bizctx.Values{TenantID: tenantID, UserID: utility.GenID()})
	t.Cleanup(func() { InvalidateDictOptions(context.Background(), tenantID) })

	unknown := fmt.Sprintf("missing_%d", utility.GenID())
	options, err := DictData().Options(ctx, []string{unknown, "sys_user_gender"})
	if err != nil {
		t.Fatal(err)
	}
	if len(options[unknown]) != 0 {
		t.Fatalf("an unknown dictionary must come back empty, got %#v", options[unknown])
	}
	for dictType, want := range map[string]int64{unknown: 0, "sys_user_gender": 1} {
		exists, err := g.Redis().Exists(ctx, dictOptionsCacheKey(tenantID, dictType))
		if err != nil {
			t.Fatal(err)
		}
		if exists != want {
			t.Fatalf("cache entry for %s: exists=%d, want %d", dictType, exists, want)
		}
	}
	if _, err := DictData().Options(ctx, []string{"Bad Type!"}); err == nil {
		t.Fatal("a dictionary code outside the allowed characters must be rejected")
	}
}
