package agentmanager

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/gogf/gf/v2/frame/g"

	"vogo/internal/testutil/pgtest"
	"vogo/utility/snowflake"
)

func TestRevokeIssuedEnrollmentTicketPersistsRevokedState(t *testing.T) {
	if os.Getenv(pgtest.RunDBTestsEnv) != "1" {
		t.Skip("set VOGO_RUN_DB_TESTS=1 to run PostgreSQL integration tests")
	}
	ctx := context.Background()
	ticketID := snowflake.GenID()
	token, tokenHash, err := issueEnrollmentTicketToken("default", ticketID+1, ticketID, time.Now().UTC().Add(time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	if _, err = g.DB().Exec(ctx, `INSERT INTO shared.agent_enrollment_ticket
		(id,tenant_id,runtime_environment_id,configuration_id,token_hash,expires_at,status)
		VALUES($1,'default',$2,$3,$4,$5,'issued')`, ticketID, ticketID+2, ticketID+1, tokenHash, time.Now().UTC().Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_, _ = g.DB().Exec(context.Background(), "DELETE FROM shared.agent_enrollment_ticket WHERE tenant_id='default' AND id=$1", ticketID)
	})

	if err = New().revokeIssuedEnrollmentTicket(ctx, "default", token); err != nil {
		t.Fatal(err)
	}
	var row struct {
		Status string `json:"status"`
	}
	if err = g.DB().Raw("SELECT status FROM shared.agent_enrollment_ticket WHERE tenant_id='default' AND id=$1", ticketID).Scan(&row); err != nil {
		t.Fatal(err)
	}
	if row.Status != "revoked" {
		t.Fatalf("ticket status=%q, want revoked", row.Status)
	}
}
