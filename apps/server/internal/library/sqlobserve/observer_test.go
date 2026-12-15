package sqlobserve

import (
	"context"
	"runtime"
	"testing"
)

// 采集记录器按调用栈判断语句是谁发的：从里往外第一个本项目的函数在测试文件里，就当成测试语句。接口巡检另挂了一个数语句的
// 观察者，以前它包着记录器，记录器的调用栈里多了巡检测试文件里的函数，巡检发出的业务语句全被当成测试语句、没进性能测试。
// 几个观察者都要由 Notify 直接调用；卸下的观察者不再收到语句。
func TestEveryObserverIsCalledDirectlyByNotify(t *testing.T) {
	callers := map[string]string{}
	record := func(name string) Observer {
		return func(context.Context, string, []any) {
			pc, _, _, _ := runtime.Caller(1)
			callers[name] = runtime.FuncForPC(pc).Name()
		}
	}
	removeCounter := Add(record("counter"))
	removeRecorder := Add(record("recorder"))
	t.Cleanup(removeRecorder)

	Notify(context.Background(), "SELECT 1", nil)

	for _, name := range []string{"counter", "recorder"} {
		if got, want := callers[name], "vogo/internal/library/sqlobserve.Notify"; got != want {
			t.Errorf("%s 的调用方是 %q，要是 %q", name, got, want)
		}
	}
	removeCounter()
	delete(callers, "counter")
	Notify(context.Background(), "SELECT 1", nil)
	if _, called := callers["counter"]; called {
		t.Error("卸下的观察者还收到了语句")
	}
}
