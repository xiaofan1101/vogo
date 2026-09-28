package exporttask

import (
	"context"
	"testing"

	"vogo/internal/testutil/pgtest"
)

func TestEmptyBackgroundClaimsPostgres(t *testing.T) {
	tenantID := pgtest.NewTenant(t)
	if task, claimed, err := ExportTask().claimNext(context.Background(), tenantID); err != nil || claimed || task.Id != 0 {
		t.Errorf("empty export queue: id=%d claimed=%v err=%v", task.Id, claimed, err)
	}
}
