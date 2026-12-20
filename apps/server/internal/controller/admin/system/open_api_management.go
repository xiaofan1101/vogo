package system

import (
	"github.com/gogf/gf/v2/util/gconv"
)

// Empty service results must remain JSON arrays for list and select consumers.
func OpenAPIListItems[T any](items any) ([]T, error) {
	var result []T
	if err := gconv.Scan(items, &result); err != nil {
		return nil, err
	}
	if result == nil {
		result = []T{}
	}
	return result, nil
}
