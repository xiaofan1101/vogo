package backup

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"strings"
	"testing"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"

	"vogo/internal/library/tenancy"
	"vogo/internal/model"
	"vogo/internal/test/bizfixture"
	"vogo/utility/snowflake"
)

// bulkBackupRows 是大表测试每张表的行数：4 整批多一行，备份时游标取 5 次，恢复时写回 5 批。
const bulkBackupRows = 4*backupBatchRows + 1

// tenantTableDigest 返回租户在一张表里的行数和全部行内容（按编号排序）的摘要，比较恢复前后的数据。
func tenantTableDigest(t *testing.T, tenantID, table string) string {
	t.Helper()
	var digest string
	if err := tenancy.WithTenantContext(context.Background(), tenantID, func(ctx context.Context, tx gdb.TX) error {
		value, err := tx.GetValue(fmt.Sprintf(`SELECT COUNT(*) || ':' || md5(COALESCE(string_agg(row_to_json(t)::text, '' ORDER BY id), ''))
			FROM %s t WHERE tenant_id = $1`, table), tenantID)
		digest = value.String()
		return err
	}); err != nil {
		t.Fatal(err)
	}
	return digest
}

// assertManifestMatchesDatabase 核对备份文件里每张表：行数和库里这个租户的行数一致，文件的校验值对得上。
func assertManifestMatchesDatabase(t *testing.T, path, tenantID string) {
	t.Helper()
	archive, err := openBackupArchive(path, tenantID)
	if err != nil {
		t.Fatal(err)
	}
	defer archive.Close()
	sources, err := tenantArchiveTables()
	if err != nil {
		t.Fatal(err)
	}
	if len(archive.manifest.Tables) != len(sources) {
		t.Fatalf("the manifest must list every table, got %d of %d", len(archive.manifest.Tables), len(sources))
	}
	for _, source := range sources {
		table, ok := archive.table(source.qualified())
		if !ok {
			t.Fatalf("the manifest is missing %s", source.qualified())
		}
		count, err := g.DB().GetValue(context.Background(), fmt.Sprintf("SELECT COUNT(*) FROM %s WHERE %s = $1", source.qualified(), source.tenantColumn), tenantID)
		if err != nil {
			t.Fatal(err)
		}
		if table.Rows != count.Int64() {
			t.Fatalf("%s has %d rows in the database but %d in the backup", source.qualified(), count.Int64(), table.Rows)
		}
		if err := archive.verifyTable(table); err != nil {
			t.Fatalf("%s does not match its checksum: %v", source.qualified(), err)
		}
	}
}

// corruptBackupLine 改掉备份文件里一张表的一行（行数不变），返回改之前的文件内容，测试结束时放回。
func corruptBackupLine(t *testing.T, path, table, from, to string) []byte {
	t.Helper()
	original, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	changed := rewriteArchiveEntry(t, path, backupTableFile("shared", table), func(content []byte) []byte {
		if !bytes.Contains(content, []byte(from)) {
			t.Fatalf("%s does not contain %q", table, from)
		}
		return bytes.Replace(content, []byte(from), []byte(to), 1)
	})
	raw, err := os.ReadFile(changed)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, raw, 0o600); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.WriteFile(path, original, 0o600) })
	return original
}

