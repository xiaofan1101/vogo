package repocheck

import (
	"testing"
	"time"

	"github.com/gogf/gf/v2/encoding/gjson"
)

// Server 默认连接池有上限：GoFrame 默认不限制打开的连接数，压力下会耗尽数据库连接。
// 默认连接池保留常驻空闲连接和较长的连接寿命，但不设 maxOpen：请求事务持有连接时部分路径还会另取连接，
// 硬上限在高并发下会让请求互相等待连接而永久阻塞。
func TestDefaultDatabasePoolKeepsIdleConnectionsWithoutAHardCap(t *testing.T) {
	config, err := gjson.LoadContent([]byte(readRepositoryFile(t, "../../../manifest/config/config.yaml")))
	if err != nil {
		t.Fatal(err)
	}
	maxOpen := config.Get("database.default.maxOpen").Int()
	maxIdle := config.Get("database.default.maxIdle").Int()
	lifetime, err := time.ParseDuration(config.Get("database.default.maxLifeTime").String())
	if maxOpen != 0 || maxIdle <= 0 || err != nil || lifetime < time.Minute {
		t.Fatalf("database.default must keep idle connections without a hard cap: maxOpen=%d maxIdle=%d maxLifeTime=%v err=%v", maxOpen, maxIdle, lifetime, err)
	}
}
