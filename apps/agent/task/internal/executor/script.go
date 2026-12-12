package executor

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"runtime/debug"
	"strconv"
	"strings"
	"time"

	"vogo-task-agent/internal/protocol"
	"vogo-task-agent/scripts"
	// 登记编进程序的 Go 脚本。
	_ "vogo-task-agent/scripts/gotask"
)

// ScriptPayload 是 Server 发来的 Python、Go 任务的启动命令：脚本名称、参数值和其中加密参数的名字。
// 加密参数的值已由 Server 解密放进 Params，只在内存里用；SecretParams 只用来遮掉输出里的这些值。
type ScriptPayload struct {
	Script       string         `json:"script"`
	Params       map[string]any `json:"params,omitempty"`
	SecretParams []string       `json:"secretParams,omitempty"`
}

// ScriptOptions 是 Python、Go 任务共用的设置。
type ScriptOptions struct {
	// Scripts 是本地配置 scripts.enabled（「类型/名称」）；为空表示全部内置脚本可用。
	Scripts           []string
	PythonInterpreter string
	WorkspaceRoot     string
	StateRoot         string
	MaxOutputBytes    int
	KillGrace         time.Duration
}

// scriptInput 是经标准输入交给 Python 脚本的 JSON。
type scriptInput struct {
	Script    string         `json:"script"`
	Params    map[string]any `json:"params"`
	Shard     scriptShard    `json:"shard"`
	Execution scriptRun      `json:"execution"`
	WorkDir   string         `json:"workDir"`
	StateDir  string         `json:"stateDir"`
}

type scriptShard struct {
	Index int `json:"index"`
	Total int `json:"total"`
}

type scriptRun struct {
	ExecutionID string `json:"executionId"`
	JobID       string `json:"jobId"`
	AttemptID   string `json:"attemptId"`
	AttemptNo   int    `json:"attemptNo"`
}

type scriptHandler struct {
	kind      string
	options   ScriptOptions
	enabled   map[string]struct{}
	workspace pinnedDir
}

// preparedRun 是校验通过的一次执行。
type preparedRun struct {
	spec       scripts.Spec
	params     map[string]any
	mask       masker
	workDir    string
	stateDir   string
	shardIndex int
	shardTotal int
}

func newScriptHandler(kind string, options ScriptOptions) (*scriptHandler, error) {
	workspace, err := pinDir(options.WorkspaceRoot)
	if err != nil {
		return nil, fmt.Errorf("prepare script workspace: %w", err)
	}
	if strings.TrimSpace(options.StateRoot) == "" || !filepath.IsAbs(options.StateRoot) {
		return nil, errors.New("script state directory must be an absolute path")
	}
	enabled := make(map[string]struct{}, len(options.Scripts))
	for _, item := range options.Scripts {
		scriptType, name, ok := strings.Cut(strings.TrimSpace(item), "/")
		if !ok {
			return nil, fmt.Errorf("scripts.enabled entry %q must be written as type/name", item)
		}
		if _, exists := scripts.Lookup(scriptType, name); !exists {
			return nil, fmt.Errorf("scripts.enabled entry %q is not a built-in script", item)
		}
		if scriptType == kind {
			enabled[name] = struct{}{}
		}
	}
	handler := &scriptHandler{kind: kind, options: options, workspace: workspace}
	if len(options.Scripts) > 0 {
		handler.enabled = enabled
	}
	if kind == scripts.TypePython {
		if err := validateInterpreter(options.PythonInterpreter); err != nil {
			return nil, err
		}
	}
	return handler, nil
}

// validateInterpreter 只接受指向可执行文件的绝对路径，不按 PATH 查找。
func validateInterpreter(path string) error {
	path = strings.TrimSpace(path)
	if !filepath.IsAbs(path) {
		return errors.New("Python interpreter must be an absolute path")
	}
	info, err := os.Stat(path)
	if err != nil {
		return fmt.Errorf("Python interpreter %q is unavailable: %w", path, err)
	}
	if info.IsDir() || (runtime.GOOS != "windows" && info.Mode().Perm()&0o111 == 0) {
		return fmt.Errorf("Python interpreter %q is not an executable file", path)
	}
	return nil
}

