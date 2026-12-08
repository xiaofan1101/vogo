package fieldpolicy

import (
	"strings"
	"unicode"
)

// keyTree 是路由声明的参数路径；"[]" 结尾的段表示数组，元素按子路径继续匹配。
type keyTree map[string]keyTree

// CanonicalParamKey 返回 GoFrame 把请求参数绑定到 DTO 字段时所用的规范键名，规则与 GoFrame v2 完全一致：
// 先按 utils.RemoveSymbols 去掉 ASCII 中字母、数字以外的字符（非 ASCII 字符全部保留），再按 strings.EqualFold
// 的 Unicode 简单大小写折叠比较。这里把每个字符换成它折叠轨道里码点最小的字符，因此 ſ/s/S 都成为 S，
// K(开尔文符号)/k/K 都成为 K。两个键的规范形相同，当且仅当 GoFrame 会把它们当成同一个参数。
func CanonicalParamKey(key string) string {
	var builder strings.Builder
	for _, r := range key {
		if r <= unicode.MaxASCII && !isASCIIAlphanumeric(r) {
			continue
		}
		builder.WriteRune(smallestFold(r))
	}
	return builder.String()
}

func isASCIIAlphanumeric(r rune) bool {
	return r >= '0' && r <= '9' || r >= 'A' && r <= 'Z' || r >= 'a' && r <= 'z'
}

// smallestFold 返回 r 的 Unicode 简单折叠轨道（unicode.SimpleFold 循环）里码点最小的字符。
func smallestFold(r rune) rune {
	smallest := r
	for folded := unicode.SimpleFold(r); folded != r; folded = unicode.SimpleFold(folded) {
		if folded < smallest {
			smallest = folded
		}
	}
	return smallest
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
	// 配置项的值受限时，守卫还按名称读取 keepSecret 判断是否保留密文。
	if route.Resource == "config-center:item" && route.Inputs["value"] != "" {
		tree.add([]string{"keepSecret"})
	}
	return tree
}

// NonCanonicalParamKey 找出与路由声明的参数规范键名相同、写法却不同的键（大小写、ſ/K 等 Unicode 折叠、
// ASCII 符号）。GoFrame 绑定时把它们视为同一字段，而字段守卫按声明的键名读取提交内容，这类别名会让受限字段绕过检查。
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
				if CanonicalParamKey(key) == CanonicalParamKey(name) {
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
