package system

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

// 修复前部门列表和菜单管理的建树耗时随节点数平方增长：持有部门查看权限的账号在部门很多的租户里反复请求，
// 就能占满共享服务器的 CPU。
func TestTreeBuildersScaleLinearlyWithNodeCount(t *testing.T) {
	ids, pids := largeTreeIds()
	depts := make([]model.DeptItem, len(ids))
	menus := make([]model.MenuListItem, len(ids))
	for i := range ids {
		depts[i] = model.DeptItem{Id: ids[i], Pid: pids[i]}
		menus[i] = model.MenuListItem{Id: ids[i], Pid: pids[i]}
	}

	started := time.Now()
	deptTree := buildVisibleDeptTree(depts)
	if elapsed := time.Since(started); elapsed > largeTreeBuildBudget {
		t.Fatalf("department tree of %d nodes took %s, want under %s", largeTreeNodes, elapsed, largeTreeBuildBudget)
	}
	if len(deptTree) != largeTreeBranches || len(deptTree[0].Children) != largeTreeLeaves {
		t.Fatalf("department tree shape = %d roots / %d children, want %d / %d", len(deptTree), len(deptTree[0].Children), largeTreeBranches, largeTreeLeaves)
	}

	started = time.Now()
	menuTree := buildMenuListTree(menus)
	if elapsed := time.Since(started); elapsed > largeTreeBuildBudget {
		t.Fatalf("menu tree of %d nodes took %s, want under %s", largeTreeNodes, elapsed, largeTreeBuildBudget)
	}
	if len(menuTree) != largeTreeBranches || len(menuTree[0].Children) != largeTreeLeaves {
		t.Fatalf("menu tree shape = %d roots / %d children, want %d / %d", len(menuTree), len(menuTree[0].Children), largeTreeBranches, largeTreeLeaves)
	}
}

// 建树只改变算法，不改变结果：同一上级下保持输入顺序（输入已按 sort、id 排好）；上级不可见的部门作为根返回；
// 没有下级的节点 Children 保持 nil；首尾相连的环从根走不到，不会输出也不会死循环。
func TestTreeBuildersKeepOrderAndVisibleRoots(t *testing.T) {
	depts := []model.DeptItem{
		{Id: 30, Pid: 0, Name: "b"},
		{Id: 10, Pid: 0, Name: "a"},
		{Id: 31, Pid: 30, Name: "b-2"},
		{Id: 32, Pid: 30, Name: "b-1"},
		{Id: 40, Pid: 99, Name: "orphan"},
		{Id: 50, Pid: 51, Name: "cycle-a"},
		{Id: 51, Pid: 50, Name: "cycle-b"},
		{Id: 33, Pid: 31, Name: "b-2-1"},
	}
	tree := buildVisibleDeptTree(depts)
	got := []string{}
	var walk func(items []model.DeptItem, prefix string)
	walk = func(items []model.DeptItem, prefix string) {
		for _, item := range items {
			got = append(got, prefix+item.Name)
			if len(item.Children) == 0 && item.Children != nil {
				t.Fatalf("%s has an empty non-nil children slice", item.Name)
			}
			walk(item.Children, prefix+"  ")
		}
	}
	walk(tree, "")
	want := []string{"b", "  b-2", "    b-2-1", "  b-1", "a", "orphan"}
	if len(got) != len(want) {
		t.Fatalf("tree = %q, want %q", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("tree = %q, want %q", got, want)
		}
	}

	menus := buildMenuTree([]model.MenuItem{{Id: 2, Pid: 1}, {Id: 1, Pid: 0}, {Id: 3, Pid: 0}})
	if len(menus) != 2 || menus[0].Id != 1 || len(menus[0].Children) != 1 || menus[0].Children[0].Id != 2 || menus[1].Children != nil {
		t.Fatalf("menu tree = %+v", menus)
	}
	if buildMenuListTree(nil) != nil {
		t.Fatal("an empty menu list must build a nil tree")
	}
}
