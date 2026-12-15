package bizfixture

import (
	"database/sql"
	"errors"
	"fmt"

	"github.com/gogf/gf/v2/errors/gerror"

	"vogo/internal/library/inputerror"
)

// ExpectClientError 检查 err 是按编码 key 创建、能告诉调用方的报错：不能是数据库的「没有行」，
// 也不能带内部错误码（接口会把它变成「系统内部错误」）。不符合时返回说明，交给 With 的回调直接返回。
func ExpectClientError(err error, key string) error {
	if errors.Is(err, sql.ErrNoRows) {
		return fmt.Errorf("want %s, got the database no-rows error: %v", key, err)
	}
	message, ok := inputerror.Message(err)
	if !ok || message.Key != key {
		return fmt.Errorf("want %s, got %v", key, err)
	}
	if !inputerror.IsClientError(err) {
		return fmt.Errorf("%s must reach the caller, got internal error code %d", key, gerror.Code(err).Code())
	}
	return nil
}
