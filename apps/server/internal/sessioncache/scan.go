package sessioncache

import (
	"context"

	"github.com/gogf/gf/v2/container/gvar"
	"github.com/gogf/gf/v2/errors/gerror"
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/util/gconv"
)

type redisScanDeleteStore interface {
	Do(ctx context.Context, command string, args ...any) (*gvar.Var, error)
	Del(ctx context.Context, keys ...string) (int64, error)
}

func DeleteByPattern(ctx context.Context, pattern string) error {
	return deleteRedisKeysByPatternWithStore(ctx, g.Redis(), pattern)
}

func deleteRedisKeysByPatternWithStore(ctx context.Context, store redisScanDeleteStore, pattern string) error {
	var cursor uint64
	for {
		result, err := store.Do(ctx, "SCAN", cursor, "MATCH", pattern, "COUNT", 100)
		if err != nil {
			return err
		}
		nextCursor, keys, ok := ParseScanPage(result.Interfaces())
		if !ok {
			return gerror.New("Redis SCAN 返回格式不正确")
		}
		cursor = nextCursor
		for _, key := range keys {
			if _, err := store.Del(ctx, key); err != nil {
				return err
			}
		}
		if cursor == 0 {
			return nil
		}
	}
}
func ParseScanPage(scanResult []interface{}) (cursor uint64, keys []string, ok bool) {
	if len(scanResult) != 2 {
		return 0, nil, false
	}
	return gconv.Uint64(scanResult[0]), gconv.Strings(scanResult[1]), true
}
