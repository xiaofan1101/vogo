package dict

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
	systemaccess "vogo/internal/service/system/access"
	"vogo/internal/testutil/bizfixture"
	"vogo/internal/testutil/sourcecheck"
	"vogo/utility/snowflake"
)

// 导出的字典文件可以原样导入：按编码新建或更新字典，按值新建或更新字典项，不删除文件里没有的项。
func TestDictionariesExportAndImportPostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		code := fmt.Sprintf("transfer_%d", snowflake.GenID())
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

// 导入会按编码更新已有字典、按值更新已有字典项（包括状态），只有导入权限时只能新建；
// 要更新已有的行还需要对应的编辑权限，缺少时整个文件都不写入。
func TestDictionaryImportNeedsEditPermissionToUpdateExistingRowsPostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		code := fmt.Sprintf("import_perm_%d", snowflake.GenID())
		if err := DictType().Edit(ctx, &model.DictTypeEditInput{Name: "原名称", Type: code, Status: 1}); err != nil {
			return err
		}
		if err := DictData().Edit(ctx, &model.DictDataEditInput{DictType: code, Label: "原标签", Value: "a", Status: 1}); err != nil {
			return err
		}
		fresh := model.DictTransferType{Type: code + "_new", Name: "新字典", Status: 1, Items: []model.DictTransferItem{{Label: "新项", Value: "x", Status: 1}}}
		existing := model.DictTransferType{Type: code, Name: "原名称", Status: 1, Items: []model.DictTransferItem{{Label: "原标签", Value: "a", Status: consts.StatusDisabled}}}
		// 导入失败时整批随事务回滚；夹具已经开着事务，这里用保存点还原这一边界。
		importFile := func(dictionaries ...model.DictTransferType) error {
			return tx.Transaction(ctx, func(ctx context.Context, _ gdb.TX) error {
				_, err := DictType().Import(ctx, &model.DictTransfer{Dictionaries: dictionaries})
				return err
			})
		}
		snapshot := func() (string, int, error) {
			name, err := dao.SysDictType.Ctx(ctx).TX(tx).Where(do.SysDictType{TenantId: consts.DefaultTenantId, Type: code}).Fields("name").Value()
			if err != nil {
				return "", 0, err
			}
			status, err := dao.SysDictData.Ctx(ctx).TX(tx).Where(do.SysDictData{TenantId: consts.DefaultTenantId, DictType: code, Value: "a"}).Fields("status").Value()
			return name.String(), status.Int(), err
		}

		if err := bizfixture.SetActorPermissions(ctx, tx, f, systemaccess.DataScopeAll, []string{"system:dict-type:import"}); err != nil {
			return err
		}
		if err := importFile(fresh); err != nil {
			return fmt.Errorf("creating new dictionaries only needs the import permission, got %v", err)
		}
		renamed := existing
		renamed.Name = "被改名"
		renamed.Items = nil
		another := fresh
		another.Type = code + "_other"
		if err := importFile(another, renamed); err == nil || !strings.Contains(err.Error(), code) {
			return fmt.Errorf("updating an existing dictionary without the edit permission must be refused, got %v", err)
		}
		if name, _, err := snapshot(); err != nil || name != "原名称" {
			return fmt.Errorf("a refused import must not rename the dictionary, got %q %v", name, err)
		}
		if count, err := dao.SysDictType.Ctx(ctx).TX(tx).Where(do.SysDictType{TenantId: consts.DefaultTenantId, Type: another.Type}).Count(); err != nil || count != 0 {
			return fmt.Errorf("a refused import must not create anything from the same file, got %d %v", count, err)
		}

		if err := bizfixture.SetActorPermissions(ctx, tx, f, systemaccess.DataScopeAll, []string{"system:dict-type:import", "system:dict-type:edit"}); err != nil {
			return err
		}
		if err := importFile(existing); err == nil || !strings.Contains(err.Error(), code) {
			return fmt.Errorf("disabling an existing item without the item edit permission must be refused, got %v", err)
		}
		if _, status, err := snapshot(); err != nil || status != consts.StatusEnabled {
			return fmt.Errorf("a refused import must not change the item status, got %d %v", status, err)
		}

		if err := bizfixture.SetActorPermissions(ctx, tx, f, systemaccess.DataScopeAll, []string{"system:dict-type:import", "system:dict-type:edit", "system:dict-data:edit"}); err != nil {
			return err
		}
		if err := importFile(existing); err != nil {
			return fmt.Errorf("with both edit permissions the import may update existing rows, got %v", err)
		}
		if _, status, err := snapshot(); err != nil || status != consts.StatusDisabled {
			return fmt.Errorf("the permitted import must update the item status, got %d %v", status, err)
		}
		return nil
	})
}
