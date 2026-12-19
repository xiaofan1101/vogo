package main

import (
	"context"
	"net"
	"strings"
	"testing"
)

func TestSQLPerfTargetCheckWithoutDocker(t *testing.T) {
	t.Setenv("PATH", t.TempDir())
	opt := options{dsnBase: "postgres://postgres@127.0.0.1:15433", container: "no-such-container"}
	for _, command := range []string{"callsites", "report"} {
		if err := checkTarget(t.Context(), opt, command); err != nil {
			t.Errorf("offline %s should work without Docker: %v", command, err)
		}
	}
	for _, command := range []string{"prepare", "check", "bench", "scenario", "tenants"} {
		if err := checkTarget(t.Context(), opt, command); err == nil {
			t.Errorf("%s must refuse to access an unverified database", command)
		}
	}
}

// 没有装数记录或版本对不上的大库不能拿来测现在的代码；版本对上了才放行。
func TestCheckDatasetMarkOnlyAcceptsTheCurrentVersion(t *testing.T) {
	if err := checkDatasetMark(nil, "v2"); err == nil || !strings.Contains(err.Error(), "prepare") {
		t.Errorf("a big DB without a dataset mark must be refused with a hint to run prepare, got %v", err)
	}
	if err := checkDatasetMark(&datasetMark{N: 10_000_000, Version: "v1"}, "v2"); err == nil || !strings.Contains(err.Error(), "-remark") {
		t.Errorf("a stale big DB must be refused with how to fix it, got %v", err)
	}
	if err := checkDatasetMark(&datasetMark{N: 10_000_000, Version: "v2"}, "v2"); err != nil {
		t.Errorf("a current big DB must pass, got %v", err)
	}
}

// 2026-12-16 维护人定：check、bench、scenario 单跑时也先核对大库，核对不过就停下，别的什么都不做（不读采集结果、不重启数据库、
// 不复制大库）。这里让数据库地址连不上，三个子命令都要停在开工前的核对上。
func TestBigDBCommandsCheckTheBigDBBeforeAnythingElse(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	closed := listener.Addr().String()
	if err := listener.Close(); err != nil {
		t.Fatal(err)
	}
	opt := options{dsnBase: "postgres://postgres@" + closed, container: "sqlperf-test-no-such-container", out: t.TempDir(),
		profile: "profile.yaml", sqlDir: "../../../manifest/sql"}
	for command := range bigDBCommands {
		err := run(context.Background(), opt, command, nil)
		if err == nil || !strings.HasPrefix(err.Error(), bigDBCheckFailed) {
			t.Errorf("%s must stop at the big DB check first, got %v", command, err)
		}
	}
}
