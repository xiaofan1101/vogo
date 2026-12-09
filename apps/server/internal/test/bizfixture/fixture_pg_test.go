package bizfixture

import (
	"context"
	"runtime"
	"testing"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"

	"vogo/internal/test/pgtest"
)

// goexitTB 模拟测试在夹具回调里调用 t.Fatal：像 testing.T 一样用 runtime.Goexit 结束当前协程，
// 只记下「测试已停止」，不让外层测试失败。
type goexitTB struct {
	testing.TB
	stopped bool
}

func (f *goexitTB) Helper() {}

func (f *goexitTB) Fatal(...any) {
	f.stopped = true
	runtime.Goexit()
}

func (f *goexitTB) Fatalf(string, ...any) {
	f.stopped = true
	runtime.Goexit()
}

// 测试在夹具回调里 t.Fatal 退出时，夹具建的账号、角色和测试自己写的数据都要回滚，不能留在库里：
// 留下的半截数据会让之后在同一个库上跑的测试领到别人的记录而莫名失败。
func TestFixtureRollsBackWhenTheTestStopsWithFatalPostgres(t *testing.T) {
	pgtest.RequireDB(t)
	stopping := &goexitTB{TB: t}
	var fixture Fixture
	var dept int64
	done := make(chan struct{})
	go func() {
		defer close(done)
		With(stopping, func(ctx context.Context, tx gdb.TX, f Fixture) error {
			fixture = f
			parent, _, err := InsertDeptTree(ctx, tx)
			if err != nil {
				return err
			}
			dept = parent
			stopping.Fatalf("stop the test inside the fixture")
			return nil
		})
	}()
	<-done

	if !stopping.stopped || fixture.Actor == 0 || dept == 0 {
		t.Fatalf("the test must have stopped inside the fixture, stopped=%v actor=%d dept=%d", stopping.stopped, fixture.Actor, dept)
	}
	for _, check := range []struct {
		name, query string
		id          int64
	}{
		{"fixture actor", "SELECT count(*) FROM shared.admin_user WHERE id=$1", fixture.Actor},
		{"fixture role", "SELECT count(*) FROM shared.admin_role WHERE id=$1", fixture.Role},
		{"department written by the test", "SELECT count(*) FROM shared.admin_dept WHERE id=$1", dept},
	} {
		count, err := g.DB().GetValue(context.Background(), check.query, check.id)
		if err != nil {
			t.Fatal(err)
		}
		if count.Int() != 0 {
			t.Errorf("the %s must be rolled back when the test stops with t.Fatal, found %d rows", check.name, count.Int())
		}
	}
}
