package backup

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gcfg"

	"vogo/internal/library/bizctx"
	"vogo/internal/library/pgmodel"
	"vogo/internal/library/tenancy"
	systemattachment "vogo/internal/service/system/attachment"
	"vogo/internal/test/pgtest"
	"vogo/utility/snowflake"
)

var dataExportAllCodes = []string{"system:data-export:list", "system:data-export:create", "system:data-export:download"}

// dataExportFixture 是一个普通租户：备份目录和附件目录都在临时目录里，测试结束删除租户的账号、角色、菜单、导出记录和文件。
type dataExportFixture struct {
	ctx         context.Context
	tenant      string
	backupRoot  string
	uploadRoot  string
	menuIdsCode map[string]int64
}

func newDataExportFixture(t *testing.T) *dataExportFixture {
	t.Helper()
	if os.Getenv(pgtest.RunDBTestsEnv) != "1" {
		t.Skip("requires PostgreSQL integration database")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	t.Cleanup(cancel)
	f := &dataExportFixture{ctx: ctx, backupRoot: t.TempDir(), uploadRoot: t.TempDir(), menuIdsCode: map[string]int64{}}
	raw, _ := json.Marshal(map[string]any{"tenant": map[string]any{"backup": map[string]any{"path": f.backupRoot, "driver": "local"}}})
	adapter, err := gcfg.NewAdapterContent(string(raw))
	if err != nil {
		t.Fatal(err)
	}
	previous := g.Cfg().GetAdapter()
	g.Cfg().SetAdapter(adapter)
	t.Cleanup(func() { g.Cfg().SetAdapter(previous) })
	f.tenant = f.newTenant(t)
	return f
}

// newTenant 建一个普通租户，并登记测试结束时要删除的租户数据。
func (f *dataExportFixture) newTenant(t *testing.T) string {
	t.Helper()
	tenant := pgtest.NewTenant(t)
	t.Cleanup(func() {
		// 租户业务数据随 pgtest.NewTenant 的分区一起清理。
		if _, err := g.DB().Exec(context.Background(), "DELETE FROM public.tenant_backup_record WHERE tenant_id=$1", tenant); err != nil {
			t.Errorf("cleanup data export fixture: %v", err)
		}
	})
	return tenant
}

// user 在 tenant 里建一个账号：角色持有 codes 里的按钮权限，fieldPermissions 是角色的字段权限（["*"] 表示全部可见）。
func (f *dataExportFixture) user(t *testing.T, tenant string, codes []string, fieldPermissions string) context.Context {
	t.Helper()
	userId, roleId := snowflake.GenID(), snowflake.GenID()
	f.execTenant(t, tenant, `INSERT INTO shared.admin_user (id,tenant_id,username,password,real_name,status) VALUES ($1,$2,$3,'unusable-test-hash','导出测试账号',1)`,
		userId, tenant, fmt.Sprintf("export_%d", userId))
	f.execTenant(t, tenant, `INSERT INTO shared.admin_role (id,tenant_id,name,code,data_scope,status,field_permissions) VALUES ($1,$2,'导出测试角色',$3,1,1,$4::jsonb)`,
		roleId, tenant, fmt.Sprintf("export_role_%d", roleId), fieldPermissions)
	f.execTenant(t, tenant, `INSERT INTO shared.admin_user_role (id,tenant_id,user_id,role_id) VALUES ($1,$2,$3,$4)`, snowflake.GenID(), tenant, userId, roleId)
	for _, code := range codes {
		key := tenant + "|" + code
		menuId := f.menuIdsCode[key]
		if menuId == 0 {
			menuId = snowflake.GenID()
			f.menuIdsCode[key] = menuId
			f.execTenant(t, tenant, `INSERT INTO shared.admin_menu (id,tenant_id,pid,level,tree_path,name,title,type,auth_code,status) VALUES ($1,$2,0,1,'0/',$3,'数据导出按钮',3,$4,1)`,
				menuId, tenant, fmt.Sprintf("DataExportButton%d", menuId), code)
		}
		f.execTenant(t, tenant, `INSERT INTO shared.admin_role_menu (id,tenant_id,role_id,menu_id) VALUES ($1,$2,$3,$4)`, snowflake.GenID(), tenant, roleId, menuId)
	}
	return bizctx.WithValues(f.ctx, bizctx.Values{TenantID: tenant, UserID: userId})
}

func (f *dataExportFixture) exec(t *testing.T, query string, args ...any) {
	t.Helper()
	f.execTenant(t, f.tenant, query, args...)
}

func (f *dataExportFixture) execTenant(t *testing.T, tenant, query string, args ...any) {
	t.Helper()
	if err := tenancy.WithTenantContext(f.ctx, tenant, func(ctx context.Context, tx gdb.TX) error {
		return pgmodel.RequireOne(tx.ExecContext(ctx, query, args...))
	}); err != nil {
		t.Fatal(err)
	}
}

// attachment 登记一个本地附件；withFile 为假时只登记元数据，模拟文件已丢失。
func (f *dataExportFixture) attachment(t *testing.T, name string, content []byte, withFile bool) int64 {
	t.Helper()
	id := snowflake.GenID()
	path := filepath.Join(f.uploadRoot, f.tenant, fmt.Sprintf("%d-%s", id, name))
	if withFile {
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, content, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	locator, err := json.Marshal(systemattachment.AttachmentObjectLocator{Version: 1, Driver: "local", Path: path, LocalRoot: f.uploadRoot})
	if err != nil {
		t.Fatal(err)
	}
	f.exec(t, `INSERT INTO shared.sys_attachment (id,tenant_id,name,url,size,ext,mime_type,driver,path,status) VALUES ($1,$2,$3,'',$4,'txt','text/plain','local',$5,1)`,
		id, f.tenant, name, len(content), path)
	f.exec(t, `INSERT INTO shared.sys_attachment_delete_queue (id,tenant_id,attachment_id,driver,path,url,status) VALUES ($1,$2,$3,'local',$4,$5,'done')`,
		snowflake.GenID(), f.tenant, id, path, string(locator))
	return id
}

// runQueuedExport 领取并执行一个排队的数据导出，返回执行后的记录。
func (f *dataExportFixture) runQueuedExport(t *testing.T, id string) tenantBackupExportJob {
	t.Helper()
	job, err := (&TenantBackupService{}).claimDataExportJob(f.ctx)
	if err != nil {
		t.Fatal(err)
	}
	if job.id != id {
		t.Fatalf("claimed %q, want %q", job.id, id)
	}
	if _, err := (&TenantBackupService{}).executeExportJob(f.ctx, job); err != nil {
		t.Fatal(err)
	}
	return job
}
