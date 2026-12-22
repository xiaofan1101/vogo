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
	"vogo/internal/library/tenancy"
	"vogo/internal/model"
	"vogo/internal/model/do"
	systemaccess "vogo/internal/service/system/access"
	"vogo/internal/test/bizfixture"
	"vogo/utility/snowflake"
)

// 导出的字典文件可以原样导入：按编码新建或更新字典，按值新建或更新字典项，不删除文件里没有的项。
func TestDictionariesExportAndImportPostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		code := fmt.Sprintf("transfer_%d", snowflake.GenID())
		if err := NewDictTypeService().Create(ctx, &model.DictTypeCreateInput{Name: "导出", Type: code, Status: 1}); err != nil {
			return err
		}
		for _, value := range []string{"a", "b"} {
			if err := NewDictDataService().Create(ctx, &model.DictDataCreateInput{DictType: code, Label: "标签" + value, Value: value, Status: 1}); err != nil {
				return err
			}
		}
		typeID, err := dao.SysDictType.Ctx(ctx).TX(tx).Where(do.SysDictType{TenantId: consts.DefaultTenantId, Type: code}).Fields("id").Value()
		if err != nil {
			return err
		}
		exported, err := NewDictTypeService().Export(ctx, []int64{typeID.Int64()})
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
		result, err := NewDictTypeService().Import(ctx, &model.DictTransfer{Dictionaries: []model.DictTransferType{changed, copied}})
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
		if _, err := NewDictTypeService().Import(ctx, &model.DictTransfer{Dictionaries: []model.DictTransferType{renamed, invalid}}); err == nil || !strings.Contains(err.Error(), "内置") {
			return fmt.Errorf("built-in dictionaries keep their protection on import, got %v", err)
		}
		if _, err := NewDictTypeService().Import(ctx, &model.DictTransfer{Dictionaries: []model.DictTransferType{{Type: "Bad-Code", Name: "x", Status: 1}}}); err == nil {
			return fmt.Errorf("dictionary codes must follow the same rules as the edit form")
		}
		return nil
	})
}

// 导入在一个事务里保存整个文件，提交后只清一次字典缓存（租户的字典版本号加一）；事务里任一条失败、整个文件回滚时不清缓存。
// 防的情形：逐条调用会清缓存的编辑方法，一个文件清很多次缓存；在事务里提前清缓存，导入失败回滚了缓存也白白失效。
func TestDictionaryImportInvalidatesTheCacheOnceAfterCommitPostgres(t *testing.T) {
	ct, version := committedDictCacheTenant(t)
	ctx := ct.ActorContext()

	before := version()
	if _, err := NewDictTypeService().Import(ctx, &model.DictTransfer{Dictionaries: []model.DictTransferType{cacheTestDictionary("cache_once_a"), cacheTestDictionary("cache_once_b")}}); err != nil {
		t.Fatal(err)
	}
	if changes := version() - before; changes != 1 {
		t.Errorf("importing a file of two dictionaries must invalidate the cache exactly once, got %d invalidations", changes)
	}

	// 第二个字典用平台保留的前缀，在事务里写完第一个字典之后才被拒绝，整个文件回滚。
	before = version()
	if _, err := NewDictTypeService().Import(ctx, &model.DictTransfer{Dictionaries: []model.DictTransferType{cacheTestDictionary("cache_rollback"), cacheTestDictionary("sys_reserved")}}); err == nil {
		t.Fatal("a dictionary with the platform prefix must fail the whole import")
	}
	if changes := version() - before; changes != 0 {
		t.Errorf("a rolled back import must not invalidate the cache, got %d invalidations", changes)
	}
}

