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
	SkipReason    string `json:"skipReason,omitempty"`
	Calls         int    `json:"calls"`
	MaxStatements int    `json:"maxStatements"`
	LastCode      int    `json:"lastCode"`
	LastMessage   string `json:"lastMessage,omitempty"`
}

type report struct {
	Ops   []opSummary  `json:"ops"`
	Calls []callResult `json:"calls"`
}

// report 统计全部调用。只有接口自身的正向用例能证明接口已调通。
func (s *sweep) report(ops []*operation) report {
	byOp := map[string]*opSummary{}
	for _, op := range ops {
		byOp[op.key()] = &opSummary{Op: op.key(), Summary: op.Summary, SkipReason: notCalled[op.key()]}
	}
	for _, r := range s.results {
		sum := byOp[r.Op]
		if sum == nil {
			continue
		}
		sum.Calls++
		sum.MaxStatements = max(sum.MaxStatements, r.Statements)
		if r.WantError != nil {
			continue
		}
		switch r.Variant {
		case variantRequired, variantFull, variantUpdate, variantCreate, variantRoundTrip:
			sum.OK = sum.OK || r.OK
			if !r.OK {
				sum.LastCode, sum.LastMessage = r.Code, r.Message
			}
		}
	}
	rep := report{Calls: s.results}
	for _, op := range ops {
		rep.Ops = append(rep.Ops, *byOp[op.key()])
	}
	return rep
}

// 预期拒绝只适用于单次反例，不能让整个接口免于成功验证。
type failureExpectation struct {
	Status int
	Code   int
	Reason string
}

func (c callResult) matchesFailure() bool {
	w := c.WantError
	return w != nil && !c.OK && c.Status >= 400 && c.Status < 500 && c.Status == w.Status && c.Code != 0 && c.Code == w.Code && c.Reason != "" && c.Reason == w.Reason
}

func (r report) unexpected() []string {
	var out []string
	for _, c := range r.Calls {
		switch {
		case c.Status == 0 || c.Status >= http.StatusInternalServerError:
			out = append(out, fmt.Sprintf("%s（%s）请求失败 HTTP %d code=%d reason=%s", c.Op, c.Variant, c.Status, c.Code, c.Reason))
		case c.WantError != nil && !c.matchesFailure():
			out = append(out, fmt.Sprintf("%s 预期拒绝 %+v，实际 HTTP %d code=%d reason=%s", c.Op, *c.WantError, c.Status, c.Code, c.Reason))
		}
	}
	for _, op := range r.Ops {
		switch {
		case op.SkipReason != "" && op.Calls != 0:
			out = append(out, op.Op+" 禁止调用却产生了请求")
		case op.SkipReason == "" && !op.OK:
			out = append(out, fmt.Sprintf("%s（%s）独立用例未调通：code=%d %s", op.Op, op.Summary, op.LastCode, op.LastMessage))
		}
	}
	return out
}

func writeReport(t *testing.T, rep report) {
	t.Helper()
	passed, skipped, rejected := 0, 0, 0
	for _, op := range rep.Ops {
		if op.SkipReason != "" && op.Calls == 0 {
			skipped++
		} else if op.OK {
			passed++
		}
	}
	for _, c := range rep.Calls {
		if c.matchesFailure() {
			rejected++
		}
	}
	t.Logf("接口 %d 个：调通 %d，主动跳过 %d，未调通 %d；调用 %d 次，预期拒绝 %d 次，异常 %d 项", len(rep.Ops), passed, skipped, len(rep.Ops)-passed-skipped, len(rep.Calls), rejected, len(rep.unexpected()))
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
	if err = os.WriteFile(filepath.Join(dir, "apisweep.json"), raw, 0o600); err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(filepath.Join(dir, "apisweep.md"), []byte(markdown(rep)), 0o600); err != nil {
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
	b.WriteString("\n## 主动跳过\n\n| 接口 | 原因 |\n| --- | --- |\n")
	for _, op := range rep.Ops {
		if op.SkipReason != "" && op.Calls == 0 {
			fmt.Fprintf(&b, "| %s | %s |\n", op.Op, escape(op.SkipReason))
		}
	}
	b.WriteString("\n## 预期拒绝\n\n| 接口 | HTTP | 业务码 | 原因编码 |\n| --- | --- | --- | --- |\n")
	for _, c := range rep.Calls {
		if c.matchesFailure() {
			fmt.Fprintf(&b, "| %s | %d | %d | %s |\n", c.Op, c.Status, c.Code, c.Reason)
		}
	}
	b.WriteString("\n## 异常\n\n")
	for _, failure := range rep.unexpected() {
		fmt.Fprintf(&b, "- %s\n", escape(failure))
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
