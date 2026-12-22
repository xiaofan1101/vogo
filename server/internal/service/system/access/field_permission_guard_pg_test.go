package access

import (
	"context"
	"errors"
	"fmt"
	"testing"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/errors/gerror"
	"github.com/gogf/gf/v2/frame/g"

	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/library/fieldpolicy"
	"vogo/internal/library/pgmodel"
	"vogo/internal/library/tenancy"
	"vogo/internal/model/do"
	"vogo/internal/test/bizfixture"
	"vogo/utility/snowflake"
)

// 后台公告只允许取公告原值，不能借回填或比较受限字段读取系统站内信、任务提醒。
func TestNoticeFieldGuardReadsOnlyAnnouncementsPostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, _ bizfixture.Fixture) error {
		route := fieldpolicy.Catalog.Routes["POST /admin/notice/update"]
		for _, kind := range []string{"announcement", "system", "task"} {
			id := snowflake.GenID()
			if err := pgmodel.RequireOne(dao.AdminNotice.Ctx(ctx).TX(tx).Data(do.AdminNotice{
				TenantId: consts.DefaultTenantId, Id: id, SourceKind: kind, Title: "notice", Content: "stored",
			}).Insert()); err != nil {
				return err
			}
			for _, restriction := range []string{"hidden", "readonly"} {
				restricted := fieldpolicy.With(ctx, fieldpolicy.New([]string{"system:notice.content:" + restriction}), "system:notice")
				params := map[string]any{"id": fmt.Sprint(id)}
				if restriction == "readonly" {
					params["content"] = "stored"
				}
				restored, err := PrepareFieldParams(restricted, route, params)
				if kind != "announcement" {
					if gerror.Code(err).Code() != consts.CodeNoPermission || len(restored) != 0 {
						return fmt.Errorf("%s must be outside the announcement guard for %s fields, got %v", kind, restriction, err)
					}
				} else if err != nil || (restriction == "hidden" && restored["content"] != "stored") {
					return fmt.Errorf("editing an announcement must preserve %s content, got %v", restriction, err)
				}
			}
		}
		return nil
	})
}

// 隐藏字段对操作人不可见：守卫若先拿提交值与库里的值比对，值猜错返回「无权访问或修改所选字段」、
// 猜对才进入服务返回「无数据权限」，就能逐个确认范围外账号的隐藏字段。提交了隐藏字段就必须直接拒绝，
// 结果与提交的值无关。
func TestFieldGuardRejectsSubmittedHiddenFieldsWhateverTheValuePostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		restricted := fieldpolicy.With(ctx, fieldpolicy.New([]string{"system:user.realName:hidden"}), "system:user")
		route := fieldpolicy.Catalog.Routes["POST /admin/user/update"]
		for _, guess := range []string{"删除回归用户", "wrong guess"} {
			_, err := PrepareFieldParams(restricted, route, map[string]any{"id": fmt.Sprint(f.User), "realName": guess})
			if gerror.Code(err).Code() != consts.CodeNoPermission {
				return fmt.Errorf("hidden field submitted as %q must be denied without comparing, got %v", guess, err)
			}
		}
		// 没提交隐藏字段时照常按库里的值回填，编辑其他字段不受影响。
		restored, err := PrepareFieldParams(restricted, route, map[string]any{"id": fmt.Sprint(f.User), "username": f.Username})
		if err != nil {
			return err
		}
		if restored["realName"] != "删除回归用户" {
			return fmt.Errorf("omitted hidden field must still be restored, got %v", restored["realName"])
		}
		return nil
	})
}

