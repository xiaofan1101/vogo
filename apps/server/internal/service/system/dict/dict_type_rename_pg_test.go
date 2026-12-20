package dict

import (
	"context"
	"fmt"
	"testing"

	"github.com/gogf/gf/v2/database/gdb"

	"vogo/internal/dao"
	"vogo/internal/model"
	"vogo/internal/model/do"
	"vogo/internal/test/bizfixture"
	"vogo/utility/snowflake"
)

// 回收站里的字典项按原字典类型的 ID 恢复，恢复时改用类型当前的编码；删过字典项不应挡住改编码。
// 还有生效的字典项时仍不能改编码，否则它们会失去所属字典。
func TestDictTypeCodeCanChangeAfterItsEntriesWereDeletedPostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		code := fmt.Sprintf("rename_dict_%d", snowflake.GenID())
		if err := NewDictTypeService().Create(ctx, &model.DictTypeCreateInput{Name: "改编码", Type: code, Status: 1}); err != nil {
			return err
		}
		typeId, err := dao.SysDictType.Ctx(ctx).TX(tx).Where(do.SysDictType{Type: code}).Fields("id").Value()
		if err != nil {
			return err
		}
		if err := NewDictDataService().Create(ctx, &model.DictDataCreateInput{DictType: code, Label: "一级", Value: "1", Status: 1}); err != nil {
			return err
		}
		if err := NewDictTypeService().Update(ctx, &model.DictTypeUpdateInput{Id: typeId.Int64(), DictTypeCreateInput: model.DictTypeCreateInput{Name: "改编码", Type: code + "_x", Status: 1}}); err == nil {
			return fmt.Errorf("a dictionary with active entries must keep its code")
		}
		dataId, err := dao.SysDictData.Ctx(ctx).TX(tx).Where(do.SysDictData{DictType: code}).Fields("id").Value()
		if err != nil {
			return err
		}
		if err := NewDictDataService().Delete(ctx, []int64{dataId.Int64()}); err != nil {
			return err
		}
		if err := NewDictTypeService().Update(ctx, &model.DictTypeUpdateInput{Id: typeId.Int64(), DictTypeCreateInput: model.DictTypeCreateInput{Name: "改编码", Type: code + "_x", Status: 1}}); err != nil {
			return fmt.Errorf("deleted entries must not block changing the code, got %v", err)
		}
		return nil
	})
}
