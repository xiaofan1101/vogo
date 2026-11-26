package configcenter

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"vogo/internal/model"
)

// 单次导入的条数先于查库检查，超出上限直接拒绝，不进入持有命名空间锁的导入事务。
func TestItemImportRejectsOversizedBatchBeforeTouchingTheDatabase(t *testing.T) {
	items := make([]model.ConfigCenterImportItem, configItemImportLimit+1)
	for i := range items {
		items[i] = model.ConfigCenterImportItem{Key: fmt.Sprintf("k%d", i), Value: "v", ValueType: "string"}
	}
	_, err := ConfigCenter().ItemImport(context.Background(), 1, "cover", items)
	if err == nil || !strings.Contains(err.Error(), fmt.Sprintf("单次最多导入 %d 个配置项", configItemImportLimit)) {
		t.Fatalf("an import of %d items must be rejected, got %v", len(items), err)
	}
}
