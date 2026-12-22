package logforward

import (
	"compress/gzip"
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/gogf/gf/v2/encoding/gjson"
	"github.com/gogf/gf/v2/os/gtime"

	"vogo/internal/consts"
	forward "vogo/internal/library/logforward"
	"vogo/internal/model/entity"
)

func logLine(at time.Time, content string) string {
	return fmt.Sprintf(`{"Time":%q,"Level":"INFO","Content":%q}`, at.Format("2006-01-02T15:04:05.000Z07:00"), content)
}

// 服务运行日志平时从内存直接发；目标出错后丢掉内存队列，改从日志文件（含压缩备份）按「已发到的时间点」补发，
// 追上后切回内存。时间点之前和已经发过的那一行不重发。
func TestRuntimeLogsFallBackToFilesWhenTheTargetFails(t *testing.T) {
	receiver := &sink{}
	server := httptest.NewServer(http.HandlerFunc(receiver.handler))
	t.Cleanup(server.Close)
	saveError, saveSuccess := saveTargetError, saveTargetSuccess
	var successes int
	saveTargetError = func(context.Context, entity.LogForwardTarget, error) {}
	saveTargetSuccess = func(context.Context, entity.LogForwardTarget) { successes++ }
	t.Cleanup(func() { saveTargetError, saveTargetSuccess = saveError, saveSuccess })
	dir := t.TempDir()
	base := time.Now().Add(-time.Hour).Truncate(time.Millisecond)
	// 改名并压缩过的备份：一行在时间点之前，一行之后。
	gzPath := filepath.Join(dir, "2026-12-06.20261206100000123.log.gz")
	gzFile, _ := os.Create(gzPath)
	gz := gzip.NewWriter(gzFile)
	_, _ = fmt.Fprintln(gz, logLine(base, "before checkpoint"))
	_, _ = fmt.Fprintln(gz, logLine(base.Add(2*time.Second), "archived after checkpoint"))
	_ = gz.Close()
	_ = gzFile.Close()
	_ = os.Chtimes(gzPath, base.Add(3*time.Second), base.Add(3*time.Second))
	current := filepath.Join(dir, "2026-12-06.log")
	_ = os.WriteFile(current, []byte(logLine(base.Add(5*time.Second), "current file")+"\n"), 0o600)

	target := entity.LogForwardTarget{Id: 7, TenantId: consts.DefaultTenantId, Kind: "http", Enabled: true, Revision: 1,
		LogTypes: gjson.New([]string{"runtime"}), Settings: gjson.New(forward.Settings{URL: server.URL}), UpdatedAt: gtime.Now()}
	state := &runtimeTargetState{target: target}
	r := &runtimeForwarder{targets: map[int64]*runtimeTargetState{7: state}, backoff: map[int64]backoffState{}, senders: map[int64]cachedSender{}, node: "node-a", logDir: dir}
	ctx := context.Background()

	r.enqueue(runtimeLine{at: time.Now(), data: []byte(logLine(time.Now(), "from memory"))})
	r.flushTarget(ctx, 7)
	if got := receiver.received(); len(got) != 1 || state.backfill || successes != 1 {
		t.Fatalf("memory mode sent %v (backfill %v, successes saved %d), want the queued line and one success", got, state.backfill, successes)
	}
	r.enqueue(runtimeLine{at: time.Now(), data: []byte(logLine(time.Now(), "again from memory"))})
	r.flushTarget(ctx, 7)
	if successes != 1 {
		t.Fatalf("a second batch within a minute saved the success time again (%d), want it throttled", successes)
	}

	// 目标出错：内存队列丢掉，转为从文件补发；时间点设在压缩备份的第一行。
	receiver.mu.Lock()
	receiver.failed = true
	receiver.mu.Unlock()
	r.enqueue(runtimeLine{at: time.Now(), data: []byte(logLine(time.Now(), "lost from memory"))})
	r.flushTarget(ctx, 7)
	if !state.backfill || len(state.queue) != 0 {
		t.Fatalf("after a failure backfill=%v queue=%d, want file backfill and an empty queue", state.backfill, len(state.queue))
	}
	receiver.mu.Lock()
	receiver.failed = false
	receiver.mu.Unlock()
	// 退避到期（条目还在，表示上次失败了）。
	r.backoff[7] = backoffState{delay: firstBackoff, until: time.Now().Add(-time.Millisecond)}
	firstID := r.runtimeEvent(runtimeLine{at: base, data: []byte(logLine(base, "before checkpoint"))}).ID
	state.checkpoint = runtimePosition{Time: base, ID: firstID}
	state.file = nil
	r.flushTarget(ctx, 7)
	got := receiver.received()
	if successes != 2 {
		t.Fatalf("recovering from a failure saved the success time %d times, want it saved right away", successes)
	}
	if len(got) != 4 || state.backfill {
		t.Fatalf("backfill sent %v (still backfilling %v), want the two lines after the checkpoint and back to memory", got, state.backfill)
	}
}

