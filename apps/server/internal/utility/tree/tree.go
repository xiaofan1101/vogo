// Package tree 按上级 ID 把扁平列表组装成树。
package tree

// BuildByParent 先按上级分组，再从根节点向下组装整棵树，耗时随节点数线性增长。
// 同一上级下的顺序与 items 一致；没有下级的节点不设置 Children（保持 nil）；
// 每个节点最多组装一次，上级首尾相连的环从根走不到，不会输出也不会死循环。
// nodeOf 返回节点自身和上级的 ID，isRoot 判断节点是否作为根返回，withChildren 返回挂上下级后的节点副本。
func BuildByParent[T any](items []T, nodeOf func(T) (id, pid int64), isRoot func(T) bool, withChildren func(T, []T) T) []T {
	childIndexes := make(map[int64][]int, len(items))
	for index, item := range items {
		_, pid := nodeOf(item)
		childIndexes[pid] = append(childIndexes[pid], index)
	}
	built := make([]bool, len(items))
	var assemble func(index int) T
	assemble = func(index int) T {
		built[index] = true
		item := items[index]
		id, _ := nodeOf(item)
		var children []T
		for _, child := range childIndexes[id] {
			if !built[child] {
				children = append(children, assemble(child))
			}
		}
		if len(children) == 0 {
			return item
		}
		return withChildren(item, children)
	}
	var roots []T
	for index, item := range items {
		if !built[index] && isRoot(item) {
			roots = append(roots, assemble(index))
		}
	}
	return roots
}
