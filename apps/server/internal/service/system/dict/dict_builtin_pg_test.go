package dict

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"github.com/gogf/gf/v2/database/gdb"

	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/library/bizctx"
	"vogo/internal/model"
	"vogo/internal/model/do"
	"vogo/internal/test/bizfixture"
	"vogo/internal/test/pgtest"
	"vogo/utility/snowflake"
)

// 内置字典被页面按固定值使用：不能删除、改编码或停用，字典项不能增删、停用或改值，只能改显示。
func TestBuiltinDictionariesKeepTheirValuesPostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		typeID, err := dao.SysDictType.Ctx(ctx).TX(tx).Where(do.SysDictType{TenantId: consts.DefaultTenantId, Type: "sys_user_gender"}).Fields("id").Value()
		if err != nil {
			return err
		}
		var item struct {
			Id    int64  `json:"id"`
			Label string `json:"label"`
			Value string `json:"value"`
		}
		if err := dao.SysDictData.Ctx(ctx).TX(tx).Where(do.SysDictData{TenantId: consts.DefaultTenantId, DictType: "sys_user_gender", Value: "1"}).Fields("id,label,value").Scan(&item); err != nil {
			return err
		}
		rejected := map[string]func() error{
			"delete type": func() error { return NewDictTypeService().Delete(ctx, []int64{typeID.Int64()}) },
			"disable type": func() error {
				return NewDictTypeService().SetStatus(ctx, []int64{typeID.Int64()}, consts.StatusDisabled)
			},
			"rename type": func() error {
				return NewDictTypeService().Update(ctx, &model.DictTypeUpdateInput{Id: typeID.Int64(), DictTypeCreateInput: model.DictTypeCreateInput{Name: "用户性别", Type: "sys_gender", Status: 1}})
			},
			"delete item":  func() error { return NewDictDataService().Delete(ctx, []int64{item.Id}) },
			"disable item": func() error { return NewDictDataService().SetStatus(ctx, []int64{item.Id}, consts.StatusDisabled) },
			"change value": func() error {
				return NewDictDataService().Update(ctx, &model.DictDataUpdateInput{Id: item.Id, DictDataCreateInput: model.DictDataCreateInput{DictType: "sys_user_gender", Label: item.Label, Value: "9", Status: 1}})
			},
			"add item": func() error {
				return NewDictDataService().Create(ctx, &model.DictDataCreateInput{DictType: "sys_user_gender", Label: "其他", Value: "3", Status: 1})
			},
		}
		for name, attempt := range rejected {
			if err := attempt(); err == nil || !strings.Contains(err.Error(), "内置") {
				return fmt.Errorf("%s on a built-in dictionary must be rejected, got %v", name, err)
			}
		}
		if err := NewDictDataService().Update(ctx, &model.DictDataUpdateInput{Id: item.Id, DictDataCreateInput: model.DictDataCreateInput{DictType: "sys_user_gender", Label: "男士", Value: item.Value, Status: 1, Sort: new(5)}}); err != nil {
			return fmt.Errorf("labels of built-in items stay editable: %v", err)
		}
		list, err := NewDictTypeService().List(ctx, &model.DictTypeListInput{Page: 1, PageSize: 50, Type: "sys_user_gender"})
		if err != nil || len(list.Items) != 1 || !list.Items[0].IsBuiltin {
			return fmt.Errorf("the type list must mark built-in dictionaries, got %+v %v", list, err)
		}
		return nil
	})
}

// 内置字典只来自初始化 SQL，编码都要用平台前缀 sys_，租户才不会占用或覆盖它们。
func TestBuiltinDictionariesUsePlatformPrefixPostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		codes, err := dao.SysDictType.Ctx(ctx).TX(tx).Where(do.SysDictType{TenantId: consts.DefaultTenantId, IsBuiltin: true}).Fields("type").Array()
		if err != nil {
			return err
		}
		if len(codes) == 0 {
			return fmt.Errorf("the platform must have built-in dictionaries")
		}
		for _, code := range codes {
			if !strings.HasPrefix(code.String(), platformDictTypePrefix) {
				return fmt.Errorf("built-in dictionary %q must use the platform prefix %q", code.String(), platformDictTypePrefix)
			}
		}
		return nil
	})
}

