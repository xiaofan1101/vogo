package repocheck

import (
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// tenantSchemaPattern 认业务代码里的租户 schema 名：调用 TenantSchema、自己拼 tenant_ 前缀（"tenant_" +、'tenant_' ||、
// "tenant_%s"），或直接写内置租户的 schema 名。不按 tenant_ 前缀认任意名字：很多表名也以 tenant_ 开头（tenant_member）。
var tenantSchemaPattern = regexp.MustCompile("TenantSchema\\(|[\"'`]tenant_([\"'`]|%)|\\btenant_(default|vogo_test)\\b")

// 租户的分区不启用行级安全（见 manifest/sql/tenant_partitions.sql 的 vogo_sync_tenant_partition）：运行账号只经租户事务的
// search_path 访问本租户的分区，经 shared.<表> 父表的查询仍受行级安全约束。业务代码直接写别的租户的 schema 名时，数据库
// 不再拦，所以业务代码不许出现租户 schema 名，也不许自己算它（tenancy.TenantSchema 只给租户库和测试辅助包用）。
func TestBusinessCodeNeverNamesTenantSchemas(t *testing.T) {
	root := filepath.Join("..", "..")
	allowed := []string{filepath.Join(root, "library", "tenancy"), filepath.Join(root, "test")}
	err := filepath.WalkDir(root, func(path string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return err
		}
		for _, dir := range allowed {
			if strings.HasPrefix(path, dir+string(filepath.Separator)) {
				return nil
			}
		}
		source, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		if match := tenantSchemaPattern.Find(source); match != nil {
			t.Errorf("%s 写了租户 schema 名或调用了 TenantSchema（%s）：业务代码只经 search_path 访问本租户的分区", path, match)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

// 检查规则要认出自己拼 schema 名和写内置租户 schema 名，又不能把 tenant_ 开头的表名当成 schema 名。
func TestTenantSchemaPatternSkipsTableNames(t *testing.T) {
	flagged := []string{`tenancy.TenantSchema(id)`, `"tenant_" + id`, `'tenant_' || id`, `fmt.Sprintf("tenant_%s", id)`, `FROM tenant_default.sys_log`, `"tenant_vogo_test".sys_log`}
	for _, source := range flagged {
		if !tenantSchemaPattern.MatchString(source) {
			t.Errorf("%s must be flagged", source)
		}
	}
	allowed := []string{`FROM tenant_member`, `"tenant_order"."id"`, `dao.TenantMember.Table()`, `tenant_default_package`}
	for _, source := range allowed {
		if tenantSchemaPattern.MatchString(source) {
			t.Errorf("%s must not be flagged", source)
		}
	}
}
