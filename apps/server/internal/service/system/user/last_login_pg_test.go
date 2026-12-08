package user

import (
	"context"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"

	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/model"
	"vogo/internal/model/do"
	systemauth "vogo/internal/service/system/auth"
	systemcredential "vogo/internal/service/system/credential"
	"vogo/internal/testutil/bizfixture"
	"vogo/internal/testutil/pgtest"
	"vogo/utility/snowflake"
)

// 登录成功记录最近登录时间，供用户列表展示；不改动账号的修改时间。
func TestSuccessfulLoginRecordsLastLoginTimePostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		name := fmt.Sprintf("login_time_%d", snowflake.GenID())
		password := "LoginTime-9274!"
		if err := User().Edit(ctx, &model.UserEditInput{Username: name, Password: password, RealName: "登录时间", Status: 1, RoleIds: []int64{f.Role}}); err != nil {
			return err
		}
		var before struct {
			Id        int64     `json:"id"`
			UpdatedAt time.Time `json:"updated_at"`
		}
		if err := dao.AdminUser.Ctx(ctx).TX(tx).Where(do.AdminUser{TenantId: consts.DefaultTenantId, Username: name}).Fields("id,updated_at").Scan(&before); err != nil {
			return err
		}
		if _, err := systemauth.Auth().Login(ctx, model.LoginInput{Username: name, Password: password, TenantID: consts.DefaultTenantId}); err != nil {
			return err
		}
		out, err := User().List(ctx, &model.UserListInput{Page: 1, PageSize: 20, Username: name})
		if err != nil {
			return err
		}
		if len(out.Items) != 1 || out.Items[0].LastLoginAt == nil || time.Since(out.Items[0].LastLoginAt.Time) > time.Minute {
			return fmt.Errorf("a successful login must be shown as the last login, got %+v", out.Items)
		}
		updatedAt, err := dao.AdminUser.Ctx(ctx).TX(tx).Where(do.AdminUser{Id: before.Id}).Fields("updated_at").Value()
		if err != nil || !updatedAt.Time().Equal(before.UpdatedAt) {
			return fmt.Errorf("signing in must not count as modifying the account, %v -> %v (%v)", before.UpdatedAt, updatedAt, err)
		}
		return nil
	})
}

// 本地密码登录按“账号 + IP”限流：同一 IP 对同一账号尝试过多后直接拒绝，不再查库和校验密码；
// 其他 IP 上的账号主人不受影响，匿名请求锁不住别人的账号。
func TestLocalPasswordLoginIsRateLimitedPerAccountAndIPPostgres(t *testing.T) {
	if os.Getenv(pgtest.RunDBTestsEnv) != "1" {
		t.Skip("requires PostgreSQL and Redis integration services")
	}
	username := fmt.Sprintf("rate_probe_%d", snowflake.GenID())
	t.Cleanup(func() {
		if _, err := g.DB().Exec(context.Background(), "DELETE FROM shared.sys_login_log WHERE tenant_id=$1 AND username=$2", consts.DefaultTenantId, username); err != nil {
			t.Errorf("cleanup login logs: %v", err)
		}
	})
	login := func(ctx context.Context) error {
		_, err := systemauth.Auth().Login(ctx, model.LoginInput{Username: username, Password: "wrong", TenantID: consts.DefaultTenantId})
		return err
	}
	attacker := bizfixture.LoginContextFromIP(consts.DefaultTenantId)
	for attempt := 1; attempt <= systemcredential.LocalLoginAccountLimit; attempt++ {
		// 达到失败锁定阈值后返回“登录失败次数过多”，同样计入限流。
		if err := login(attacker); err == nil || strings.Contains(err.Error(), "过于频繁") {
			t.Fatalf("attempt %d must be rejected without throttling, got %v", attempt, err)
		}
	}
	if err := login(attacker); err == nil || !strings.Contains(err.Error(), "过于频繁") {
		t.Fatalf("attempts beyond the limit from the same IP must be throttled, got %v", err)
	}
	if err := login(bizfixture.LoginContextFromIP(consts.DefaultTenantId)); err == nil || !strings.Contains(err.Error(), "用户名或密码错误") {
		t.Fatalf("another IP must not be throttled by someone else's attempts, got %v", err)
	}
}