// 几万行的租户：备份按批写出，每张表的文件行数、校验值和库里一致；恢复会员资料只读会员表（别的表文件坏了也照常做）；
// 改坏一张表的一行时恢复回原租户失败、报出那张表，库里的数据不变；文件放回后恢复，数据回到备份时的样子。
func TestBackupStreamsALargeTenantAndRestoresItPostgres(t *testing.T) {
	tenantID := newMemberRestoreTenant(t)
	ctx := memberRestoreContext()
	base := snowflake.GenID()
	// 岗位表照常回滚（站内信表恢复时保持现状，见 sendStateRestoreTables），拿它当要写回的大表。
	execMemberSQL(t, tenantID, `INSERT INTO admin_post (id, tenant_id, name, code)
		SELECT $2::bigint + g, $1, 'post ' || g, 'p' || g FROM generate_series(1, $3::int) g`, tenantID, base, bulkBackupRows)
	execMemberSQL(t, tenantID, `INSERT INTO tenant_member (id, tenant_id, user_id, username, nickname, local_login_enabled)
		SELECT $2::bigint + g, $1, 'r' || lpad(g::text, 9, '0'), 'bulk_' || g || '_' || $2::bigint, '备份时的昵称', false FROM generate_series(1, $3::int) g`, tenantID, base, bulkBackupRows)
	before := tenantTableDigest(t, tenantID, "admin_post")

	backup, err := exportBackupNow(ctx, tenantID, "大表测试")
	if err != nil {
		t.Fatal(err)
	}
	path := backupPath(t, backup.Id)
	if !strings.HasSuffix(path, ".zip") {
		t.Fatalf("the backup must be a zip file, got %s", path)
	}
	assertManifestMatchesDatabase(t, path, tenantID)

	execMemberSQL(t, tenantID, `DELETE FROM admin_post WHERE tenant_id = $1 AND id % 2 = 0`, tenantID)
	execMemberSQL(t, tenantID, `UPDATE admin_post SET name = '改过的名称' WHERE tenant_id = $1`, tenantID)
	changed := tenantTableDigest(t, tenantID, "admin_post")
	// 要改回的会员分在不同的读取批里：第一个、第二批的第一个、最后一个。
	members := []int64{base + 1, base + backupBatchRows + 1, base + bulkBackupRows}
	execMemberSQL(t, tenantID, `UPDATE tenant_member SET nickname = '错的昵称' WHERE tenant_id = $1 AND id = ANY($2::bigint[])`, tenantID, postgresBigintArray(members))

	original := corruptBackupLine(t, path, "admin_post", `"name":"post 7"`, `"name":"post X"`)
	ids := make([]string, len(members))
	for i, id := range members {
		ids[i] = fmt.Sprint(id)
	}
	if _, err := Default().CreateMemberRestore(ctx, &model.TenantMemberRestoreCreateInput{BackupId: backup.Id, Scope: memberRestoreScopeMembers, MemberIds: ids}); err != nil {
		t.Fatal(err)
	}
	runMemberRestores(t, ctx)
	for _, id := range members {
		if nickname := memberRow(t, tenantID, id)["nickname"].String(); nickname != "备份时的昵称" {
			t.Fatalf("member %d must be restored from the member table alone, got nickname %q", id, nickname)
		}
	}

	// 菜单同步由租户模块注册（它的恢复测试在租户包里），这里换成什么都不做的。
	previousMenuSync := restoredMenuSync
	restoredMenuSync = func(context.Context, string, string) (func(context.Context, gdb.TX) error, error) {
		return func(context.Context, gdb.TX) error { return nil }, nil
	}
	t.Cleanup(func() { restoredMenuSync = previousMenuSync })
	restore, err := Default().Restore(ctx, &model.TenantBackupRestoreInput{Id: backup.Id})
	if err != nil {
		t.Fatal(err)
	}
	err = Default().ProcessRestores(context.Background())
	if e := bizfixture.ExpectClientError(err, "backup.table_corrupted"); e != nil {
		t.Fatal(e)
	}
	if status, _, reason, maintenance := restoreTaskState(t, restore.Id, tenantID); status != tenantRestoreFailed || reason != "backup.table_corrupted" || maintenance != "manual" {
		t.Fatalf("a corrupted table must fail the restore at once, got status=%s reason=%q maintenance=%q", status, reason, maintenance)
	}
	if got := tenantTableDigest(t, tenantID, "admin_post"); got != changed {
		t.Fatalf("a failed restore must leave the data unchanged, got %s want %s", got, changed)
	}

	if err := os.WriteFile(path, original, 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := Default().Restore(ctx, &model.TenantBackupRestoreInput{Id: backup.Id}); err != nil {
		t.Fatal(err)
	}
	if err := Default().ProcessRestores(context.Background()); err != nil {
		t.Fatal(err)
	}
	if got := tenantTableDigest(t, tenantID, "admin_post"); got != before {
		t.Fatalf("the restore must bring the table back to the backup, got %s want %s", got, before)
	}
}