// Catalog 返回这个类型里本地配置允许的内置脚本说明。
func (h *scriptHandler) Catalog() []scripts.Spec {
	result := make([]scripts.Spec, 0)
	for _, spec := range scripts.Catalog() {
		if spec.Type == h.kind && h.allows(spec.Name) {
			result = append(result, spec)
		}
	}
	return result
}

func (h *scriptHandler) allows(name string) bool {
	if h.enabled == nil {
		return true
	}
	_, ok := h.enabled[name]
	return ok
}

func (h *scriptHandler) Run(ctx context.Context, task protocol.TaskSpec, logger Logger) Result {
	run, err := h.prepare(task)
	if err != nil {
		return Result{ExitCode: -1, Error: err.Error()}
	}
	if run.spec.TimeoutSeconds > 0 {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, time.Duration(run.spec.TimeoutSeconds)*time.Second)
		defer cancel()
	}
	stdout := newBoundedBuffer(h.options.MaxOutputBytes)
	stderr := newBoundedBuffer(h.options.MaxOutputBytes)
	stdoutWriter := run.mask.Writer(&streamWriter{stream: protocol.StreamStdout, logger: logger, output: stdout})
	stderrWriter := run.mask.Writer(&streamWriter{stream: protocol.StreamStderr, logger: logger, output: stderr})
	var result Result
	if h.kind == scripts.TypePython {
		result = h.runPython(ctx, task, run, stdoutWriter, stderrWriter)
		removeWorkDir(run.workDir)
	} else {
		result = h.runGo(ctx, run, stdoutWriter, stderrWriter)
	}
	_ = stdoutWriter.Close()
	_ = stderrWriter.Close()
	result.Output = stdout.String() + stderr.String()
	result.OutputTruncated = stdout.Truncated() || stderr.Truncated()
	result.Error = run.mask.String(result.Error)
	return result
}

// prepare 逐项校验启动命令，建好这次的执行目录和脚本的数据目录。
func (h *scriptHandler) prepare(task protocol.TaskSpec) (preparedRun, error) {
	shardIndex, shardTotal, err := taskShardCoordinates(task)
	if err != nil {
		return preparedRun{}, err
	}
	payload, err := decodeScriptPayload(task.Payload)
	if err != nil {
		return preparedRun{}, err
	}
	spec, ok := scripts.Lookup(h.kind, payload.Script)
	if !ok || !h.allows(payload.Script) {
		return preparedRun{}, fmt.Errorf("%s script %q is not available on this Agent", h.kind, payload.Script)
	}
	params, err := scripts.ValidateParams(spec, payload.Params)
	if err != nil {
		return preparedRun{}, err
	}
	secrets, err := secretValues(spec, params, payload.SecretParams)
	if err != nil {
		return preparedRun{}, err
	}
	workDir, err := h.workspace.child(task.AttemptID)
	if err != nil {
		return preparedRun{}, err
	}
	stateDir := filepath.Join(h.options.StateRoot, h.kind, spec.Name)
	if err := os.MkdirAll(stateDir, 0o700); err != nil {
		removeWorkDir(workDir)
		return preparedRun{}, fmt.Errorf("create script state directory: %w", err)
	}
	return preparedRun{
		spec: spec, params: params, mask: newMasker(secrets), workDir: workDir, stateDir: stateDir,
		shardIndex: shardIndex, shardTotal: shardTotal,
	}, nil
}

func decodeScriptPayload(raw json.RawMessage) (ScriptPayload, error) {
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.DisallowUnknownFields()
	decoder.UseNumber()
	var payload ScriptPayload
	if err := decoder.Decode(&payload); err != nil {
		return ScriptPayload{}, fmt.Errorf("decode script payload: %w", err)
	}
	if decoder.More() {
		return ScriptPayload{}, errors.New("decode script payload: trailing data")
	}
	if payload.Params == nil {
		payload.Params = map[string]any{}
	}
	return payload, nil
}

// secretValues 核对加密参数的名字（必须是脚本声明的字符串参数），返回它们的值用于遮挡输出。
func secretValues(spec scripts.Spec, params map[string]any, names []string) ([]string, error) {
	types := make(map[string]string, len(spec.Params))
	for _, param := range spec.Params {
		types[param.Name] = param.Type
	}
	values := make([]string, 0, len(names))
	for _, name := range names {
		if types[name] != scripts.ParamString {
			return nil, fmt.Errorf("secret parameter %q must be a declared string parameter", name)
		}
		if value, ok := params[name].(string); ok {
			values = append(values, value)
		}
	}
	return values, nil
}

