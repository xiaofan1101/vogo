package logforward

import (
	"bufio"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha1"
	"encoding/hex"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/glog"

	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/library/datadir"
	forward "vogo/internal/library/logforward"
	"vogo/internal/library/safelog"
	"vogo/internal/library/tenancy"
	"vogo/internal/model/do"
	"vogo/internal/model/entity"
)

// 服务运行日志：平时由日志处理函数把每一行放进内存队列，每秒发给平台目标；发不出去或队列超过上限时丢掉内存队列，
// 改从日志文件按「已发到的时间点」补发，追上后切回内存。没有日志目录时（只在测试里出现）无法补发，丢弃的行数显示在页面上。
const (
	// runtimeQueueLimit 是每个目标的内存队列上限。
	runtimeQueueLimit = 10000
	// runtimeRefresh 是各节点重新读取运行日志目标的间隔。
	runtimeRefresh = 5 * time.Second
	// runtimeSuccessInterval 是运行日志把最近成功时间写库的最短间隔；从失败恢复时立即写。
	runtimeSuccessInterval = time.Minute
	// runtimeStateFile 是「已发到的时间点」，放在数据目录的 log-forward/ 下。
	runtimeStateFile = "runtime-state.json"
	// runtimeResendKey 是 Redis 里各目标「从某时间重新发送运行日志」的请求（哈希：目标编号 → 「请求编号:起始 Unix 毫秒」）。
	runtimeResendKey = "vogo:log-forward:runtime-resend"
	// runtimeDroppedKey 是各节点各目标丢弃的运行日志行数（哈希：目标编号|节点 → 行数），页面显示合计。
	runtimeDroppedKey = "vogo:log-forward:runtime-dropped"
	// runtimeDroppedTTL 是丢弃计数的过期时间。
	runtimeDroppedTTL = 30 * 24 * time.Hour
)

type runtimeLine struct {
	at   time.Time
	data []byte
}

type runtimeTargetState struct {
	target     entity.LogForwardTarget
	queue      []runtimeLine
	backfill   bool
	checkpoint runtimePosition
	resendSeen int64
	file       *backfillReader
	// successSaved 是上次把最近成功时间写库的时间；运行日志每秒都发，写库限成每分钟一次。
	successSaved time.Time
}

type runtimePosition struct {
	Time time.Time `json:"time"`
	ID   string    `json:"id"`
}

// runtimeSavedState 是进度文件里一个目标的内容：已发到的时间点和已处理的重新发送请求编号。
type runtimeSavedState struct {
	Checkpoint runtimePosition `json:"checkpoint"`
	ResendSeen int64           `json:"resendSeen"`
}

// runtimeResend 是一个「从某时间重新发送运行日志」的请求；编号按请求先后递增，每个节点每个请求只处理一次。
type runtimeResend struct {
	id   int64
	from time.Time
}

func formatRuntimeResend(request runtimeResend) string {
	return strconv.FormatInt(request.id, 10) + ":" + strconv.FormatInt(request.from.UnixMilli(), 10)
}

func parseRuntimeResend(value string) (runtimeResend, bool) {
	idText, fromText, ok := strings.Cut(value, ":")
	if !ok {
		return runtimeResend{}, false
	}
	id, idErr := strconv.ParseInt(idText, 10, 64)
	from, fromErr := strconv.ParseInt(fromText, 10, 64)
	if idErr != nil || fromErr != nil {
		return runtimeResend{}, false
	}
	return runtimeResend{id: id, from: time.UnixMilli(from)}, true
}

type runtimeForwarder struct {
	mu      sync.Mutex
	targets map[int64]*runtimeTargetState
	loaded  time.Time
	version string
	node    string
	logDir  string
	backoff map[int64]backoffState
	senders map[int64]cachedSender
}

var (
	runtimeEnabled atomic.Bool
	runtimeRunner  = &runtimeForwarder{targets: map[int64]*runtimeTargetState{}, backoff: map[int64]backoffState{}, senders: map[int64]cachedSender{}}
)

