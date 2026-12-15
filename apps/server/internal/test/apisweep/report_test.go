package apisweep

import (
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
)

// OutDirEnv 指定报告写到哪个目录；不设时只在测试输出里打印汇总。
const OutDirEnv = "VOGO_APISWEEP_OUT"

// statementsWarn 是一次请求发出的语句数的提醒线：超过它多半是循环里一条条查（N+1）。
const statementsWarn = 50

type opSummary struct {
	Op            string `json:"op"`
	Summary       string `json:"summary"`
	OK            bool   `json:"ok"`
	Expected      string `json:"expected,omitempty"`
	Calls         int    `json:"calls"`
	MaxStatements int    `json:"maxStatements"`
	LastCode      int    `json:"lastCode"`
	LastMessage   string `json:"lastMessage,omitempty"`
}

type report struct {
	Ops   []opSummary  `json:"ops"`
	Calls []callResult `json:"calls"`
}

// report 按接口汇总：有一次调用成功就算通过。
func (s *sweep) report(ops []*operation) report {
	byOp := map[string]*opSummary{}
	for _, op := range ops {
		expected := expectedFailures[op.key()]
		if reason, skip := notCalled[op.key()]; skip {
			expected = "巡检不调用：" + reason
		}
		byOp[op.key()] = &opSummary{Op: op.key(), Summary: op.Summary, Expected: expected}
	}
	for _, r := range s.results {
		sum := byOp[r.Op]
		if sum == nil {
			continue
		}
		sum.Calls++
		sum.OK = sum.OK || r.OK
		sum.MaxStatements = max(sum.MaxStatements, r.Statements)
		if !r.OK {
			sum.LastCode, sum.LastMessage = r.Code, r.Message
		}
	}
	rep := report{Calls: s.results}
	for _, op := range ops {
		rep.Ops = append(rep.Ops, *byOp[op.key()])
	}
	return rep
}

// unexpected 列出服务端报错（HTTP 5xx）的调用、没有一次调用成功也没写明原因的接口，以及写了原因但其实已经能调通的接口。
func (r report) unexpected() []string {
	var out []string
	for _, c := range r.Calls {
		if c.Status >= http.StatusInternalServerError {
			out = append(out, fmt.Sprintf("%s（%s，%s）服务端报错 HTTP %d：code=%d %s", c.Op, c.Summary, c.Variant, c.Status, c.Code, c.Message))
		}
	}
	for _, op := range r.Ops {
		switch {
		case !op.OK && op.Expected == "":
			out = append(out, fmt.Sprintf("%s（%s）没有一次调用成功：code=%d %s", op.Op, op.Summary, op.LastCode, op.LastMessage))
		case op.OK && op.Expected != "":
			out = append(out, fmt.Sprintf("%s 已经能调通，从 expectedFailures 里删掉", op.Op))
		}
	}
	return out
}

func writeReport(t *testing.T, rep report) {
	t.Helper()
	passed, expected := 0, 0
	for _, op := range rep.Ops {
		if op.OK {
			passed++
		} else if op.Expected != "" {
			expected++
		}
	}
	t.Logf("接口 %d 个：调通 %d，写明原因调不通 %d，其余 %d；共调用 %d 次", len(rep.Ops), passed, expected,
		len(rep.Ops)-passed-expected, len(rep.Calls))
	dir := strings.TrimSpace(os.Getenv(OutDirEnv))
	if dir == "" {
		return
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	raw, err := json.MarshalIndent(rep, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(filepath.Join(dir, "apisweep.json"), raw, 0o644); err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(filepath.Join(dir, "apisweep.md"), []byte(markdown(rep)), 0o644); err != nil {
		t.Fatal(err)
	}
}

func markdown(rep report) string {
	var b strings.Builder
	b.WriteString("# 接口巡检\n\n## 服务端报错的调用\n\n| 接口 | 填法 | HTTP | 错误 |\n| --- | --- | --- | --- |\n")
	for _, c := range rep.Calls {
		if c.Status >= http.StatusInternalServerError {
			fmt.Fprintf(&b, "| `%s` | %s | %d | %d %s |\n", c.Op, c.Variant, c.Status, c.Code, escape(c.Message))
		}
	}
	b.WriteString("\n## 没调通的接口\n\n| 接口 | 说明 | 最后一次的错误 | 原因 |\n| --- | --- | --- | --- |\n")
	for _, op := range rep.Ops {
		if !op.OK {
			fmt.Fprintf(&b, "| `%s` | %s | %d %s | %s |\n", op.Op, op.Summary, op.LastCode, escape(op.LastMessage), op.Expected)
		}
	}
	calls := append([]callResult(nil), rep.Calls...)
	sort.Slice(calls, func(i, j int) bool { return calls[i].Statements > calls[j].Statements })
	fmt.Fprintf(&b, "\n## 一次请求发出的语句最多的调用（超过 %d 条多半是循环里逐条查）\n\n| 接口 | 填法 | 语句数 | 耗时 ms |\n| --- | --- | --- | --- |\n", statementsWarn)
	for i, c := range calls {
		if i >= 40 || c.Statements == 0 {
			break
		}
		fmt.Fprintf(&b, "| `%s` | %s | %d | %.1f |\n", c.Op, c.Variant, c.Statements, c.Millis)
	}
	return b.String()
}

func escape(s string) string {
	return strings.NewReplacer("|", "\\|", "\n", " ").Replace(s)
}