// 租户能在字典页看到继承的平台字典（只读）；对平台普通字典建立同编码字典后改为显示自己的。
func TestTenantSeesInheritedPlatformDictionariesPostgres(t *testing.T) {
	tenantID := pgtest.NewTenant(t)
	platformType := createPlatformDict(t, tenantID, "platform_dict")
	ctx := bizctx.WithValues(context.Background(), bizctx.Values{TenantID: tenantID, UserID: snowflake.GenID()})

	types, err := NewDictTypeService().List(ctx, &model.DictTypeListInput{Page: 1, PageSize: 50})
	if err != nil {
		t.Fatal(err)
	}
	inherited := map[string]bool{}
	for _, item := range types.Items {
		inherited[item.Type] = item.Inherited
	}
	if !inherited["sys_user_gender"] || !inherited["sys_common_status"] || !inherited[platformType] || types.Total != len(types.Items) {
		t.Fatalf("tenants must see the platform dictionaries they inherit, got %+v", types)
	}
	data, err := NewDictDataService().List(ctx, &model.DictDataListInput{Page: 1, PageSize: 50, DictType: "sys_common_status"})
	if err != nil {
		t.Fatal(err)
	}
	if !data.Inherited || len(data.Items) != 2 {
		t.Fatalf("items of an inherited dictionary come from the platform, got %+v", data)
	}

	if err := NewDictTypeService().Create(ctx, &model.DictTypeCreateInput{Name: "等级", Type: platformType, Status: 1}); err != nil {
		t.Fatal(err)
	}
	if types, err = NewDictTypeService().List(ctx, &model.DictTypeListInput{Page: 1, PageSize: 50, Type: platformType}); err != nil {
		t.Fatal(err)
	}
	if len(types.Items) != 1 || types.Items[0].Inherited || types.Items[0].Name != "等级" {
		t.Fatalf("a tenant dictionary with the same code replaces the platform one, got %+v", types.Items)
	}
}

// 内置字典的字典项不能改到别的字典下，否则「不能删、不能停用、不能改值」的保护就被绕开了。
func TestBuiltinDictionaryItemsCannotLeaveTheirDictionaryPostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		custom := fmt.Sprintf("custom_%d", snowflake.GenID())
		if err := NewDictTypeService().Create(ctx, &model.DictTypeCreateInput{Name: "自定义", Type: custom, Status: 1}); err != nil {
			return err
		}
		var item struct {
			Id    int64  `json:"id"`
			Label string `json:"label"`
			Value string `json:"value"`
		}
		if err := dao.SysDictData.Ctx(ctx).TX(tx).Where(do.SysDictData{TenantId: consts.DefaultTenantId, DictType: "sys_user_gender", Value: "1"}).Fields("id,label,value").Scan(&item); err != nil {
			return err
		}
		err := NewDictDataService().Update(ctx, &model.DictDataUpdateInput{Id: item.Id, DictDataCreateInput: model.DictDataCreateInput{DictType: custom, Label: item.Label, Value: item.Value, Status: 1}})
		if err == nil || !strings.Contains(err.Error(), "内置") {
			return fmt.Errorf("a built-in item must not move to another dictionary, got %v", err)
		}
		return nil
	})
}

// 字典编码重复、修改或启停已删除的记录时给出明确提示，不能显示系统内部错误或假装成功。
func TestDictionaryEditsReportDuplicatesAndMissingRecordsPostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		code := fmt.Sprintf("dup_%d", snowflake.GenID())
		if err := NewDictTypeService().Create(ctx, &model.DictTypeCreateInput{Name: "重复", Type: code, Status: 1}); err != nil {
			return err
		}
		if err := NewDictTypeService().Create(ctx, &model.DictTypeCreateInput{Name: "重复二", Type: code, Status: 1}); err == nil || !strings.Contains(err.Error(), "已存在") {
			return fmt.Errorf("a duplicate dictionary code must be reported, got %v", err)
		}
		missing := snowflake.GenID()
		if err := NewDictDataService().Update(ctx, &model.DictDataUpdateInput{Id: missing, DictDataCreateInput: model.DictDataCreateInput{DictType: code, Label: "l", Value: "v", Status: 1}}); err == nil {
			return fmt.Errorf("editing a missing dictionary item must fail")
		}
		if err := NewDictDataService().SetStatus(ctx, []int64{missing}, consts.StatusEnabled); err == nil {
			return fmt.Errorf("changing the status of a missing dictionary item must fail")
		}
		if err := NewDictTypeService().SetStatus(ctx, []int64{missing}, consts.StatusEnabled); err == nil {
			return fmt.Errorf("changing the status of a missing dictionary must fail")
		}
		return nil
	})
}