// LogHandler 是服务运行日志的默认处理函数：先按 JSON 写文件和标准输出，再把这一行放进外发队列。
func LogHandler(ctx context.Context, in *glog.HandlerInput) {
	glog.HandlerJson(ctx, in)
	if !runtimeEnabled.Load() || skipsForward(ctx) || in.Buffer == nil {
		return
	}
	line := bytes.TrimSpace(in.Buffer.Bytes())
	if len(line) == 0 {
		return
	}
	runtimeRunner.enqueue(runtimeLine{at: in.Time, data: append([]byte(nil), line...)})
}

func (r *runtimeForwarder) enqueue(line runtimeLine) {
	r.mu.Lock()
	defer r.mu.Unlock()
	for id, state := range r.targets {
		if state.backfill {
			continue
		}
		if len(state.queue) >= runtimeQueueLimit {
			r.overflow(id, state)
			continue
		}
		state.queue = append(state.queue, line)
	}
}

// overflow 处理积压超过上限：写文件的部署改从文件补发；不写文件的部署丢掉最早的，记下丢了多少行。调用方持锁。
func (r *runtimeForwarder) overflow(id int64, state *runtimeTargetState) {
	if r.logDir != "" {
		state.queue, state.backfill = nil, true
		return
	}
	dropped := len(state.queue) / 2
	state.queue = append(state.queue[:0], state.queue[dropped:]...)
	go addDropped(context.Background(), id, r.node, dropped)
}

// flushRuntime 在每个节点上每秒执行：刷新目标、处理重新发送请求、按批发出。
func flushRuntime(ctx context.Context) {
	runtimeRunner.flush(ctx)
}

func (r *runtimeForwarder) flush(ctx context.Context) {
	if err := r.refresh(ctx); err != nil {
		return
	}
	r.mu.Lock()
	ids := make([]int64, 0, len(r.targets))
	for id := range r.targets {
		ids = append(ids, id)
	}
	r.mu.Unlock()
	for _, id := range ids {
		r.flushTarget(ctx, id)
	}
}

// refresh 重新读取平台的运行日志目标（每 5 秒或目标变化时），并处理重新发送请求。
func (r *runtimeForwarder) refresh(ctx context.Context) error {
	version, err := g.Redis().Do(ctx, "GET", targetsVersionKey)
	if err != nil {
		return err
	}
	r.mu.Lock()
	stale := version.String() != r.version || time.Since(r.loaded) >= runtimeRefresh
	if r.node == "" {
		r.node, _ = os.Hostname()
		r.logDir = strings.TrimSpace(g.Log().GetPath())
	}
	r.mu.Unlock()
	if stale {
		var rows []entity.LogForwardTarget
		err := tenancy.WithNewTenantContext(ctx, consts.DefaultTenantId, func(ctx context.Context, tx gdb.TX) error {
			return dao.LogForwardTarget.Ctx(ctx).TX(tx).Where(do.LogForwardTarget{TenantId: consts.DefaultTenantId, Enabled: true}).Scan(&rows)
		})
		if err != nil {
			return err
		}
		saved := r.loadStates()
		r.mu.Lock()
		next := map[int64]*runtimeTargetState{}
		for _, row := range rows {
			if !containsString(jsonStrings(row.LogTypes), string(forward.Runtime)) {
				continue
			}
			state, ok := r.targets[row.Id]
			if !ok {
				state = &runtimeTargetState{checkpoint: saved[row.Id].Checkpoint, resendSeen: saved[row.Id].ResendSeen}
				// 有「已发到的时间点」且写日志文件时，先从文件补上停机期间的日志。
				state.backfill = r.logDir != "" && !state.checkpoint.Time.IsZero()
			}
			state.target = row
			next[row.Id] = state
		}
		for id, cached := range r.senders {
			if _, ok := next[id]; !ok {
				_ = cached.sender.Close()
				delete(r.senders, id)
			}
		}
		r.targets, r.version, r.loaded = next, version.String(), time.Now()
		runtimeEnabled.Store(len(next) > 0)
		r.mu.Unlock()
	}
	requests, err := g.Redis().Do(ctx, "HGETALL", runtimeResendKey)
	if err != nil {
		return nil
	}
	values := requests.MapStrStr()
	handled := false
	r.mu.Lock()
	for id, state := range r.targets {
		if request, ok := parseRuntimeResend(values[strconv.FormatInt(id, 10)]); ok && r.applyResend(state, request) {
			handled = true
		}
	}
	r.mu.Unlock()
	if handled {
		r.saveStates()
	}
	return nil
}

