package system

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"strings"
	"testing"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/encoding/gjson"
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/net/ghttp"
	"github.com/gogf/gf/v2/util/guid"

	"vogo/internal/consts"
	exporttaskctrl "vogo/internal/controller/admin/system/exporttask"
	"vogo/internal/dao"
	"vogo/internal/library/bizctx"
	"vogo/internal/library/inputerror"
	"vogo/internal/library/tenancy"
	"vogo/internal/model"
	"vogo/internal/model/do"
	"vogo/internal/model/entity"
	memberservice "vogo/internal/service/member"
	systemaccess "vogo/internal/service/system/access"
	systemattachment "vogo/internal/service/system/attachment"
	"vogo/internal/service/system/exporttask"
	systemsession "vogo/internal/service/system/session"
	"vogo/internal/test/bizfixture"
	"vogo/internal/test/pgtest"
	"vogo/utility/snowflake"
)

var errRollbackMemberExportCase = errors.New("rollback member export case")

// insertExportMember 在夹具事务里建一个由操作人创建的会员，返回会员账号。
func insertExportMember(ctx context.Context, tx gdb.TX, f bizfixture.Fixture, nickname string) (string, error) {
	id := snowflake.GenID()
	username := fmt.Sprintf("export_member_%d", id)
	_, err := dao.TenantMember.Ctx(ctx).TX(tx).Data(do.TenantMember{
		Id: id, TenantId: consts.DefaultTenantId, UserId: fmt.Sprintf("m%09d", id%1_000_000_000), Username: username,
		Password: "unusable-test-hash", Nickname: nickname, Status: consts.StatusEnabled, CreatedBy: f.Actor,
	}).Insert()
	return username, err
}

// exportMembersAs 以 actor 的会话导出账号含 keyword 的会员，返回去掉 BOM 的文件内容。
func exportMembersAs(ctx context.Context, actor, version int64, keyword string) (string, error) {
	download, _, err := memberservice.NewMemberService().ExportCSV(ctx, model.MemberCSVExportInput{Keyword: keyword, Status: -1, ActorUserId: actor, ActorSessionVersion: version})
	if err != nil {
		return "", err
	}
	defer func() { _ = download.Close() }()
	content, err := io.ReadAll(download)
	return string(bytes.TrimPrefix(content, []byte("\xef\xbb\xbf"))), err
}

// 会员导出走字段权限，并按库里的会话版本复核操作人：隐藏的列不出现在导出文件里；会话已被收回时导出失败。
// 防的情形：会员导出绕过字段权限，或者只认提交导出时的身份，被踢下线的人仍能导出会员数据。
func TestMemberCSVExportFollowsFieldPermissionsAndTheActorSessionPostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		username, err := insertExportMember(ctx, tx, f, "隐藏昵称")
		if err != nil {
			return err
		}
		if err := bizfixture.SetActorPermissions(ctx, tx, f, systemaccess.DataScopeAll, nil); err != nil {
			return err
		}
		role, err := bizfixture.ActorRoleID(ctx, tx, f)
		if err != nil {
			return err
		}
		if err := bizfixture.SetRoleFieldPermissions(ctx, tx, role, "member:tenant-member.nickname:hidden"); err != nil {
			return err
		}
		version, err := systemsession.EnsureAdminSessionVersionTx(ctx, tx, consts.DefaultTenantId, f.Actor)
		if err != nil {
			return err
		}
		failures := []string{}
		content, err := exportMembersAs(ctx, f.Actor, version, username)
		header, _, _ := strings.Cut(content, "\n")
		if err != nil || !strings.Contains(content, username) || strings.Contains(header, "nickname") || strings.Contains(content, "隐藏昵称") {
			failures = append(failures, fmt.Sprintf("the export must carry the member without the hidden nickname, got %q err=%v", content, err))
		}

		// 收回会话在保存点里做，导出后回滚。
		var exportErr error
		err = tx.Transaction(ctx, func(ctx context.Context, tx gdb.TX) error {
			if err := systemsession.BumpAdminSessionVersionTx(ctx, tx, consts.DefaultTenantId, f.Actor); err != nil {
				return err
			}
			_, exportErr = exportMembersAs(ctx, f.Actor, version, username)
			return errRollbackMemberExportCase
		})
		if !errors.Is(err, errRollbackMemberExportCase) {
			return err
		}
		if message, _ := inputerror.Message(exportErr); message.Key != "auth.session_expired" {
			failures = append(failures, fmt.Sprintf("a revoked session must not export members, got %v", exportErr))
		}
		if len(failures) > 0 {
			return fmt.Errorf("%s", strings.Join(failures, "; "))
		}
		return nil
	})
}