func (h *scriptHandler) runPython(ctx context.Context, task protocol.TaskSpec, run preparedRun, stdout, stderr io.Writer) Result {
	source, _, ok := scripts.Python(run.spec.Name)
	if !ok {
		return Result{ExitCode: -1, Error: fmt.Sprintf("python script %q is not available on this Agent", run.spec.Name)}
	}
	scriptPath := filepath.Join(run.workDir, run.spec.Name+".py")
	if err := os.WriteFile(scriptPath, source, 0o600); err != nil {
		return Result{ExitCode: -1, Error: fmt.Sprintf("write python script: %v", err), Retryable: true}
	}
	input, err := json.Marshal(scriptInput{
		Script: run.spec.Name, Params: run.params,
		Shard: scriptShard{Index: run.shardIndex, Total: run.shardTotal},
		Execution: scriptRun{
			ExecutionID: task.ExecutionID, JobID: task.JobID, AttemptID: task.AttemptID, AttemptNo: task.AttemptNo,
		},
		WorkDir: run.workDir, StateDir: run.stateDir,
	})
	if err != nil {
		return Result{ExitCode: -1, Error: fmt.Sprintf("encode python script input: %v", err)}
	}
	// -I：不读 PYTHON* 环境变量、不把脚本目录和用户 site-packages 加进 sys.path；-B：不写 .pyc。
	cmd := exec.Command(h.options.PythonInterpreter, "-I", "-B", scriptPath)
	cmd.Dir = run.workDir
	cmd.Env = scriptEnvironment(run.workDir)
	cmd.Stdin = bytes.NewReader(input)
	cmd.Stdout = stdout
	cmd.Stderr = stderr
	// 主进程退出后最多再等 KillGrace 让输出管道关闭：留在后台、继承了管道的子进程不能让 Wait 一直等下去、占住执行槽位。
	cmd.WaitDelay = h.options.KillGrace
	prepareProcess(cmd)
	return runProcess(ctx, cmd, h.options.KillGrace)
}

// scriptEnvironment 是脚本进程的全部环境变量：不继承 Agent 进程的环境，HOME、TMPDIR 指向这次的执行目录。
func scriptEnvironment(workDir string) []string {
	if runtime.GOOS == "windows" {
		systemRoot := os.Getenv("SYSTEMROOT")
		return []string{
			"PATH=" + filepath.Join(systemRoot, "System32"), "SYSTEMROOT=" + systemRoot, "LANG=C.UTF-8", "TZ=UTC",
			"USERPROFILE=" + workDir, "TEMP=" + workDir, "TMP=" + workDir,
		}
	}
	return []string{"PATH=/usr/local/bin:/usr/bin:/bin", "LANG=C.UTF-8", "TZ=UTC", "HOME=" + workDir, "TMPDIR=" + workDir}
}

func runProcess(ctx context.Context, cmd *exec.Cmd, killGrace time.Duration) Result {
	if err := cmd.Start(); err != nil {
		return Result{ExitCode: -1, Error: fmt.Sprintf("start process: %v", err), Retryable: true}
	}
	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()
	var waitErr error
	select {
	case waitErr = <-done:
		reapProcessGroup(cmd)
	case <-ctx.Done():
		waitErr = terminateProcess(cmd, done, killGrace)
	}
	if errors.Is(waitErr, exec.ErrWaitDelay) {
		// 主进程以 0 退出，只是后台子进程还占着输出管道；管道已在 KillGrace 后关闭，按正常退出结算。
		waitErr = nil
	}
	result := Result{ExitCode: exitCode(waitErr)}
	if ctx.Err() != nil {
		result.Error = ctx.Err().Error()
		result.Retryable = true
	} else if waitErr != nil {
		result.Error = waitErr.Error()
		result.Retryable = true
	}
	return result
}