// applyResend 处理一个重新发送请求，调用方持锁；请求编号处理过就返回 false。所选时间早于已发到的时间点时，
// 退回到该时间从文件补发；更晚则不动（之后的日志本来就还没发），免得跳过没发出的日志。
func (r *runtimeForwarder) applyResend(state *runtimeTargetState, request runtimeResend) bool {
	if request.id <= state.resendSeen {
		return false
	}
	state.resendSeen = request.id
	if r.logDir != "" && (state.checkpoint.Time.IsZero() || request.from.Before(state.checkpoint.Time)) {
		state.checkpoint = runtimePosition{Time: request.from}
		state.queue, state.backfill, state.file = nil, true, nil
	}
	return true
}

// flushTarget 按批发给一个目标：内存模式发队列，补发模式读文件。
func (r *runtimeForwarder) flushTarget(ctx context.Context, id int64) {
	r.mu.Lock()
	state, ok := r.targets[id]
	if !ok || r.backingOff(id) {
		r.mu.Unlock()
		return
	}
	target := state.target
	var lines []runtimeLine
	backfill := state.backfill
	if !backfill {
		count := min(len(state.queue), batchSize)
		lines = append(lines, state.queue[:count]...)
	}
	r.mu.Unlock()

	caughtUp := false
	if backfill {
		var err error
		lines, caughtUp, err = r.readBackfill(state, batchSize)
		if err != nil {
			r.fail(ctx, target, err)
			return
		}
	}
	if len(lines) == 0 {
		if backfill && caughtUp {
			r.finishBackfill(state)
		}
		return
	}
	events := make([]forward.Event, 0, len(lines))
	for _, line := range lines {
		events = append(events, r.runtimeEvent(line))
	}
	sender, err := r.senderFor(ctx, target)
	if err == nil {
		sendCtx, cancel := context.WithTimeout(ctx, forward.RequestTimeout+5*time.Second)
		err = sender.Send(sendCtx, events)
		cancel()
	}
	if err != nil {
		r.fail(ctx, target, err)
		r.mu.Lock()
		if !state.backfill && r.logDir != "" {
			// 发不出去：丢掉内存队列，之后从文件按时间点补发。
			state.queue, state.backfill, state.file = nil, true, nil
		}
		r.mu.Unlock()
		return
	}
	last := events[len(events)-1]
	r.mu.Lock()
	_, recovered := r.backoff[id]
	delete(r.backoff, id)
	state.checkpoint = runtimePosition{Time: last.Time, ID: last.ID}
	if !backfill {
		state.queue = state.queue[min(len(lines), len(state.queue)):]
	}
	saveSuccess := recovered || time.Since(state.successSaved) >= runtimeSuccessInterval
	if saveSuccess {
		state.successSaved = time.Now()
	}
	r.mu.Unlock()
	r.saveStates()
	if saveSuccess {
		saveTargetSuccess(ctx, target)
	}
	if backfill && caughtUp {
		r.finishBackfill(state)
	}
}

// finishBackfill 追上文件末尾后切回内存模式。切换前后的几行可能重复发送，目标按日志编号去重（ES 不会重复）。
func (r *runtimeForwarder) finishBackfill(state *runtimeTargetState) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if state.file != nil {
		state.file.close()
	}
	state.backfill, state.file, state.queue = false, nil, nil
}

func (r *runtimeForwarder) runtimeEvent(line runtimeLine) forward.Event {
	fields := map[string]any{}
	_ = json.Unmarshal(line.data, &fields)
	delete(fields, "Time")
	fields["node"] = r.node
	tenantID, _ := fields["tenantId"].(string)
	if tenantID == "" {
		tenantID = consts.DefaultTenantId
	}
	sum := sha1.Sum(line.data)
	return forward.Event{ID: "runtime:" + r.node + ":" + hex.EncodeToString(sum[:10]), Type: forward.Runtime, TenantID: tenantID, Time: line.at, Fields: fields}
}

