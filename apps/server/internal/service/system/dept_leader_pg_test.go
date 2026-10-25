package system

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"github.com/gogf/gf/v2/database/gdb"

	"vogo/internal/model"
	"vogo/internal/testutil/bizfixture"
	"vogo/utility"
)

func findDeptByName(items []model.DeptItem, name string) *model.DeptItem {
	for i := range items {
		if items[i].Name == name {
			return &items[i]
		}
		if found := findDeptByName(items[i].Children, name); found != nil {
			return found
		}
	}
	return nil
}

func TestDeptLeaderLinksTenantUserPostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		name := fmt.Sprintf("负责人部门_%d", utility.GenID())
		if err := Dept().Edit(ctx, &model.DeptEditInput{Name: name, LeaderUserId: f.User, Status: 1}); err != nil {
			return err
		}
		tree, err := Dept().List(ctx)
		if err != nil {
			return err
		}
		dept := findDeptByName(tree, name)
		if dept == nil || dept.LeaderUserId != f.User || dept.LeaderUserName != "删除回归用户" {
			t.Fatalf("department must show its leader user, got %#v", dept)
		}

		err = Dept().Edit(ctx, &model.DeptEditInput{Name: name + "_x", LeaderUserId: utility.GenID(), Status: 1})
		if err == nil || !strings.Contains(err.Error(), "负责人不存在") {
			t.Fatalf("a leader outside the tenant must be rejected, got %v", err)
		}
		err = User().Delete(ctx, []int64{f.User})
		if err == nil || !strings.Contains(err.Error(), "部门负责人") {
			t.Fatalf("deleting a department leader must ask to change the leader first, got %v", err)
		}
		return nil
	})
}
