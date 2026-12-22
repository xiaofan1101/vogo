package member

import (
	"context"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"vogo/internal/consts"
	"vogo/internal/library/bizctx"
	"vogo/internal/model"
	systemcredential "vogo/internal/service/system/credential"
	"vogo/internal/test/pgtest"
	"vogo/utility/snowflake"
)

// 修复前会员门户密码登录不领密码名额，bcrypt 又在数据库事务里执行：匿名请求并发越多，占用的 CPU 和数据库连接越多。
// 现在登录与注册、改密共用会员门户的密码名额，名额占满时在开事务之前拒绝。
func TestPortalLoginWaitsForAPasswordSlotPostgres(t *testing.T) {
	if os.Getenv(pgtest.RunDBTestsEnv) != "1" {
		t.Skip("requires PostgreSQL and Redis integration services")
	}
	id := snowflake.GenID()
	ctx := bizctx.WithValues(context.Background(), bizctx.Values{ClientIP: fmt.Sprintf("198.18.%d.%d", id%250, id/250%250)})
	releaseAll := exhaustPasswordSlots(t, systemcredential.AcquireMemberPortalPasswordSlot)
	short, cancel := context.WithTimeout(ctx, 500*time.Millisecond)
	defer cancel()
	_, err := NewMemberService().PortalLogin(short, &model.MemberPortalLoginInput{TenantId: consts.DefaultTenantId, Username: fmt.Sprintf("slot_login_%d", id), Password: "wrong"})
	releaseAll()
	if err == nil || !strings.Contains(err.Error(), "请求较多") {
		t.Fatalf("a portal password login must wait for a member password slot, got %v", err)
	}
}

// 修复前会员认证的 IP 计数用原始地址：IPv6 用户在自己的 /64 里每次换一个地址，单 IP 限制就失效。
// 现在与后台登录、会员注册一样，同一 /64 内的地址算作一个来源。
func TestPortalLoginIPLimitCountsAnIPv6SubnetAsOneSourcePostgres(t *testing.T) {
	if os.Getenv(pgtest.RunDBTestsEnv) != "1" {
		t.Skip("requires PostgreSQL and Redis integration services")
	}
	// 这里只验证限流；同一 IP 失败多次后要求的图形验证码由 portal_login_captcha_pg_test 覆盖。
	skipPortalLoginCaptcha(t)
	id := snowflake.GenID()
	subnet := fmt.Sprintf("2001:db8:%x:%x", id%0xffff, id/0xffff%0xffff)
	attempt := func(n int) error {
		ctx := bizctx.WithValues(context.Background(), bizctx.Values{ClientIP: fmt.Sprintf("%s::%x", subnet, n+1)})
		_, err := NewMemberService().PortalLogin(ctx, &model.MemberPortalLoginInput{TenantId: consts.DefaultTenantId, Username: fmt.Sprintf("subnet_%d_%d", id, n), Password: "wrong"})
		return err
	}
	for n := 0; n < portalLoginIPLimit; n++ {
		if err := attempt(n); err == nil || !strings.Contains(err.Error(), "账号或密码错误") {
			t.Fatalf("attempt %d within the IP limit must fail as a wrong password, got %v", n+1, err)
		}
	}
	if err := attempt(portalLoginIPLimit); err == nil || !hasErrorKey(err, "member_auth.auth_rate_limited") {
		t.Fatalf("a new address in the same /64 must share the exhausted IP limit, got %v", err)
	}
}

// 会员认证按来源计数的地方都要经过 memberAuthIPRate（按 clientip.Bucket 合并 IPv6 /64），不能把原始地址直接交给 memberAuthRate。
func TestMemberAuthRateNeverCountsARawClientIP(t *testing.T) {
	files, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatal(err)
	}
	fset := token.NewFileSet()
	for _, name := range files {
		if strings.HasSuffix(name, "_test.go") {
			continue
		}
		file, err := parser.ParseFile(fset, name, nil, 0)
		if err != nil {
			t.Fatal(err)
		}
		ast.Inspect(file, func(node ast.Node) bool {
			if decl, ok := node.(*ast.FuncDecl); ok && decl.Name.Name == "memberAuthIPRate" {
				return false
			}
			call, ok := node.(*ast.CallExpr)
			if !ok {
				return true
			}
			if ident, ok := call.Fun.(*ast.Ident); !ok || ident.Name != "memberAuthRate" {
				return true
			}
			ast.Inspect(call, func(arg ast.Node) bool {
				if selector, ok := arg.(*ast.SelectorExpr); ok && selector.Sel.Name == "ClientIP" {
					t.Errorf("%s: memberAuthRate counts a client IP directly; use memberAuthIPRate", fset.Position(call.Pos()))
				}
				return true
			})
			return true
		})
	}
}