func (r *runtimeForwarder) senderFor(ctx context.Context, target entity.LogForwardTarget) (forward.Sender, error) {
	r.mu.Lock()
	cached, ok := r.senders[target.Id]
	r.mu.Unlock()
	if ok && cached.revision == target.Revision && cached.updated.Equal(target.UpdatedAt.Time) {
		return cached.sender, nil
	}
	config, err := targetConfig(ctx, target)
	if err != nil {
		return nil, err
	}
	sender, err := forward.NewSender(config)
	if err != nil {
		return nil, err
	}
	r.mu.Lock()
	if ok {
		_ = cached.sender.Close()
	}
	r.senders[target.Id] = cachedSender{sender: sender, revision: target.Revision, updated: target.UpdatedAt.Time}
	r.mu.Unlock()
	return sender, nil
}

// backingOff 调用方持锁。
func (r *runtimeForwarder) backingOff(id int64) bool {
	state, ok := r.backoff[id]
	return ok && time.Now().Before(state.until)
}

func (r *runtimeForwarder) fail(ctx context.Context, target entity.LogForwardTarget, err error) {
	r.mu.Lock()
	state := r.backoff[target.Id]
	if state.delay == 0 {
		state.delay = firstBackoff
	} else {
		state.delay = min(state.delay*2, maxBackoff)
	}
	state.until = time.Now().Add(state.delay)
	r.backoff[target.Id] = state
	if cached, ok := r.senders[target.Id]; ok {
		_ = cached.sender.Close()
		delete(r.senders, target.Id)
	}
	r.mu.Unlock()
	saveTargetError(ctx, target, err)
}

// readBackfill 从日志文件里读出时间点之后的最多 limit 行；读到最新文件末尾时 caughtUp 为 true。
func (r *runtimeForwarder) readBackfill(state *runtimeTargetState, limit int) ([]runtimeLine, bool, error) {
	if state.file == nil {
		files, err := logFilesSince(r.logDir, state.checkpoint.Time)
		if err != nil {
			return nil, false, err
		}
		state.file = &backfillReader{files: files}
	}
	return state.file.read(limit, state.checkpoint, r.node)
}

// logFilesSince 列出时间点之后改动过的日志文件（含改名、压缩的备份），按改动时间从旧到新。
func logFilesSince(dir string, since time.Time) ([]string, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	type file struct {
		path string
		mod  time.Time
	}
	var files []file
	for _, entry := range entries {
		name := entry.Name()
		if entry.IsDir() || !(strings.HasSuffix(name, ".log") || strings.HasSuffix(name, ".log.gz")) {
			continue
		}
		info, err := entry.Info()
		if err != nil || info.ModTime().Before(since) {
			continue
		}
		files = append(files, file{filepath.Join(dir, name), info.ModTime()})
	}
	sort.Slice(files, func(i, j int) bool { return files[i].mod.Before(files[j].mod) })
	paths := make([]string, 0, len(files))
	for _, item := range files {
		paths = append(paths, item.path)
	}
	return paths, nil
}

// backfillReader 依次读日志文件，跨批次记住读到哪个文件。
type backfillReader struct {
	files   []string
	index   int
	scanner *bufio.Scanner
	closer  io.Closer
}

func (b *backfillReader) read(limit int, after runtimePosition, node string) ([]runtimeLine, bool, error) {
	var lines []runtimeLine
	for len(lines) < limit {
		if b.scanner == nil {
			if b.index >= len(b.files) {
				return lines, true, nil
			}
			if err := b.open(b.files[b.index]); err != nil {
				b.index++
				continue
			}
		}
		if !b.scanner.Scan() {
			b.close()
			b.index++
			continue
		}
		raw := append([]byte(nil), bytes.TrimSpace(b.scanner.Bytes())...)
		at, ok := lineTime(raw)
		if !ok || at.Before(after.Time) {
			continue
		}
		sum := sha1.Sum(raw)
		if at.Equal(after.Time) && "runtime:"+node+":"+hex.EncodeToString(sum[:10]) == after.ID {
			continue
		}
		lines = append(lines, runtimeLine{at: at, data: raw})
	}
	return lines, false, nil
}

func (b *backfillReader) open(path string) error {
	file, err := os.Open(path)
	if err != nil {
		return err
	}
	var reader io.Reader = file
	b.closer = file
	if strings.HasSuffix(path, ".gz") {
		gz, err := gzip.NewReader(file)
		if err != nil {
			_ = file.Close()
			return err
		}
		reader = gz
	}
	b.scanner = bufio.NewScanner(reader)
	b.scanner.Buffer(make([]byte, 0, 64*1024), 4*1024*1024)
	return nil
}

