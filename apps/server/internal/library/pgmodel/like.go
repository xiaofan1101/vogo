package pgmodel

import "strings"

var likeEscaper = strings.NewReplacer(`\`, `\\`, "%", `\%`, "_", `\_`)

// LikeContains 把搜索关键字写成「包含」的 LIKE/ILIKE 模式：关键字里的 %、_、\ 按普通字符搜。
// 不转义时 _ 会当成「任意一个字符」，搜 a_b 也会搜出 aXb；trigram 索引也认不出这几个字，只能扫很多候选行。
func LikeContains(keyword string) string {
	return "%" + likeEscaper.Replace(keyword) + "%"
}

// LikePrefix 把搜索关键字写成「以它开头」的 LIKE/ILIKE 模式，转义规则同 LikeContains。
func LikePrefix(keyword string) string {
	return likeEscaper.Replace(keyword) + "%"
}
