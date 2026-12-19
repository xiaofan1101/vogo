// Command sqlperf 是 SQL 大数据量性能测试（设计见 docs/vogo/design/2026-12-14-sql-performance-test.md）。
// 一般通过 scripts/vogo/perf/sqlperf.sh 调用。子命令：
//
//	prepare   按档位和版本复用常驻大库，缺库时建库装数
//	callsites 对照源码和覆盖率文件检查数据库调用点，无需数据库
//	check     第一层：把采集到的每种 SQL 在大库上执行一遍，判红黄绿
//	bench     第二层：前台热点语句的耗时分布（冷缓存、热缓存，并发 1、16、64）
//	scenario  第三层：并发、大租户压小租户、保留期清理、导出、维护、清除大租户（最后一步会删掉大租户的分区）
//	tenants   第三层：多租户库（默认量 100、500 个租户）的建租户耗时、占盘、规划时间、跨租户查询
//	report    汇总成 report.md
package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"path/filepath"
	"time"
)

type options struct {
	dsnBase   string
	container string
	image     string
	out       string
	profile   string
	sqlDir    string
}

func main() {
	var opt options
	flag.StringVar(&opt.dsnBase, "dsn-base", "postgres://postgres@127.0.0.1:15433", "性能测试库的地址（不含库名，只能是本机的性能测试专用容器）")
	flag.StringVar(&opt.container, "container", "vogo-postgres-perf", "性能测试库所在的容器，冷缓存测试要重启它")
	flag.StringVar(&opt.image, "image", "postgres:18.7", "清操作系统页缓存时借用的镜像（已在本机）")
	flag.StringVar(&opt.out, "out", "temp/sqlperf", "输出目录")
	flag.StringVar(&opt.profile, "profile", "hack/tools/sqlperf/profile.yaml", "表的类和取值规则")
	flag.StringVar(&opt.sqlDir, "sql-dir", "manifest/sql", "初始化 SQL 所在目录")
	flag.Parse()
	if flag.NArg() == 0 {
		flag.Usage()
		os.Exit(2)
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	if err := checkTarget(ctx, opt, flag.Arg(0)); err != nil {
		fail(err)
	}
	started := time.Now()
	if err := run(ctx, opt, flag.Arg(0), flag.Args()[1:]); err != nil {
		fail(err)
	}
	logf("%s 完成，用时 %s", flag.Arg(0), time.Since(started).Round(time.Second))
}

// bigDBCommands 是在大库（或它的副本）上测的子命令：开工前都核对大库的版本（见 requireCurrentBigDB）。
var bigDBCommands = map[string]bool{"check": true, "bench": true, "scenario": true}

func run(ctx context.Context, opt options, command string, args []string) error {
	if err := os.MkdirAll(opt.out, 0o755); err != nil {
		return err
	}
	if bigDBCommands[command] {
		if err := requireCurrentBigDB(ctx, opt); err != nil {
			return err
		}
	}
	switch command {
	case "prepare":
		return runPrepare(ctx, opt, args)
	case "check":
		return runCheck(ctx, opt, args)
	case "bench":
		return runBench(ctx, opt, args)
	case "scenario":
		return runScenario(ctx, opt, args)
	case "tenants":
		return runTenants(ctx, opt, args)
	case "callsites":
		return runCallsites(opt, args)
	case "report":
		return runReport(opt)
	default:
		return fmt.Errorf("未知子命令 %q", command)
	}
}

func fail(err error) {
	fmt.Fprintln(os.Stderr, "sqlperf:", err)
	os.Exit(1)
}

func logf(format string, args ...any) {
	fmt.Fprintf(os.Stderr, "%s %s\n", time.Now().Format("15:04:05"), fmt.Sprintf(format, args...))
}

func (o options) path(name string) string { return filepath.Join(o.out, name) }