// 多条记录时受限字段没有唯一的值可回填；未提交就放行会让 DTO 绑定成零值或默认值，必须直接拒绝。
func TestFieldGuardRejectsOmittedRestrictedFieldForSeveralRecordsPostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		restricted := fieldpolicy.With(ctx, fieldpolicy.New([]string{"system:user.status:readonly"}), "system:user")
		route := fieldpolicy.Catalog.Routes["POST /admin/user/status"]
		_, err := PrepareFieldParams(restricted, route, map[string]any{"ids": []any{fmt.Sprint(f.User), fmt.Sprint(f.Actor)}})
		if gerror.Code(err).Code() != consts.CodeNoPermission {
			return fmt.Errorf("omitted read-only status for several records must be denied, got %v", err)
		}
		restored, err := PrepareFieldParams(restricted, route, map[string]any{"ids": []any{fmt.Sprint(f.User)}})
		if err != nil {
			return err
		}
		if fmt.Sprint(restored["status"]) != "1" {
			return fmt.Errorf("a single record keeps its stored status, got %v", restored["status"])
		}
		return nil
	})
}

// /admin/role/status、/admin/role/permissions/update 走请求事务：守卫若对角色行加锁，锁会一直持有到服务里再取
// 租户级授权锁之后；编辑账号、添加成员是先取授权锁再锁同一角色行，两条路径交叉就会死锁。守卫只做只读比对，
// 不能持有记录行锁。
func TestFieldGuardDoesNotHoldRecordRowLocksPostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		super, err := dao.AdminRole.Ctx(ctx).TX(tx).Where(do.AdminRole{TenantId: consts.DefaultTenantId, Code: consts.RoleCodePlatformSuperAdmin}).Fields("id", "status").One()
		if err != nil {
			return err
		}
		restricted := fieldpolicy.With(ctx, fieldpolicy.New([]string{"system:role.status:readonly"}), "system:role")
		route := fieldpolicy.Catalog.Routes["POST /admin/role/status"]
		if _, err := PrepareFieldParams(restricted, route, map[string]any{"ids": []any{super["id"].String()}, "status": super["status"].Int()}); err != nil {
			return err
		}
		// 另一个连接立即尝试锁同一角色行：守卫没有持锁时应当马上拿到。
		probe := errors.New("probe rollback")
		lockErr := g.DB().Transaction(context.Background(), func(probeCtx context.Context, probeTx gdb.TX) error {
			if err := tenancy.SetTenantScopeTx(probeCtx, probeTx, consts.DefaultTenantId); err != nil {
				return err
			}
			if _, err := probeTx.Exec("SELECT id FROM admin_role WHERE id = $1 FOR UPDATE NOWAIT", super["id"].Int64()); err != nil {
				return err
			}
			return probe
		})
		if !errors.Is(lockErr, probe) {
			return fmt.Errorf("the field guard must not keep the role row locked: %v", lockErr)
		}
		return nil
	})
}

// 排空接口的 draining 对应管理员要求排空（drain_requested），不再对应状态：Agent 自己停机排空时状态也是
// “排空中”，按状态比对会把只读用户提交的 draining:true 当成没改而放行，让他替管理员发起排空。
func TestFieldGuardComparesDrainingWithTheAdminDrainRequestPostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		node := f.Actor + 1000
		if _, err := tx.ExecContext(ctx, `INSERT INTO agent_node (id,tenant_id,runtime_environment_id,machine_id,agent_type,agent_id,token_id,secret_hash,status,drain_requested)
			VALUES ($1,'default',$1,'guard-machine','task',$2,$3,$4,'draining',false)`, node, fmt.Sprintf("guard-agent-%d", node), fmt.Sprintf("tok%d", node), fmt.Sprintf("%064d", 0)); err != nil {
			return err
		}
		restricted := fieldpolicy.With(ctx, fieldpolicy.New([]string{"agent-manager:node.draining:readonly"}), "agent-manager:node")
		route := fieldpolicy.Catalog.Routes["POST /admin/agent-manager/nodes/drain"]
		if _, err := PrepareFieldParams(restricted, route, map[string]any{"id": fmt.Sprint(node), "draining": true}); gerror.Code(err).Code() != consts.CodeNoPermission {
			return fmt.Errorf("a read-only user must not request a drain for an Agent draining on its own, got %v", err)
		}
		if _, err := PrepareFieldParams(restricted, route, map[string]any{"id": fmt.Sprint(node), "draining": false}); err != nil {
			return fmt.Errorf("resubmitting the stored drain request must pass: %w", err)
		}
		return nil
	})
}
