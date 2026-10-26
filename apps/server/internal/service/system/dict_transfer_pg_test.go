package system

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"github.com/gogf/gf/v2/database/gdb"

	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/model"
	"vogo/internal/model/do"
	"vogo/internal/testutil/bizfixture"
	"vogo/internal/testutil/sourcecheck"
	"vogo/utility"
)

// 导出的字典文件可以原样导入：按编码新建或更新字典，按值新建或更新字典项，不删除文件里没有的项。
func TestDictionariesExportAndImportPostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		code := fmt.Sprintf("transfer_%d", utility.GenID())
		if err := DictType().Edit(ctx, &model.DictTypeEditInput{Name: "导出", Type: code, Status: 1}); err != nil {
			return err
		}
		for _, value := range []string{"a", "b"} {
			if err := DictData().Edit(ctx, &model.DictDataEditInput{DictType: code, Label: "标签" + value, Value: value, Status: 1}); err != nil {
				return err
			}
		}
		typeID, err := dao.SysDictType.Ctx(ctx).TX(tx).Where(do.SysDictType{TenantId: consts.DefaultTenantId, Type: code}).Fields("id").Value()
		if err != nil {
			return err
		}
		exported, err := DictType().Export(ctx, []int64{typeID.Int64()})
		if err != nil {
			return err
		}
		if len(exported.Dictionaries) != 1 || len(exported.Dictionaries[0].Items) != 2 || exported.Dictionaries[0].Type != code {
			return fmt.Errorf("the export must carry the dictionary and its items, got %+v", exported)
		}

		changed := exported.Dictionaries[0]
		changed.Name = "导入后"
		changed.Items = []model.DictTransferItem{{Label: "新标签", Value: "a", Status: 1}, {Label: "新增", Value: "c", Status: 1}}
		copied := exported.Dictionaries[0]
		copied.Type = code + "_copy"
		result, err := DictType().Import(ctx, &model.DictTransfer{Dictionaries: []model.DictTransferType{changed, copied}})
		if err != nil {
			return err
		}
		if result.Types != 2 || result.Items != 4 {
			return fmt.Errorf("import must report what it saved, got %+v", result)
		}
		name, err := dao.SysDictType.Ctx(ctx).TX(tx).Where(do.SysDictType{TenantId: consts.DefaultTenantId, Type: code}).Fields("name").Value()
		if err != nil || name.String() != "导入后" {
			return fmt.Errorf("an existing dictionary must be updated in place, got %v %v", name, err)
		}
		labels, err := dao.SysDictData.Ctx(ctx).TX(tx).Where(do.SysDictData{TenantId: consts.DefaultTenantId, DictType: code}).OrderAsc("value").Fields("label").Array()
		if err != nil {
			return err
		}
		if fmt.Sprint(labels) != "[新标签 标签b 新增]" {
			return fmt.Errorf("items must be matched by value and kept when missing from the file, got %v", labels)
		}
		copies, err := dao.SysDictData.Ctx(ctx).TX(tx).Where(do.SysDictData{TenantId: consts.DefaultTenantId, DictType: code + "_copy"}).Count()
		if err != nil || copies != 2 {
			return fmt.Errorf("a new dictionary must be created with its items, got %d %v", copies, err)
		}

		// 任一字典不合规时整个文件都不导入。
		invalid := model.DictTransferType{Type: "sys_user_gender", Name: "性别", Status: consts.StatusDisabled}
		renamed := copied
		renamed.Type = code + "_never"
		if _, err := DictType().Import(ctx, &model.DictTransfer{Dictionaries: []model.DictTransferType{renamed, invalid}}); err == nil || !strings.Contains(err.Error(), "内置") {
			return fmt.Errorf("built-in dictionaries keep their protection on import, got %v", err)
		}
		if _, err := DictType().Import(ctx, &model.DictTransfer{Dictionaries: []model.DictTransferType{{Type: "Bad-Code", Name: "x", Status: 1}}}); err == nil {
			return fmt.Errorf("dictionary codes must follow the same rules as the edit form")
		}
		return nil
	})
}

// 导入在一个事务里保存全部字典，只在提交后清一次字典缓存；不能逐条调用会清缓存的编辑方法。
func TestDictionaryImportInvalidatesCacheOnceAfterCommit(t *testing.T) {
	importBody := sourcecheck.FunctionBody(t, sourcecheck.Read(t, "dict_transfer.go"), "importDictTypeTx")
	for _, forbidden := range []string{"DictType().Edit(", "DictData().Edit(", "invalidateDictOptionsAfter"} {
		if strings.Contains(importBody, forbidden) {
			t.Fatalf("importing a dictionary must not call %s inside the transaction", forbidden)
		}
	}
	if !strings.Contains(sourcecheck.MethodBody(t, sourcecheck.Read(t, "dict_transfer.go"), "Import"), "invalidateDictOptionsAfter(ctx, tenancy.Service().WithTenantContext(") {
		t.Fatal("import must invalidate the dictionary cache once after the transaction")
	}
}
