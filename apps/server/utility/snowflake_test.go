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
	} {
		if !strings.Contains(upper, want) {
			t.Fatalf("lease SQL should contain %q, got:\n%s", want, sql)
		}
	}
	for _, forbidden := range []string{"RETURNING", "LIMIT"} {
		if strings.Contains(upper, forbidden) {
			t.Fatalf("lease SQL should not contain %q, got:\n%s", forbidden, sql)
		}
	}
}

func TestBuildRenewSnowflakeNodeLeaseSQLUsesExecCompatibleUpdate(t *testing.T) {
	sql := buildRenewSnowflakeNodeLeaseSQL()
	upper := strings.ToUpper(sql)

	for _, want := range []string{
		"UPDATE PUBLIC.SERVER_NODE_LEASE",
		"WHERE NODE_ID = $1",
		"AND INSTANCE_ID = $2",
	} {
		if !strings.Contains(upper, want) {
			t.Fatalf("renew SQL should contain %q, got:\n%s", want, sql)
		}
	}
	for _, forbidden := range []string{"RETURNING", "LIMIT"} {
		if strings.Contains(upper, forbidden) {
			t.Fatalf("renew SQL should not contain %q, got:\n%s", forbidden, sql)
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