// useTempDefaultStorage 把默认存储（本地）临时指到 t.TempDir，后台生成的导出文件写进临时目录；测试结束恢复原配置。
func useTempDefaultStorage(t *testing.T) {
	t.Helper()
	pgtest.RequireDB(t)
	original, err := systemattachment.DefaultStorageConfig(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if original.Driver != "local" {
		t.Fatalf("the default storage must be local, got %q", original.Driver)
	}
	if _, err := g.DB().Exec(context.Background(), "UPDATE public.sys_storage_config SET local_path=$1 WHERE id=$2", t.TempDir(), original.Id); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if _, err := g.DB().Exec(context.Background(), "UPDATE public.sys_storage_config SET local_path=$1, in_use=$2 WHERE id=$3",
			original.LocalPath, original.InUse, original.Id); err != nil {
			t.Errorf("restore the default storage: %v", err)
		}
	})
}

// cleanupExportFilesOf 测试结束删除 *actor 生成的导出文件登记：附件存储在独立事务里提交登记，不随夹具事务回滚。
func cleanupExportFilesOf(t *testing.T, actor *int64) {
	t.Cleanup(func() {
		for _, query := range []string{
			"DELETE FROM shared.sys_attachment_delete_queue WHERE tenant_id=$1 AND attachment_id IN (SELECT id FROM shared.sys_attachment WHERE tenant_id=$1 AND created_by=$2)",
			"DELETE FROM shared.sys_attachment WHERE tenant_id=$1 AND created_by=$2",
		} {
			if _, err := g.DB().Exec(context.Background(), query, consts.DefaultTenantId, *actor); err != nil {
				t.Errorf("cleanup generated export files: %v", err)
			}
		}
	})
}

// 后台的会员导出任务按提交人的身份和会话，把会员分页写进导出文件：任务成功，提交人下载到的文件里有这个会员。
// 防的情形：后台任务没把提交人和会话版本交给会员导出（每一页复核都会失败），或者没用会员导出生成文件。
func TestMemberExportTaskStagesTheMembersAsTheActorPostgres(t *testing.T) {
	useTempDefaultStorage(t)
	var actor int64
	cleanupExportFilesOf(t, &actor)
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		actor = f.Actor
		username, err := insertExportMember(ctx, tx, f, "任务会员")
		if err != nil {
			return err
		}
		version, err := systemsession.EnsureAdminSessionVersionTx(ctx, tx, consts.DefaultTenantId, f.Actor)
		if err != nil {
			return err
		}
		id, err := exporttask.New().Create(ctx, &model.ExportTaskCreateInput{ExportType: "member", Query: map[string]any{"keyword": username},
			ActorUserId: f.Actor, ActorSessionVersion: version})
		if err != nil {
			return err
		}
		if err := exporttask.New().ProcessQueued(ctx); err != nil {
			return err
		}
		// ProcessQueued 逐个租户进入它的数据范围，并进了这个测试事务，跑完停在最后一个租户上；回到平台租户再读任务。
		if err := tenancy.SetTenantScopeTx(ctx, tx, consts.DefaultTenantId); err != nil {
			return err
		}
		var task entity.SysExportTask
		if err := dao.SysExportTask.Ctx(ctx).TX(tx).Where(do.SysExportTask{Id: id, TenantId: consts.DefaultTenantId}).Scan(&task); err != nil {
			return err
		}
		if task.Status != "succeeded" || task.RowCount != 1 {
			return fmt.Errorf("the member export task must succeed with the member, got status=%s rows=%d error=%s", task.Status, task.RowCount, task.Error)
		}
		output, err := exporttask.New().Download(ctx, id)
		if err != nil {
			return err
		}
		defer func() { _ = output.Reader.Close() }()
		content, err := io.ReadAll(output.Reader)
		if err != nil || !strings.Contains(string(content), username) {
			return fmt.Errorf("the generated file must carry the member, got %q err=%v", content, err)
		}
		return nil
	})
}

