package batchids

import "strconv"

// Strings 把 ID 逐个转成十进制字符串，顺序不变。
func Strings(values []int64) []string {
	result := make([]string, 0, len(values))
	for _, value := range values {
		result = append(result, strconv.FormatInt(value, 10))
	}
	return result
}

// Contains 报告 values 是否含 target；ID 0 表示“没有”，永远不算包含。
func Contains(values []int64, target int64) bool {
	if target == 0 {
		return false
	}
	for _, value := range values {
		if value == target {
			return true
		}
	}
	return false
}

// SameSet 报告两组 ID 是否相同（含重复次数，不计顺序）。
func SameSet(left, right []int64) bool {
	if len(left) != len(right) {
		return false
	}
	seen := make(map[int64]int, len(left))
	for _, value := range left {
		seen[value]++
	}
	for _, value := range right {
		if seen[value] == 0 {
			return false
		}
		seen[value]--
	}
	return true
}
