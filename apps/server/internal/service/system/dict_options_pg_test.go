package system

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"

	"vogo/internal/bizctx"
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

func TestDictOptionsInheritPlatformDictionariesPostgres(t *testing.T) {
	tenantID := pgtest.NewTenant(t)
	t.Cleanup(func() {
		for _, table := range []string{"shared.sys_dict_data", "shared.sys_dict_type"} {
			if _, err := g.DB().Exec(context.Background(), "DELETE FROM "+table+" WHERE tenant_id=$1", tenantID); err != nil {
				t.Errorf("cleanup dictionaries: %v", err)
			}
		}
	})
	ctx := bizctx.WithValues(context.Background(), bizctx.Values{TenantID: tenantID, UserID: utility.GenID()})

	options, err := DictData().Options(ctx, []string{"sys_user_gender", "missing_type"})
	if err != nil {
		t.Fatal(err)
	}
	if got := dictOptionValues(options["sys_user_gender"]); got != "0,1,2" {
		t.Fatalf("tenant must see the platform gender dictionary, got %q", got)
	}
	if missing, ok := options["missing_type"]; !ok || len(missing) != 0 {
		t.Fatalf("an unknown dictionary must come back empty, got %#v", options)
	}

	// 租户建立同编码字典后覆盖平台字典，缓存随之失效。
	if err := DictType().Edit(ctx, &model.DictTypeEditInput{Name: "性别", Type: "sys_user_gender", Status: 1}); err != nil {
		t.Fatal(err)
	}
	if err := DictData().Edit(ctx, &model.DictDataEditInput{DictType: "sys_user_gender", Label: "保密", Value: "9", Status: 1}); err != nil {
		t.Fatal(err)
	}
	if options, err = DictData().Options(ctx, []string{"sys_user_gender"}); err != nil {
		t.Fatal(err)
	}
	if got := dictOptionValues(options["sys_user_gender"]); got != "9" {
		t.Fatalf("tenant dictionary must override the platform one, got %q", got)
	}

	// 停用的字典类型不再下发数据，也不回退到平台字典。
	var typeId int64
	if err := tenancy.Service().WithTenantContext(ctx, tenantID, func(ctx context.Context, tx gdb.TX) error {
		value, err := dao.SysDictType.Ctx(ctx).TX(tx).Where(do.SysDictType{TenantId: tenantID, Type: "sys_user_gender"}).Value("id")
		typeId = value.Int64()
		return err
	}); err != nil {
		t.Fatal(err)
	}
	if err := DictType().SetStatus(ctx, []int64{typeId}, 2); err != nil {
		t.Fatal(err)
	}
	if options, err = DictData().Options(ctx, []string{"sys_user_gender"}); err != nil {
		t.Fatal(err)
	}
	if got := dictOptionValues(options["sys_user_gender"]); got != "" {
		t.Fatalf("a disabled dictionary must not be served, got %q", got)
	}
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
