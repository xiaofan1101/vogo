package utility

import (
	"strings"
	"testing"
)

func TestBuildAcquireSnowflakeNodeLeaseSQLUsesSharedDbLease(t *testing.T) {
	sql := buildAcquireSnowflakeNodeLeaseSQL()
	upper := strings.ToUpper(sql)

	for _, want := range []string{
		"PUBLIC.SERVER_NODE_LEASE",
		"ON CONFLICT (NODE_ID)",
		"LEASE_UNTIL < NOW()",
		"INSTANCE_ID = EXCLUDED.INSTANCE_ID",
		"RETURNING NODE_ID",
	} {
		if !strings.Contains(upper, want) {
			t.Fatalf("lease SQL should contain %q, got:\n%s", want, sql)
		}
	}
}

func TestInitSnowflakeWithNodeIdRejectsInvalidRange(t *testing.T) {
	if err := InitSnowflakeWithNodeID(-1); err == nil {
		t.Fatal("negative node id should be rejected")
	}
	if err := InitSnowflakeWithNodeID(1024); err == nil {
		t.Fatal("node id above 1023 should be rejected")
	}
}