func (b *backfillReader) close() {
	if b.closer != nil {
		_ = b.closer.Close()
	}
	b.scanner, b.closer = nil, nil
}

// lineTime 取出 JSON 日志行里的时间。
func lineTime(line []byte) (time.Time, bool) {
	var head struct {
		Time string `json:"Time"`
	}
	if json.Unmarshal(line, &head) != nil || head.Time == "" {
		return time.Time{}, false
	}
	for _, layout := range []string{"2006-01-02T15:04:05.000Z07:00", time.RFC3339Nano, "2006-01-02 15:04:05.000", "2006-01-02 15:04:05"} {
		if at, err := time.ParseInLocation(layout, head.Time, time.Local); err == nil {
			return at, true
		}
	}
	return time.Time{}, false
}

// loadStates 读取保存的「已发到的时间点」；没有日志目录时没有可补发的文件，不保存。
func (r *runtimeForwarder) loadStates() map[int64]runtimeSavedState {
	states := map[int64]runtimeSavedState{}
	if r.logDir == "" {
		return states
	}
	content, err := os.ReadFile(datadir.Path(datadir.LogForward, runtimeStateFile))
	if err != nil {
		return states
	}
	var stored map[string]runtimeSavedState
	if json.Unmarshal(content, &stored) == nil {
		for key, value := range stored {
			if id, err := strconv.ParseInt(key, 10, 64); err == nil {
				states[id] = value
			}
		}
	}
	return states
}

// saveStates 保存「已发到的时间点」：先写临时文件再改名，进程中途退出也不会留下半个文件。
func (r *runtimeForwarder) saveStates() {
	if r.logDir == "" {
		return
	}
	r.mu.Lock()
	stored := map[string]runtimeSavedState{}
	for id, state := range r.targets {
		stored[strconv.FormatInt(id, 10)] = runtimeSavedState{Checkpoint: state.checkpoint, ResendSeen: state.resendSeen}
	}
	r.mu.Unlock()
	content, err := json.Marshal(stored)
	if err != nil {
		return
	}
	dir, err := datadir.Ensure(datadir.LogForward)
	if err != nil {
		return
	}
	path := filepath.Join(dir, runtimeStateFile)
	if os.WriteFile(path+".tmp", content, 0o600) == nil {
		_ = os.Rename(path+".tmp", path)
	}
}

func addDropped(ctx context.Context, id int64, node string, count int) {
	// 丢弃计数只给页面看个大概：每次累加都续期，一段时间不再丢就整个过期清零（节点改名、目标删除留下的字段随之清掉）。
	_, _ = g.Redis().Do(ctx, "EVAL", `redis.call('HINCRBY',KEYS[1],ARGV[1],ARGV[2]) redis.call('PEXPIRE',KEYS[1],ARGV[3]) return 1`,
		1, runtimeDroppedKey, strconv.FormatInt(id, 10)+"|"+node, count, runtimeDroppedTTL.Milliseconds())
}

// requestRuntimeResend 让各节点从指定时间重新发送服务运行日志：各节点每秒检查请求，从日志文件补发。
func requestRuntimeResend(ctx context.Context, id int64, from time.Time) {
	request := runtimeResend{id: time.Now().UnixNano(), from: from}
	if _, err := g.Redis().Do(ctx, "HSET", runtimeResendKey, strconv.FormatInt(id, 10), formatRuntimeResend(request)); err != nil {
		g.Log().Warningf(withoutForward(ctx), "登记运行日志重新发送失败 target=%d error=%s", id, safelog.DiagnosticError(err))
	}
}

// RuntimeDropped 返回目标各节点丢弃的运行日志行数合计（只打标准输出、无法补发时才会丢）。
func RuntimeDropped(ctx context.Context, id int64) int64 {
	values, err := g.Redis().Do(ctx, "HGETALL", runtimeDroppedKey)
	if err != nil {
		return 0
	}
	prefix := strconv.FormatInt(id, 10) + "|"
	var total int64
	for key, value := range values.MapStrStr() {
		if strings.HasPrefix(key, prefix) {
			count, _ := strconv.ParseInt(value, 10, 64)
			total += count
		}
	}
	return total
}
