package user

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"strings"
	"testing"
	"time"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gtime"

	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/library/inputerror"
	"vogo/internal/library/tenancy"
	"vogo/internal/model"
	"vogo/internal/model/do"
	systemaccess "vogo/internal/service/system/access"
	systemsession "vogo/internal/service/system/session"
	"vogo/internal/test/bizfixture"
	"vogo/internal/test/pgtest"
)

var errRollbackExportCase = errors.New("rollback export case")

// exportUsersAs 以 actor 的会话导出用户名为 username 的用户，返回去掉 BOM 的文件内容。
func exportUsersAs(ctx context.Context, actor, version int64, username string) (string, error) {
	download, _, err := Default().ExportCSV(ctx, model.UserCSVExportInput{Username: username, ActorUserId: actor, ActorSessionVersion: version})
	if err != nil {
		return "", err
	}
	defer func() { _ = download.Close() }()
	content, err := io.ReadAll(download)
	return string(bytes.TrimPrefix(content, []byte("\xef\xbb\xbf"))), err
}

// 用户导出按库里的会话版本和账号状态复核操作人：会话已失效（退出登录、被踢下线）、账号停用、不在有效期内时导出失败。
// 防的情形：导出只认提交时带来的身份，账号被停用或会话被收回后仍能把用户数据导出去。
func TestUserCSVExportStopsForAnActorWhoLostAccessPostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		version, err := systemsession.EnsureAdminSessionVersionTx(ctx, tx, consts.DefaultTenantId, f.Actor)
		if err != nil {
			return err
		}
		if content, err := exportUsersAs(ctx, f.Actor, version, f.Username); err != nil || !strings.Contains(content, f.Username) {
			return fmt.Errorf("the actor's current session must export, got %q err=%v", content, err)
		}
		updateActor := func(data do.AdminUser) func(context.Context, gdb.TX) error {
			return func(ctx context.Context, tx gdb.TX) error {
				_, err := dao.AdminUser.Ctx(ctx).TX(tx).Where(do.AdminUser{Id: f.Actor, TenantId: consts.DefaultTenantId}).Data(data).Update()
				return err
			}
		}
		failures := []string{}
		for _, tc := range []struct {
			name, wantKey string
			change        func(context.Context, gdb.TX) error
		}{
			{"revoked session", "auth.session_expired", func(ctx context.Context, tx gdb.TX) error {
				return systemsession.BumpAdminSessionVersionTx(ctx, tx, consts.DefaultTenantId, f.Actor)
			}},
			{"disabled account", "auth.account_disabled", updateActor(do.AdminUser{Status: consts.StatusDisabled})},
			{"expired account", "auth.account_expired", updateActor(do.AdminUser{ValidUntil: gtime.NewFromTime(time.Now().Add(-time.Hour))})},
			{"account not started", "auth.account_not_started", updateActor(do.AdminUser{ValidFrom: gtime.NewFromTime(time.Now().Add(time.Hour))})},
		} {
			// 每种情形在保存点里改动、导出后回滚，互不影响。
			var exportErr error
			err := tx.Transaction(ctx, func(ctx context.Context, tx gdb.TX) error {
				if err := tc.change(ctx, tx); err != nil {
					return err
				}
				_, exportErr = exportUsersAs(ctx, f.Actor, version, f.Username)
				return errRollbackExportCase
			})
			if !errors.Is(err, errRollbackExportCase) {
				return err
			}
			if message, _ := inputerror.Message(exportErr); message.Key != tc.wantKey {
				failures = append(failures, fmt.Sprintf("%s: want %s, got %v", tc.name, tc.wantKey, exportErr))
			}
		}
		if len(failures) > 0 {
			return fmt.Errorf("the export must stop for an actor who lost access: %s", strings.Join(failures, "; "))
		}
		return nil
	})
}

// 用户导出走字段权限：对操作人隐藏的列不出现在导出文件里。防的情形：导出绕过字段权限，列表里看不到的姓名在文件里能看到。
func TestUserCSVExportLeavesOutHiddenFieldsPostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		if err := bizfixture.SetActorPermissions(ctx, tx, f, systemaccess.DataScopeAll, nil); err != nil {
			return err
		}
		role, err := bizfixture.ActorRoleID(ctx, tx, f)
		if err != nil {
			return err
		}
		if err := bizfixture.SetRoleFieldPermissions(ctx, tx, role, "system:user.realName:hidden"); err != nil {
			return err
		}
		version, err := systemsession.EnsureAdminSessionVersionTx(ctx, tx, consts.DefaultTenantId, f.Actor)
		if err != nil {
			return err
		}
		content, err := exportUsersAs(ctx, f.Actor, version, f.Username)
		if err != nil {
			return err
		}
		header, _, _ := strings.Cut(content, "\n")
		if !strings.Contains(header, "username") || strings.Contains(header, "real_name") || strings.Contains(content, "删除回归用户") {
			return fmt.Errorf("the hidden real name must not be exported, got %q", content)
		}
		return nil
	})
}

// 导出的每一页在读完之后、同一个事务里再复核一次操作人：读这一页期间会话被收回（例如被踢下线并提交），这一页不能交出去。
// 用表锁让这一页的查询停在读部门表上：第一次复核已经通过，持锁的事务同时收回会话并提交，查询读完后复核必须失败。
// 防的情形：只在读之前复核，读的过程中被收回权限的人仍能拿到这一页数据。
func TestUserCSVExportPageRevalidatesTheActorAfterReadingPostgres(t *testing.T) {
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
	input := model.UserCSVExportInput{ActorUserId: ct.Actor, ActorSessionVersion: version}
	if _, err := Default().ExportCSVPage(ctx, input, 1); err != nil {
		t.Fatalf("the actor's current session must read the page, got %v", err)
	}

	pageErr, err := pgtest.ContendWithHeldLocks(ctx, func(ctx context.Context, tx gdb.TX) error {
		if err := tenancy.SetTenantScopeTx(ctx, tx, ct.ID); err != nil {
			return err
		}
		if err := systemsession.BumpAdminSessionVersionTx(ctx, tx, ct.ID, ct.Actor); err != nil {
			return err
		}
		// 复核只读账号和会话版本，列表查询要关联部门表：锁住部门表，查询就停在复核之后。
		_, err := tx.Exec("LOCK TABLE shared.admin_dept IN ACCESS EXCLUSIVE MODE")
		return err
	}, func() error {
		_, err := Default().ExportCSVPage(ctx, input, 1)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	if message, _ := inputerror.Message(pageErr); message.Key != "auth.session_expired" {
		t.Errorf("a page read while the session was revoked must be refused after reading, got %v", pageErr)
	}
}