// 日志行的时间按日志组件的 JSON 格式解析。
func TestLineTimeParsesTheLoggerFormat(t *testing.T) {
	at, ok := lineTime([]byte(`{"Time":"2026-12-06T10:30:00.123+08:00","Content":"x"}`))
	if !ok || at.UnixMilli() != time.Date(2026, 12, 6, 2, 30, 0, 123e6, time.UTC).UnixMilli() {
		t.Fatalf("time = %v %v", at, ok)
	}
	if _, ok := lineTime([]byte(`not json`)); ok {
		t.Fatal("a broken line has no time")
	}
}

// 运行日志的重新发送请求按请求编号只处理一次（第二次选更早的时间也要处理）；所选时间早于已发到的时间点才退回去从文件补发，
// 不跳过还没发出的日志。处理过的请求编号存进进度文件，重启后不会再把旧请求执行一遍。
func TestRuntimeResendRequestsAreHandledOnceAndNeverSkipAhead(t *testing.T) {
	dir := t.TempDir()
	sentUpTo := time.Now().Add(-time.Minute).Truncate(time.Millisecond)
	state := &runtimeTargetState{checkpoint: runtimePosition{Time: sentUpTo, ID: "x"}}
	r := &runtimeForwarder{targets: map[int64]*runtimeTargetState{7: state}, logDir: dir}

	later := runtimeResend{id: 1, from: sentUpTo.Add(30 * time.Second)}
	if r.applyResend(state, later); state.backfill || !state.checkpoint.Time.Equal(sentUpTo) {
		t.Fatalf("a resend after the checkpoint moved it to %v (backfill %v), want it kept", state.checkpoint.Time, state.backfill)
	}
	earlier := runtimeResend{id: 2, from: sentUpTo.Add(-time.Hour)}
	if r.applyResend(state, earlier); !state.backfill || !state.checkpoint.Time.Equal(earlier.from) {
		t.Fatalf("an earlier resend left the checkpoint at %v (backfill %v), want %v from the files", state.checkpoint.Time, state.backfill, earlier.from)
	}
	state.checkpoint, state.backfill = runtimePosition{Time: sentUpTo}, false
	if r.applyResend(state, earlier); state.backfill {
		t.Fatal("the same request was handled twice")
	}

	r.saveStates()
	restarted := &runtimeForwarder{logDir: dir}
	saved := restarted.loadStates()[7]
	if saved.ResendSeen != 2 || !saved.Checkpoint.Time.Equal(sentUpTo) {
		t.Fatalf("saved state = %+v, want the checkpoint and the handled request 2", saved)
	}
	if parsed, ok := parseRuntimeResend(formatRuntimeResend(earlier)); !ok || parsed.id != earlier.id || !parsed.from.Equal(earlier.from) {
		t.Fatalf("resend request round trip = %+v (%v), want %+v", parsed, ok, earlier)
	}
}
