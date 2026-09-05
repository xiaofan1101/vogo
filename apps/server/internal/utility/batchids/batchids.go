package batchids

import (
	"slices"
	"strings"

	"github.com/gogf/gf/v2/errors/gerror"
)

const MaxSize = 100

func NormalizeInt64(ids []int64) ([]int64, error) {
	if len(ids) == 0 {
		return nil, gerror.New("请选择至少一项数据")
	}
	if len(ids) > MaxSize {
		return nil, gerror.Newf("单次批量操作最多支持 %d 项", MaxSize)
	}
	result := make([]int64, 0, len(ids))
	seen := make(map[int64]struct{}, len(ids))
	for _, id := range ids {
		if id <= 0 {
			return nil, gerror.New("批量操作包含无效 ID")
		}
		if _, ok := seen[id]; ok {
			continue
		}
		seen[id] = struct{}{}
		result = append(result, id)
	}
	slices.Sort(result)
	return result, nil
}

func NormalizeStrings(ids []string) ([]string, error) {
	if len(ids) == 0 {
		return nil, gerror.New("请选择至少一项数据")
	}
	if len(ids) > MaxSize {
		return nil, gerror.Newf("单次批量操作最多支持 %d 项", MaxSize)
	}
	result := make([]string, 0, len(ids))
	seen := make(map[string]struct{}, len(ids))
	for _, rawID := range ids {
		id := strings.TrimSpace(rawID)
		if id == "" {
			return nil, gerror.New("批量操作包含无效 ID")
		}
		if _, ok := seen[id]; ok {
			continue
		}
		seen[id] = struct{}{}
		result = append(result, id)
	}
	slices.Sort(result)
	return result, nil
}
