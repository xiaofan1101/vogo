package batchids

import (
	"slices"
	"strings"

	"vogo/internal/library/inputerror"
)

// MaxSize 是单次批量操作的 ID 个数上限，与报错 common.batch_limit 的文案一致。
const MaxSize = 100

// 批量 ID 不合法是调用方的输入错误，按编码返回，接口按请求语言显示提示。
const (
	idsRequiredKey = "common.batch_ids_required"
	idInvalidKey   = "common.batch_id_invalid"
	batchLimitKey  = "common.batch_limit"
)

func NormalizeInt64(ids []int64) ([]int64, error) {
	if err := checkSize(len(ids)); err != nil {
		return nil, err
	}
	result := make([]int64, 0, len(ids))
	seen := make(map[int64]struct{}, len(ids))
	for _, id := range ids {
		if id <= 0 {
			return nil, inputerror.Invalid(idInvalidKey)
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
	if err := checkSize(len(ids)); err != nil {
		return nil, err
	}
	result := make([]string, 0, len(ids))
	seen := make(map[string]struct{}, len(ids))
	for _, rawID := range ids {
		id := strings.TrimSpace(rawID)
		if id == "" {
			return nil, inputerror.Invalid(idInvalidKey)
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

// checkSize 拒绝空批量和超过 MaxSize 的批量。
func checkSize(size int) error {
	if size == 0 {
		return inputerror.Invalid(idsRequiredKey)
	}
	if size > MaxSize {
		return inputerror.Invalid(batchLimitKey)
	}
	return nil
}
