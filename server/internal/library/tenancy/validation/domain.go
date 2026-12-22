package validation

import (
	"errors"

	"github.com/lib/pq"
)

// IsDomainConflict 判断写入租户是否撞上域名唯一索引（不区分大小写，只算未删除的租户）。新建、编辑租户和恢复已删除的租户都会写域名，
// 由数据库唯一索引判重，同时提交的写入也不会漏判。
func IsDomainConflict(err error) bool {
	var pqErr *pq.Error
	return errors.As(err, &pqErr) && pqErr.Code == "23505" && pqErr.Constraint == "uk_tenant_domain"
}
