package cmd

import (
	"context"
	"fmt"
	"io"
	"os"
	"strings"
	"time"

	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gcmd"

	"vogo/internal/library/envelope"
	"vogo/internal/library/safelog"
	"vogo/internal/service/encryption"
	"vogo/utility/runmode"
)

// NewEncryptionCommand 使用单独的只读入口，不经过 run、节点租约或后台 worker。
func NewEncryptionCommand() (*gcmd.Command, error) {
	group := &gcmd.Command{Name: "encryption", Usage: "encryption check", Brief: "加密主密钥诊断"}
	err := group.AddCommand(&gcmd.Command{Name: "check", Usage: "encryption check", Brief: "只读检查本机主密钥和在线节点",
		FuncWithValue: func(ctx context.Context, _ *gcmd.Parser) (any, error) {
			if _, err := runmode.Apply(ctx, g.Cfg()); err != nil {
				fmt.Fprintln(os.Stderr, "config_unreadable")
				return 3, nil
			}
			return checkEncryption(ctx, os.Stdout, os.Stderr), nil
		}})
	return group, err
}

func checkEncryption(ctx context.Context, out, diagnostic io.Writer) (code int) {
	defer logTo(diagnostic)()
	// GoFrame 无数据库配置时可能抛出异常，禁止把含连接参数的堆栈交给命令行。
	defer func() {
		if recover() != nil {
			fmt.Fprintln(diagnostic, "config_unreadable")
			code = 3
		}
	}()
	ctx, cancel := context.WithTimeout(ctx, 2*envelope.ProbeTimeout)
	defer cancel()
	result, err := encryption.Diagnose(ctx)
	if err != nil {
		fmt.Fprintln(diagnostic, "config_unreadable", safelog.DiagnosticError(err))
		return 3
	}
	p := result.Local
	fmt.Fprintf(out, "local mode=%q ref=%q status=%s\n", result.Mode, p.Ref, p.Status)
	for _, step := range envelope.ProbeChecks() {
		fmt.Fprintf(out, "check=%s status=%s", step, p.CheckStatus(step))
		if p.Check == step {
			fmt.Fprintf(out, " reason=%s", p.Reason)
		}
		fmt.Fprintln(out)
	}
	fps, err := envelope.LocalKeyFingerprints(ctx)
	if err != nil {
		fmt.Fprintln(diagnostic, safelog.DiagnosticError(err))
	}
	fmt.Fprintf(out, "directory=%q fingerprints=%s\n", envelope.LocalKeyDir(), strings.Join(fps, ","))
	for _, n := range result.Nodes {
		at := "-"
		if !n.At.IsZero() {
			at = n.At.UTC().Format(time.RFC3339)
		}
		fmt.Fprintf(out, "node=%q time=%s status=%s check=%s reason=%s\n", n.Name, at, n.Status, n.Check, n.Reason)
		if n.Status != envelope.ProbeOK && n.Status != envelope.ProbeUnconfigured {
			code = 2
		}
	}
	if p.Status == envelope.ProbeFail {
		return 1
	}
	return code
}

// logTo 让诊断期间的日志（含脱敏后的故障原因）只写到诊断输出。标准输出留给检查结果，供脚本按行解析。
// 返回的函数恢复原来的输出位置。
func logTo(diagnostic io.Writer) (restore func()) {
	logger := g.Log()
	writer, stdout := logger.GetWriter(), logger.GetConfig().StdoutPrint
	logger.SetWriter(diagnostic)
	logger.SetStdoutPrint(false)
	return func() {
		logger.SetWriter(writer)
		logger.SetStdoutPrint(stdout)
	}
}
