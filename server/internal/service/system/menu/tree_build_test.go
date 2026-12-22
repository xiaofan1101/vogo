package menu

import (
	"testing"
	"time"

	"vogo/internal/model"
)

// largeTreeNodes 是验证建树耗时的节点数：根下 200 个部门、每个再挂 199 个下级，共 40000 个。
// 修复前每个节点都把全部节点扫一遍（约 16 亿次比较），单核要数秒；按上级分组后只需几十毫秒。
const (
	largeTreeBranches = 200
	largeTreeLeaves   = 199
	largeTreeNodes    = largeTreeBranches * (largeTreeLeaves + 1)
	// largeTreeBuildBudget 远大于线性实现的耗时、远小于修复前的耗时，机器快慢不影响结论。
	largeTreeBuildBudget = time.Second
)

func largeTreeIds() (ids, pids []int64) {
	next := int64(1)
	for branch := 0; branch < largeTreeBranches; branch++ {
		branchId := next
		ids, pids = append(ids, branchId), append(pids, 0)
		next++
		for leaf := 0; leaf < largeTreeLeaves; leaf++ {
			ids, pids = append(ids, next), append(pids, branchId)
			next++
		}
	}
	return ids, pids
}

// 修复前菜单管理的建树耗时随节点数平方增长；部门树的同类检查在 org 包。
func TestMenuTreeBuilderScalesLinearlyWithNodeCount(t *testing.T) {
	ids, pids := largeTreeIds()
	menus := make([]model.MenuListItem, len(ids))
	for i := range ids {
		menus[i] = model.MenuListItem{Id: ids[i], Pid: pids[i]}
	}

	started := time.Now()
	menuTree := buildMenuListTree(menus)
	if elapsed := time.Since(started); elapsed > largeTreeBuildBudget {
		t.Fatalf("menu tree of %d nodes took %s, want under %s", largeTreeNodes, elapsed, largeTreeBuildBudget)
	}
	if len(menuTree) != largeTreeBranches || len(menuTree[0].Children) != largeTreeLeaves {
		t.Fatalf("menu tree shape = %d roots / %d children, want %d / %d", len(menuTree), len(menuTree[0].Children), largeTreeBranches, largeTreeLeaves)
	}
}

// 建树只改变算法，不改变结果：同一上级下保持输入顺序，没有下级的节点 Children 保持 nil。
func TestMenuTreeBuildersKeepOrder(t *testing.T) {
	menus := buildMenuTree([]model.MenuItem{{Id: 2, Pid: 1}, {Id: 1, Pid: 0}, {Id: 3, Pid: 0}})
	if len(menus) != 2 || menus[0].Id != 1 || len(menus[0].Children) != 1 || menus[0].Children[0].Id != 2 || menus[1].Children != nil {
		t.Fatalf("menu tree = %+v", menus)
	}
	if buildMenuListTree(nil) != nil {
		t.Fatal("an empty menu list must build a nil tree")
	}
}
