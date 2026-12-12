// Package gotask 是编译进 Task Agent 的 Go 脚本。每个脚本一个文件，在 init 里用 scripts.RegisterGo 登记函数和脚本说明；
// Agent 在自己的进程里调用登记的函数，不加载任何外部代码。
package gotask

import (
	"context"
	"errors"
	"fmt"
	"sort"

	"vogo-task-agent/scripts"
)

func init() {
	minRepeat, maxRepeat := 1.0, 10.0
	scripts.RegisterGo(scripts.Spec{
		Name:           "example_echo",
		Description:    "示例：把收到的参数原样打印出来，用来测试整条执行流程；参数 fail 为 true 时按失败退出",
		TimeoutSeconds: 60,
		Params: []scripts.Param{
			{Name: "message", Type: scripts.ParamString, Required: true, MaxLength: 200, Description: "要打印的文字"},
			{Name: "repeat", Type: scripts.ParamInteger, Min: &minRepeat, Max: &maxRepeat, Description: "重复打印的次数，默认 1"},
			{Name: "password", Type: scripts.ParamString, MaxLength: 200, Description: "演示加密参数：输出里会被遮成 ******"},
			{Name: "fail", Type: scripts.ParamBoolean, Description: "为 true 时按失败退出"},
		},
	}, exampleEcho)
}

func exampleEcho(ctx context.Context, input scripts.GoInput) error {
	if _, err := fmt.Fprintf(input.Stdout, "example_echo shard %d/%d\n", input.ShardIndex, input.ShardTotal); err != nil {
		return err
	}
	repeat, ok := input.Params["repeat"].(int64)
	if !ok {
		repeat = 1
	}
	for range repeat {
		if _, err := fmt.Fprintln(input.Stdout, input.Params["message"]); err != nil {
			return err
		}
	}
	names := make([]string, 0, len(input.Params))
	for name := range input.Params {
		if name != "message" && name != "repeat" {
			names = append(names, name)
		}
	}
	sort.Strings(names)
	for _, name := range names {
		if err := ctx.Err(); err != nil {
			return err
		}
		if _, err := fmt.Fprintf(input.Stdout, "%s=%v\n", name, input.Params[name]); err != nil {
			return err
		}
	}
	if fail, _ := input.Params["fail"].(bool); fail {
		_, _ = fmt.Fprintln(input.Stderr, "example_echo failed on request")
		return errors.New("example_echo failed on request")
	}
	return nil
}
