// Package operlog 让业务把本次请求改了哪些对象交给操作日志。业务只交付，不写库：操作日志中间件在请求成功结束时，
// 把这些变更连同结果、耗时一起写进本次请求的那一行日志，操作日志只有中间件一个地方写。
package operlog

import (
	"bytes"
	"context"
	"encoding/json"
	"sync"

	"github.com/gogf/gf/v2/errors/gcode"
	"github.com/gogf/gf/v2/frame/g"

	"vogo/internal/library/inputerror"
	"vogo/internal/library/safelog"
)

// Change 是本次请求里一个对象的变更：对象类型、编号、动作和改前改后（已脱敏的 JSON，没有时省略）。
type Change struct {
	Type   string          `json:"type"`
	Id     string          `json:"id"`
	Action string          `json:"action"`
	Before json.RawMessage `json:"before,omitempty"`
	After  json.RawMessage `json:"after,omitempty"`
}

// Recorder 收集一次请求交付的变更，由操作日志中间件在请求开始时放进上下文。
type Recorder struct {
	mu       sync.Mutex
	changes  []Change
	logID    int64
	deferred bool
	action   string
}

type recorderKey struct{}

// WithRecorder 为一次请求准备收集变更的记录器。logID 是执行前已写下的那条日志的编号，请求结束时才写日志的为 0。
func WithRecorder(ctx context.Context, logID int64) (context.Context, *Recorder) {
	recorder := &Recorder{logID: logID}
	return context.WithValue(ctx, recorderKey{}, recorder), recorder
}

// Require 确认本次调用经过了操作日志中间件。要交付变更的操作在动手前先调用：不经过中间件的调用直接拒绝，
// 不会改完才发现记不下来。
func Require(ctx context.Context) error {
	if recorderFrom(ctx) == nil {
		return unavailable()
	}
	return nil
}

// Record 把一个对象的变更交给本次请求的操作日志。before、after 按操作日志的规则脱敏后保存，nil 表示没有。
// 操作开始前已用 Require 确认过，这里拿不到记录器说明调用方漏了 Require，记服务器错误日志提示修正。
func Record(ctx context.Context, typ, action, id string, before, after any) {
	recorder := recorderFrom(ctx)
	if recorder == nil {
		g.Log().Errorf(ctx, "操作变更没有交到操作日志：调用前缺少 operlog.Require type=%s action=%s", typ, action)
		return
	}
	change := NewChange(typ, action, id, before, after)
	recorder.mu.Lock()
	defer recorder.mu.Unlock()
	recorder.changes = append(recorder.changes, change)
}

// NewChange 按操作日志的规则生成一个对象的变更（before、after 脱敏，nil 表示没有）。不经过请求的后台任务自己写操作日志时用，
// 请求里用 Record。
func NewChange(typ, action, id string, before, after any) Change {
	return Change{Type: typ, Id: id, Action: action, Before: redactedJSON(before), After: redactedJSON(after)}
}

// ReportAction 交来本次请求实际做的动作（同一接口有几种做法时，例如开始上传其实是继续上传）：只改日志标题，
// 不算对象变更。
func ReportAction(ctx context.Context, action string) {
	recorder := recorderFrom(ctx)
	if recorder == nil {
		g.Log().Errorf(ctx, "操作动作没有交到操作日志：调用前缺少 operlog.Require action=%s", action)
		return
	}
	recorder.mu.Lock()
	defer recorder.mu.Unlock()
	recorder.action = action
}

// Action 返回业务交来的动作，没有时为空。
func (r *Recorder) Action() string {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.action
}

// Changes 返回已交付的变更（副本）。
func (r *Recorder) Changes() []Change {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([]Change(nil), r.changes...)
}

// TargetIds 返回变更涉及的对象编号，去重并保持交付顺序。
func TargetIds(changes []Change) []string {
	ids := make([]string, 0, len(changes))
	seen := make(map[string]bool, len(changes))
	for _, change := range changes {
		if change.Id == "" || seen[change.Id] {
			continue
		}
		seen[change.Id] = true
		ids = append(ids, change.Id)
	}
	return ids
}

func recorderFrom(ctx context.Context) *Recorder {
	recorder, _ := ctx.Value(recorderKey{}).(*Recorder)
	return recorder
}

func unavailable() error {
	return inputerror.New(gcode.CodeServerBusy.Code(), "access.audit_unavailable")
}

// redactedJSON 把状态编码成 JSON，脱敏规则与操作日志的请求参数相同（递归处理嵌套对象和数组）；
// encoding/json 按键名排序输出，同一状态得到同一文本。编码失败时记成空对象，不把原始内容写进日志。
func redactedJSON(payload any) json.RawMessage {
	if payload == nil {
		return nil
	}
	raw, err := json.Marshal(payload)
	if err != nil {
		return json.RawMessage(`{}`)
	}
	// 数字按原文解析，雪花 ID 这类超过浮点精度的编号不会变成近似值。
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.UseNumber()
	var data any
	if err := decoder.Decode(&data); err != nil {
		return json.RawMessage(`{}`)
	}
	result, err := json.Marshal(safelog.RedactPayload(data, nil))
	if err != nil {
		return json.RawMessage(`{}`)
	}
	return result
}
