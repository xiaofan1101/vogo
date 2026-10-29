package system

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"vogo/internal/model"
)

// 字典导入在一个事务里完成，总条数要有上限，避免一次导入长时间锁表。
func TestDictImportLimitsTheTotalNumberOfItems(t *testing.T) {
	data := &model.DictTransfer{}
	for i := range 3 {
		dictionary := model.DictTransferType{Name: "字典", Type: fmt.Sprintf("bulk_%d", i), Status: 1}
		for j := range 1000 {
			dictionary.Items = append(dictionary.Items, model.DictTransferItem{Label: "项", Value: fmt.Sprint(j), Status: 1})
		}
		data.Dictionaries = append(data.Dictionaries, dictionary)
	}
	if err := validateDictTransfer(context.Background(), data); err == nil || !strings.Contains(err.Error(), "2000") {
		t.Fatalf("an import of 3000 items must be rejected, got %v", err)
	}
}