// committedPlatformSuperAdmin 在平台租户建一个已提交的平台超级管理员和它的会话版本，测试结束连同它创建的导出任务一起删除。
func committedPlatformSuperAdmin(t *testing.T) (actor, version int64) {
	t.Helper()
	pgtest.RequireDB(t)
	actor = snowflake.GenID()
	t.Cleanup(func() {
		for _, query := range []string{
			"DELETE FROM shared.sys_export_task WHERE tenant_id = $1 AND created_by = $2",
			"DELETE FROM shared.auth_session_version WHERE tenant_id = $1 AND principal_id = $2",
			"DELETE FROM shared.admin_user_role WHERE tenant_id = $1 AND user_id = $2",
			"DELETE FROM shared.admin_user WHERE tenant_id = $1 AND id = $2",
		} {
			if _, err := g.DB().Exec(context.Background(), query, consts.DefaultTenantId, actor); err != nil {
				t.Errorf("cleanup platform super admin: %v", err)
			}
		}
	})
	err := tenancy.Service().WithTenantContext(context.Background(), consts.DefaultTenantId, func(ctx context.Context, tx gdb.TX) error {
		super, err := systemaccess.PlatformSuperAdminRoleIdTx(ctx, tx, consts.DefaultTenantId, false)
		if err != nil {
			return err
		}
		if _, err := dao.AdminUser.Ctx(ctx).TX(tx).Data(do.AdminUser{Id: actor, TenantId: consts.DefaultTenantId, Username: fmt.Sprintf("export_actor_%d", actor),
			Password: "unusable-test-hash", RealName: "导出操作人", Status: consts.StatusEnabled}).Insert(); err != nil {
			return err
		}
		if _, err := dao.AdminUserRole.Ctx(ctx).TX(tx).Data(do.AdminUserRole{Id: snowflake.GenID(), TenantId: consts.DefaultTenantId, UserId: actor, RoleId: super}).Insert(); err != nil {
			return err
		}
		version, err = systemsession.EnsureAdminSessionVersionTx(ctx, tx, consts.DefaultTenantId, actor)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return actor, version
}

// serveExportTasksAs 按正式的接口定义挂上导出任务接口；中间件代替登录鉴权，把 actor 和会话版本放进请求上下文。返回服务地址。
func serveExportTasksAs(t *testing.T, actor, version int64) string {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	server := g.Server(guid.S())
	server.SetDumpRouterMap(false)
	if err := server.SetListener(listener); err != nil {
		t.Fatal(err)
	}
	server.Group("/export", func(group *ghttp.RouterGroup) {
		group.Middleware(func(r *ghttp.Request) {
			r.SetCtx(bizctx.WithValues(r.GetCtx(), bizctx.Values{TenantID: consts.DefaultTenantId, UserID: actor}))
			r.SetCtxVar(consts.CtxKeyUserId, actor)
			r.SetCtxVar(consts.CtxKeySessionVersion, version)
			r.Middleware.Next()
		})
		group.Bind(exporttaskctrl.NewV1())
	})
	if err := server.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = server.Shutdown() })
	return fmt.Sprintf("http://127.0.0.1:%d", server.GetListenedPort())
}

// 创建导出任务时，接口把登录的操作人和他当前的会话版本记进任务；后台生成文件时按这两项复核身份。
// 防的情形：接口没带上会话版本（任务创建失败），或者带错了人，后台按别人的身份导出。
func TestExportTaskCreationRecordsTheSignedInActorPostgres(t *testing.T) {
	actor, version := committedPlatformSuperAdmin(t)
	address := serveExportTasksAs(t, actor, version)

	response, err := http.Post(address+"/export/create", "application/json", strings.NewReader(`{"exportType":"user","query":{}}`))
	if err != nil {
		t.Fatal(err)
	}
	_ = response.Body.Close()
	query, err := g.DB().GetValue(context.Background(), "SELECT query FROM shared.sys_export_task WHERE tenant_id = $1 AND created_by = $2", consts.DefaultTenantId, actor)
	if err != nil {
		t.Fatal(err)
	}
	envelope := gjson.New(query.String())
	if envelope.Get("actorUserId").Int64() != actor || envelope.Get("actorSessionVersion").Int64() != version {
		t.Errorf("the task must record the signed-in actor %d and session version %d, got %q", actor, version, query.String())
	}
}

// 会员导出的每一页在读完之后、同一个事务里再复核一次操作人：读这一页期间会话被收回并提交，这一页不能交出去。
// 用表锁让这一页的查询停在读会员表上：第一次复核只读账号和会话版本，已经通过；持锁的事务同时收回会话并提交，查询读完后复核必须失败。
// 防的情形：只在读之前复核，读的过程中被收回权限的人仍能拿到这一页会员数据。
func TestMemberCSVExportPageRevalidatesTheActorAfterReadingPostgres(t *testing.T) {
	ct := bizfixture.NewCommittedTenant(t)
	ctx := ct.ActorContext()
	t.Cleanup(func() {
		if _, err := g.DB().Exec(context.Background(), "DELETE FROM shared.auth_session_version WHERE tenant_id = $1", ct.ID); err != nil {
			t.Errorf("cleanup session versions: %v", err)
		}
	})
	var version int64
	ct.Commit(t, func(ctx context.Context, tx gdb.TX) error {
		var err error
		version, err = systemsession.EnsureAdminSessionVersionTx(ctx, tx, ct.ID, ct.Actor)
		return err
	})
	input := model.MemberCSVExportInput{Status: -1, ActorUserId: ct.Actor, ActorSessionVersion: version}
	if _, err := memberservice.NewMemberService().ExportCSVPage(ctx, input, 1); err != nil {
		t.Fatalf("the actor's current session must read the page, got %v", err)
	}

	pageErr, err := pgtest.ContendWithHeldLocks(ctx, func(ctx context.Context, tx gdb.TX) error {
		if err := tenancy.SetTenantScopeTx(ctx, tx, ct.ID); err != nil {
			return err
		}
		if err := systemsession.BumpAdminSessionVersionTx(ctx, tx, ct.ID, ct.Actor); err != nil {
			return err
		}
		_, err := tx.Exec("LOCK TABLE shared.tenant_member IN ACCESS EXCLUSIVE MODE")
		return err
	}, func() error {
		_, err := memberservice.NewMemberService().ExportCSVPage(ctx, input, 1)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	if message, _ := inputerror.Message(pageErr); message.Key != "auth.session_expired" {
		t.Errorf("a member page read while the session was revoked must be refused after reading, got %v", pageErr)
	}
}
