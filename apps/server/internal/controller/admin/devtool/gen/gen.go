package gen

import (
	genv1 "vogo/api/admin/devtool/gen/v1"
	"vogo/internal/model"
)

func toGenSelectOptions(items []model.GenSelectOption) []genv1.SelectOption {
	result := make([]genv1.SelectOption, 0, len(items))
	for _, item := range items {
		result = append(result, genv1.SelectOption{Value: item.Value, Label: item.Label})
	}
	return result
}
