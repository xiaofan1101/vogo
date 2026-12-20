package role

import (
	"context"
	"fmt"
	"testing"

	"github.com/gogf/gf/v2/database/gdb"

	"vogo/internal/model"
	systemdict "vogo/internal/service/system/dict"
	systemorg "vogo/internal/service/system/org"
	"vogo/internal/test/bizfixture"
)

// 列表在请求事务之外准备筛选条件时，按创建人、更新人姓名以及关联表筛选同样可用。
func TestActorNameFiltersWorkWithoutCallerTransactionPostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		filters := `{"createdByName":"删除回归","updatedByName":"删除回归"}`
		if _, err := systemorg.NewPostService().List(ctx, &model.PostListInput{Filters: filters, Page: 1, PageSize: 10}); err != nil {
			return fmt.Errorf("post list: %w", err)
		}
		if _, err := New().List(ctx, &model.RoleListInput{Filters: filters, Page: 1, PageSize: 10}); err != nil {
			return fmt.Errorf("role list: %w", err)
		}
		if _, err := New().List(ctx, &model.RoleListInput{Filters: `{"deptScopeId":"1","menuId":"1"}`, Page: 1, PageSize: 10}); err != nil {
			return fmt.Errorf("role relation filters: %w", err)
		}
		if _, err := systemdict.NewDictTypeService().List(ctx, &model.DictTypeListInput{Filters: filters, Page: 1, PageSize: 10}); err != nil {
			return fmt.Errorf("dict type list: %w", err)
		}
		return nil
	})
}
