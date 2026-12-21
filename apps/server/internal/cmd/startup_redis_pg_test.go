package cmd

import (
	"os"
	"testing"

	"github.com/gogf/gf/v2/database/gredis"

	"vogo/internal/test/pgtest"
)

func TestRedisStartupProbeWithDedicatedRedis(t *testing.T) {
	pgtest.RequireDB(t)
	if err := probeRedis(t.Context(), gredis.Config{Address: os.Getenv(pgtest.RedisAddressEnv)}); err != nil {
		t.Fatal(err)
	}
}
