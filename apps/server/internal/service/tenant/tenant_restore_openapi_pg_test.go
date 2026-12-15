package tenant

import (
	"fmt"
	"strings"
	"testing"

	"github.com/gogf/gf/v2/frame/g"

	"vogo/internal/consts"
	tenantbackup "vogo/internal/service/tenant/backup"
	"vogo/internal/test/pgtest"
	"vogo/utility/snowflake"
)

// 恢复带开放接口发布和 API Token 的备份时，恢复出的发布和令牌一律停用、换上新的公开键和令牌键，平台的访问定位表
// 只留新键（旧键删掉）：备份里的旧令牌、旧公开地址恢复后不能再调用，要管理员重新启用或轮换。防的是借恢复旧备份
// 复活已经吊销或泄露的访问凭证。
func TestRestoreReissuesManagedAPILocatorsDisabledPostgres(t *testing.T) {
	pgtest.RequireDB(t)
	useLocalBackupDirectory(t)
	ctx := platformAdminContext()
	tenantID := newPackagedTenant(t, ctx, "oapi")
	role, err := g.DB().GetValue(ctx, "SELECT id FROM shared.admin_role WHERE tenant_id=$1 AND code=$2", tenantID, consts.RoleCodeTenantAdmin)
	if err != nil || role.Int64() == 0 {
		t.Fatalf("the packaged tenant needs its admin role (err=%v)", err)
	}
	registration, token := snowflake.GenID(), snowflake.GenID()
	oldPublic, oldToken := fmt.Sprintf("oldpub%d", registration), fmt.Sprintf("oldtok%d", token)
	execTenantSQL(t, ctx, tenantID, `INSERT INTO open_api_registration (id, tenant_id, code, name, status, auth_mode, public_key) VALUES ($1, $2, 'openapi:config:read', '读取配置', 1, 'public', $3)`,
		registration, tenantID, oldPublic)
	execTenantSQL(t, ctx, tenantID, `INSERT INTO open_api_token (id, tenant_id, name, token_key, secret_hash, role_id, status) VALUES ($1, $2, '备份令牌', $3, $4, $5, 1)`,
		token, tenantID, oldToken, strings.Repeat("a", 64), role.Int64())
	for _, locator := range []struct {
		key, kind string
		record    int64
	}{{oldPublic, "public", registration}, {oldToken, "token", token}} {
		if _, err := g.DB().Exec(ctx, "INSERT INTO public.open_api_access_locator (key_id, kind, tenant_id, record_id) VALUES ($1, $2, $3, $4)", locator.key, locator.kind, tenantID, locator.record); err != nil {
			t.Fatal(err)
		}
	}
	backup, err := tenantbackup.TenantBackup().ExportArchive(ctx, tenantID, "开放接口恢复前")
	if err != nil {
		t.Fatal(err)
	}
	if _, err = restoreBackupAndWait(ctx, backup.Id); err != nil {
		t.Fatal(err)
	}

	locators, err := g.DB().GetAll(ctx, "SELECT key_id, kind, record_id FROM public.open_api_access_locator WHERE tenant_id=$1 ORDER BY kind", tenantID)
	if err != nil {
		t.Fatal(err)
	}
	current, err := g.DB().GetOne(ctx, `SELECT r.public_key, r.status AS registration_status, k.token_key, k.status AS token_status
		FROM shared.open_api_registration r, shared.open_api_token k
		WHERE r.tenant_id=$1 AND r.id=$2 AND k.tenant_id=$1 AND k.id=$3`, tenantID, registration, token)
	if err != nil || current.IsEmpty() {
		t.Fatalf("the restored registration and token are missing (err=%v)", err)
	}
	if current["registration_status"].Int() != 2 || current["token_status"].Int() != 2 {
		t.Fatalf("restored access must be disabled, got registration status %d and token status %d", current["registration_status"].Int(), current["token_status"].Int())
	}
	want := []struct {
		key, kind string
		record    int64
	}{{current["public_key"].String(), "public", registration}, {current["token_key"].String(), "token", token}}
	if len(locators) != len(want) {
		t.Fatalf("locators after restore = %v, want one public and one token locator", locators.List())
	}
	for index, expected := range want {
		got := locators[index]
		if got["kind"].String() != expected.kind || got["record_id"].Int64() != expected.record || got["key_id"].String() != expected.key {
			t.Fatalf("locator %d = %v, want %s locator %s for record %d", index, got.Map(), expected.kind, expected.key, expected.record)
		}
		if expected.key == oldPublic || expected.key == oldToken {
			t.Fatalf("the restored %s kept its old key %s", expected.kind, expected.key)
		}
	}
}
