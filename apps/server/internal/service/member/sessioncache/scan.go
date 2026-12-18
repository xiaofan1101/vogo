package sessioncache

import (
	"context"
	"strings"

	"github.com/gogf/gf/v2/container/gvar"
	"github.com/gogf/gf/v2/errors/gerror"
	"github.com/gogf/gf/v2/util/gconv"
)

type redisScanDeleteStore interface {
	Do(ctx context.Context, command string, args ...any) (*gvar.Var, error)
}

func deleteSessionsWithStore(ctx context.Context, store redisScanDeleteStore, tenant string, id int64) error {
	prefix := Key(tenant, id, "")
	pattern := prefix + "*"
	var cursor uint64
	for {
		result, err := store.Do(ctx, "SCAN", cursor, "MATCH", pattern, "COUNT", 100)
		if err != nil {
			return err
		}
		nextCursor, keys, ok := parseScanPage(result.Interfaces())
		if !ok {
			return gerror.New("Redis SCAN 返回格式不正确")
		}
		cursor = nextCursor
		for _, key := range keys {
			sid, found := strings.CutPrefix(key, prefix)
			if !found || sid == "" {
				continue
			}
			if err := removeWithStore(ctx, store, tenant, id, sid); err != nil {
				return err
			}
		}
		if cursor == 0 {
			return nil
		}
	}
}
func parseScanPage(scanResult []interface{}) (cursor uint64, keys []string, ok bool) {
	if len(scanResult) != 2 {
		return 0, nil, false
	}
	return gconv.Uint64(scanResult[0]), gconv.Strings(scanResult[1]), true
}
