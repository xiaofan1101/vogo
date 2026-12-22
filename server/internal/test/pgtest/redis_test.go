package pgtest

import (
	"testing"

	"github.com/gogf/gf/v2/database/gredis"
)

func TestIntegrationRedisRequiresExplicitAddressAndRestoresConfiguration(t *testing.T) {
	t.Setenv(RunDBTestsEnv, "1")
	for _, address := range []string{"", "localhost", ":6379", "localhost:0", "localhost:65536"} {
		t.Setenv(RedisAddressEnv, address)
		if _, err := configureRedisFromEnv(); err == nil {
			t.Fatalf("accepted invalid test Redis address %q", address)
		}
	}
	before, existed := gredis.GetConfig()
	t.Setenv(RedisAddressEnv, "127.0.0.1:16379")
	restore, err := configureRedisFromEnv()
	if err != nil {
		t.Fatal(err)
	}
	configured, ok := gredis.GetConfig()
	if !ok || configured.Address != "127.0.0.1:16379" {
		t.Fatal("explicit Redis endpoint was not installed")
	}
	restore()
	after, exists := gredis.GetConfig()
	if exists != existed || (exists && after.Address != before.Address) {
		t.Fatal("Redis configuration was not restored")
	}
}
