package fieldpolicy

import (
	"strings"
	"unicode"
)

// keyTree 是路由声明的参数路径；"[]" 结尾的段表示数组，元素按子路径继续匹配。
type keyTree map[string]keyTree

func normalizeParamKey(key string) string {
	var builder strings.Builder
	for _, r := range key {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			builder.WriteRune(unicode.ToLower(r))
		}
	}
	return builder.String()
}

func (tree keyTree) add(path []string) {
	if len(path) == 0 {
		return
	}
	child, ok := tree[path[0]]
	if !ok {
		child = keyTree{}
		tree[path[0]] = child
	}
	child.add(path[1:])
}

func routeKeyTree(route Route) keyTree {
	tree := keyTree{}
	if route.RecordKey != "" {
		tree.add([]string{route.RecordKey})
	}
	for input := range route.Inputs {
		tree.add(strings.Split(input, "."))
	}
	for query := range route.Queries {
		tree.add(strings.Split(query, "."))
	}
	return tree
}

// NonCanonicalParamKey 找出与路由声明的参数只差大小写或符号的键。GoFrame 绑定时把它们视为同一字段，
// 而字段守卫按规范键名判断提交内容，这类别名会让受限字段绕过检查。
func NonCanonicalParamKey(route Route, params map[string]any) (string, bool) {
	return routeKeyTree(route).nonCanonical(params)
}

func (tree keyTree) nonCanonical(value any) (string, bool) {
	object, ok := value.(map[string]any)
	if !ok || len(tree) == 0 {
		return "", false
	}
	for key, item := range object {
		for segment, child := range tree {
			name := strings.TrimSuffix(segment, "[]")
			if key != name {
				if normalizeParamKey(key) == normalizeParamKey(name) {
					return key, true
				}
				continue
			}
			if strings.HasSuffix(segment, "[]") {
				rows, _ := item.([]any)
				for _, row := range rows {
					if found, bad := child.nonCanonical(row); bad {
						return found, true
					}
				}
				continue
			}
			if found, bad := child.nonCanonical(item); bad {
				return found, true
			}
		}
	}
	return "", false
}