// 请求里字典的写入跟着请求事务提交，清缓存要等请求事务提交之后。
// 防的情形：写完就清缓存而请求事务还没提交，这时并发的读取查到旧数据，按新版本号写回缓存，旧数据一直留到缓存过期。
func TestDictionaryCacheIsInvalidatedOnlyAfterTheRequestCommitsPostgres(t *testing.T) {
	ct, version := committedDictCacheTenant(t)
	ctx, runAfterCommit := tenancy.WithAfterCommitHooks(ct.ActorContext())

	before := version()
	if _, err := NewDictTypeService().Import(ctx, &model.DictTransfer{Dictionaries: []model.DictTransferType{cacheTestDictionary("cache_after_commit")}}); err != nil {
		t.Fatal(err)
	}
	if changes := version() - before; changes != 0 {
		t.Errorf("the cache must stay until the request transaction commits, got %d invalidations", changes)
	}
	runAfterCommit(ctx)
	if changes := version() - before; changes != 1 {
		t.Errorf("committing the request transaction must invalidate the cache once, got %d invalidations", changes)
	}
}

// committedDictCacheTenant 建一个已提交的新租户，返回读它字典缓存版本号的函数；测试结束删掉它的字典和版本号。
// 字典版本号按租户存在共用的 Redis 里，默认租户的版本号会被同时跑的其他测试改动。
func committedDictCacheTenant(t *testing.T) (bizfixture.CommittedTenant, func() int64) {
	t.Helper()
	ct := bizfixture.NewCommittedTenant(t)
	versionKey := dictOptionsVersionPrefix + ct.ID
	t.Cleanup(func() {
		for _, table := range []string{"sys_dict_data", "sys_dict_type"} {
			if _, err := g.DB().Exec(context.Background(), "DELETE FROM shared."+table+" WHERE tenant_id = $1", ct.ID); err != nil {
				t.Errorf("cleanup %s: %v", table, err)
			}
		}
		if _, err := g.Redis().Del(context.Background(), versionKey); err != nil {
			t.Errorf("cleanup dictionary cache version: %v", err)
		}
	})
	return ct, func() int64 {
		t.Helper()
		value, err := g.Redis().Get(context.Background(), versionKey)
		if err != nil {
			t.Fatal(err)
		}
		return value.Int64()
	}
}

func cacheTestDictionary(code string) model.DictTransferType {
	return model.DictTransferType{Type: code, Name: code, Status: consts.StatusEnabled, Items: []model.DictTransferItem{
		{Label: "甲", Value: "a", Status: consts.StatusEnabled}, {Label: "乙", Value: "b", Status: consts.StatusEnabled},
	}}
}

// 导入会按编码更新已有字典、按值更新已有字典项（包括状态），只有导入权限时只能新建；
// 要更新已有的行还需要对应的编辑权限，缺少时整个文件都不写入。
func TestDictionaryImportNeedsEditPermissionToUpdateExistingRowsPostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		code := fmt.Sprintf("import_perm_%d", snowflake.GenID())
		if err := NewDictTypeService().Create(ctx, &model.DictTypeCreateInput{Name: "原名称", Type: code, Status: 1}); err != nil {
			return err
		}
		if err := NewDictDataService().Create(ctx, &model.DictDataCreateInput{DictType: code, Label: "原标签", Value: "a", Status: 1}); err != nil {
			return err
		}
		fresh := model.DictTransferType{Type: code + "_new", Name: "新字典", Status: 1, Items: []model.DictTransferItem{{Label: "新项", Value: "x", Status: 1}}}
		existing := model.DictTransferType{Type: code, Name: "原名称", Status: 1, Items: []model.DictTransferItem{{Label: "原标签", Value: "a", Status: consts.StatusDisabled}}}
		// 导入失败时整批随事务回滚；夹具已经开着事务，这里用保存点还原这一边界。
		importFile := func(dictionaries ...model.DictTransferType) error {
			return tx.Transaction(ctx, func(ctx context.Context, _ gdb.TX) error {
				_, err := NewDictTypeService().Import(ctx, &model.DictTransfer{Dictionaries: dictionaries})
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