// runGo 在 Agent 进程里调用登记的 Go 函数。超时或取消后最多再等 KillGrace；函数仍不返回时按超时结算、放出执行槽位，
// 函数自己的协程无法强行结束，它之后的输出被丢弃，执行目录等它返回后再删（Agent 重启时也会清理）。
func (h *scriptHandler) runGo(ctx context.Context, run preparedRun, stdout, stderr io.Writer) Result {
	function, _, ok := scripts.Go(run.spec.Name)
	if !ok {
		return Result{ExitCode: -1, Error: fmt.Sprintf("go script %q is not available on this Agent", run.spec.Name)}
	}
	returned := make(chan error, 1)
	go func() {
		err := callGo(ctx, function, scripts.GoInput{
			Params: run.params, WorkDir: run.workDir, StateDir: run.stateDir,
			ShardIndex: run.shardIndex, ShardTotal: run.shardTotal, Stdout: stdout, Stderr: stderr,
		})
		removeWorkDir(run.workDir)
		returned <- err
	}()
	var err error
	select {
	case err = <-returned:
	case <-ctx.Done():
		timer := time.NewTimer(h.options.KillGrace)
		select {
		case err = <-returned:
		case <-timer.C:
			err = ctx.Err()
		}
		timer.Stop()
	}
	if ctx.Err() != nil {
		return Result{ExitCode: -1, Error: ctx.Err().Error(), Retryable: true}
	}
	if err != nil {
		return Result{ExitCode: 1, Error: err.Error(), Retryable: true}
	}
	return Result{}
}

// callGo 调用 Go 脚本，把函数里的异常（panic）当作执行失败返回，不让它结束 Agent 进程。
func callGo(ctx context.Context, function scripts.GoFunc, input scripts.GoInput) (err error) {
	defer func() {
		if recovered := recover(); recovered != nil {
			err = fmt.Errorf("go script panicked: %v", recovered)
			_, _ = fmt.Fprintf(input.Stderr, "%s\n", debug.Stack())
		}
	}()
	return function(ctx, input)
}

// pinnedDir 是启动时确定的执行目录根：之后每次执行都核对它没有被换成别的目录（例如换成指向别处的链接）。
type pinnedDir struct {
	path string
	info os.FileInfo
}

func pinDir(root string) (pinnedDir, error) {
	root = strings.TrimSpace(root)
	if root == "" || !filepath.IsAbs(root) {
		return pinnedDir{}, errors.New("workspace root must be an absolute path")
	}
	if err := os.MkdirAll(root, 0o700); err != nil {
		return pinnedDir{}, fmt.Errorf("create workspace root: %w", err)
	}
	canonical, err := filepath.EvalSymlinks(root)
	if err != nil {
		return pinnedDir{}, fmt.Errorf("resolve workspace root symlinks: %w", err)
	}
	info, err := os.Stat(canonical)
	if err != nil {
		return pinnedDir{}, fmt.Errorf("stat workspace root: %w", err)
	}
	if !info.IsDir() {
		return pinnedDir{}, errors.New("workspace root is not a directory")
	}
	return pinnedDir{path: filepath.Clean(canonical), info: info}, nil
}

// child 建这次执行的目录 <执行目录根>/<尝试编号>，已有的先删掉。
func (d pinnedDir) child(attemptID string) (string, error) {
	if id, err := strconv.ParseUint(attemptID, 10, 63); err != nil || id == 0 || strconv.FormatUint(id, 10) != attemptID {
		return "", errors.New("attempt id must be a positive integer")
	}
	current, err := os.Stat(d.path)
	if err != nil {
		return "", fmt.Errorf("stat workspace root: %w", err)
	}
	if !os.SameFile(d.info, current) {
		return "", errors.New("workspace root changed after handler initialization")
	}
	dir := filepath.Join(d.path, attemptID)
	if err := os.RemoveAll(dir); err != nil {
		return "", fmt.Errorf("clear execution directory: %w", err)
	}
	if err := os.Mkdir(dir, 0o700); err != nil {
		return "", fmt.Errorf("create execution directory: %w", err)
	}
	return dir, nil
}

func removeWorkDir(dir string) {
	if dir != "" {
		_ = os.RemoveAll(dir)
	}
}

// CleanWorkspace 删掉执行目录根下上次运行留下的执行目录（Agent 异常退出时没来得及删的），在接任务之前调用。
func CleanWorkspace(root string) error {
	entries, err := os.ReadDir(root)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil
		}
		return fmt.Errorf("read workspace root: %w", err)
	}
	for _, entry := range entries {
		if err := os.RemoveAll(filepath.Join(root, entry.Name())); err != nil {
			return fmt.Errorf("remove leftover execution directory: %w", err)
		}
	}
	return nil
}
