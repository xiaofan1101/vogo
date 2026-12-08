package identity

import (
	"context"
	"strconv"
	"testing"
	"time"

	"github.com/gogf/gf/v2/frame/g"

	systemcredential "vogo/internal/service/system/credential"
	"vogo/internal/testutil/pgtest"
	"vogo/utility/snowflake"
)

// 只接 SAML/OIDC 的租户没有目录同步任务，过期登录票据也要在调度扫描租户时清理，不能一直留在库里。
func TestExpiredIdentityTicketsAreCleanedForFederatedOnlyTenantPostgres(t *testing.T) {
	tenant := pgtest.NewTenant(t)
	ctx := context.Background()
	source, expired, fresh := snowflake.GenID(), snowflake.GenID(), snowflake.GenID()
	t.Cleanup(func() {
		for _, query := range []string{"DELETE FROM shared.admin_identity_ticket WHERE tenant_id=$1", "DELETE FROM shared.admin_identity_source WHERE tenant_id=$1"} {
			if _, err := g.DB().Exec(context.Background(), query, tenant); err != nil {
				t.Errorf("cleanup identity ticket fixture: %v", err)
			}
		}
	})
	if _, err := g.DB().Exec(ctx, `INSERT INTO shared.admin_identity_source (id,tenant_id,name,kind,status) VALUES($1,$2,'单点登录','saml',1)`, source, tenant); err != nil {
		t.Fatal(err)
	}
	for id, expiresAt := range map[int64]time.Time{expired: time.Now().Add(-time.Minute), fresh: time.Now().Add(time.Minute)} {
		if _, err := g.DB().Exec(ctx, `INSERT INTO shared.admin_identity_ticket (id,tenant_id,source_id,source_version,state_hash,browser_hash,expires_at) VALUES($1,$2,$3,1,$4,$4,$5)`,
			id, tenant, source, systemcredential.IdentityHash(strconv.FormatInt(id, 10)), expiresAt); err != nil {
			t.Fatal(err)
		}
	}

	cursor := ""
	for range 1000 {
		if _, err := scanIdentityCandidates(ctx, &cursor); err != nil {
			t.Fatal(err)
		}
		if cursor == "" {
			break
		}
	}

	for id, kept := range map[int64]bool{expired: false, fresh: true} {
		count, err := g.DB().GetValue(ctx, "SELECT COUNT(*) FROM shared.admin_identity_ticket WHERE id=$1", id)
		if err != nil {
			t.Fatal(err)
		}
		if (count.Int() == 1) != kept {
			t.Fatalf("ticket %d kept=%v, want %v", id, count.Int() == 1, kept)
		}
	}
}
