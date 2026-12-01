package executor

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"vogo-task-agent/internal/protocol"
)

type CommandOptions struct {
	AllowedCommands []string
	WorkspaceRoot   string
	MaxOutputBytes  int
	KillGrace       time.Duration
	Runtime         RuntimeLimits
	Secrets         map[string]string
}

type CommandPayload struct {
	Command   string            `json:"command"`
	Args      []string          `json:"args,omitempty"`
	Env       map[string]string `json:"env,omitempty"`
	Dir       string            `json:"dir,omitempty"`
	SecretEnv map[string]string `json:"secretEnv,omitempty"`
}

type ScriptPayload struct {
	Script    string            `json:"script"`
	Args      []string          `json:"args,omitempty"`
	Env       map[string]string `json:"env,omitempty"`
	Dir       string            `json:"dir,omitempty"`
	SecretEnv map[string]string `json:"secretEnv,omitempty"`
}

type processHandler struct {
	kind          string
	options       CommandOptions
	workspaceRoot string
	workspaceInfo os.FileInfo
	workspaceErr  error
}

func (h *processHandler) validateRuntime() error {
	if h.kind == "command" {
		if len(h.options.AllowedCommands) == 0 {
			return errors.New("command handler requires at least one allowed executable")
		}
		for _, allowed := range h.options.AllowedCommands {
			allowed = strings.TrimSpace(allowed)
			if allowed == "" {
				return errors.New("command handler allowlist contains an empty executable")
			}
			if _, err := exec.LookPath(allowed); err != nil {
				return fmt.Errorf("allowed command %q is unavailable: %w", allowed, err)
			}
		}
		return nil
	}
	command, _, err := scriptRuntime(h.kind)
	if err != nil {
		return err
	}
	if _, err = exec.LookPath(command); err != nil {
		return fmt.Errorf("runtime %q for %s handler is unavailable: %w", command, h.kind, err)
	}
	return nil
}

func NewCommandHandler(options CommandOptions) Handler {
	return newProcessHandler("command", options)
}

func NewScriptHandler(kind string, options CommandOptions) Handler {
	return newProcessHandler(strings.ToLower(strings.TrimSpace(kind)), options)
}

func newProcessHandler(kind string, options CommandOptions) *processHandler {
	options = normalizeCommandOptions(options)
	root, info, err := prepareWorkspaceRoot(options.WorkspaceRoot)
	return &processHandler{
		kind:          kind,
		options:       options,
		workspaceRoot: root,
		workspaceInfo: info,
		workspaceErr:  err,
	}
}

func normalizeCommandOptions(options CommandOptions) CommandOptions {
	if options.MaxOutputBytes <= 0 {
		options.MaxOutputBytes = 256 * 1024
	}
	if options.KillGrace <= 0 {
		options.KillGrace = 2 * time.Second
	}
	options.Runtime = normalizeRuntimeLimits(options.Runtime)
	options.Secrets = cloneSecrets(options.Secrets)
	return options
}

func (h *processHandler) Run(ctx context.Context, task protocol.TaskSpec, logger Logger) Result {
	if h.workspaceErr != nil {
		return Result{ExitCode: -1, Error: fmt.Sprintf("prepare workspace: %v", h.workspaceErr)}
	}
	if _, _, err := taskShardCoordinates(task); err != nil {
		return Result{ExitCode: -1, Error: err.Error()}
	}
	command, args, env, dir, err := h.command(task.Payload)
	if err != nil {
		return Result{ExitCode: -1, Error: err.Error()}
	}
	if h.kind == "command" && !commandAllowed(command, h.options.AllowedCommands) {
		return Result{ExitCode: -1, Error: fmt.Sprintf("command %q is not allowed", command)}
	}
	if len(args) > h.options.Runtime.MaxArguments {
		return Result{ExitCode: -1, Error: "task arguments exceed the configured runtime limit"}
	}
	if len(env) > h.options.Runtime.MaxEnvironmentVariables {
		return Result{ExitCode: -1, Error: "task environment exceeds the configured runtime limit"}
	}
	dir, err = resolveWorkingDirectory(h.workspaceRoot, h.workspaceInfo, dir)
	if err != nil {
		return Result{ExitCode: -1, Error: fmt.Sprintf("resolve working directory: %v", err)}
	}
	cmd := exec.Command(command, args...)
	cmd.Dir = dir
	cmd.Env = processEnvironment(os.Environ(), env, task)
	// 主进程退出后最多再等 KillGrace 让输出管道关闭：留在后台、继承了管道的子进程不能让 Wait 一直等下去、占住执行槽位。
	cmd.WaitDelay = h.options.KillGrace
	prepareProcess(cmd)

	stdout := newBoundedBuffer(h.options.MaxOutputBytes)
	stderr := newBoundedBuffer(h.options.MaxOutputBytes)
	cmd.Stdout = &streamWriter{stream: protocol.StreamStdout, logger: logger, output: stdout}
	cmd.Stderr = &streamWriter{stream: protocol.StreamStderr, logger: logger, output: stderr}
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
		waitErr = terminateProcess(cmd, done, h.options.KillGrace)
	}
	if errors.Is(waitErr, exec.ErrWaitDelay) {
		// 主进程以 0 退出，只是后台子进程还占着输出管道；管道已在 KillGrace 后关闭，按正常退出结算。
		waitErr = nil
	}
	result := Result{
		ExitCode:        exitCode(waitErr),
		Output:          stdout.String() + stderr.String(),
		OutputTruncated: stdout.Truncated() || stderr.Truncated(),
	}
	if ctx.Err() != nil {
		result.Error = ctx.Err().Error()
		result.Retryable = true
	} else if waitErr != nil {
		result.Error = waitErr.Error()
		result.Retryable = true
	}
	return result
}

func prepareWorkspaceRoot(root string) (string, os.FileInfo, error) {
	root = strings.TrimSpace(root)
	if root == "" {
		return "", nil, errors.New("workspace root is required for process handlers")
	}
	absolute, err := filepath.Abs(root)
	if err != nil {
		return "", nil, fmt.Errorf("make workspace root absolute: %w", err)
	}
	absolute = filepath.Clean(absolute)
	if err := os.MkdirAll(absolute, 0o700); err != nil {
		return "", nil, fmt.Errorf("create workspace root: %w", err)
	}
	canonical, err := filepath.EvalSymlinks(absolute)
	if err != nil {
		return "", nil, fmt.Errorf("resolve workspace root symlinks: %w", err)
	}
	info, err := os.Stat(canonical)
	if err != nil {
		return "", nil, fmt.Errorf("stat workspace root: %w", err)
	}
	if !info.IsDir() {
		return "", nil, errors.New("workspace root is not a directory")
	}
	return filepath.Clean(canonical), info, nil
}

func resolveWorkingDirectory(root string, pinnedRoot os.FileInfo, requested string) (string, error) {
	currentRoot, err := os.Stat(root)
	if err != nil {
		return "", fmt.Errorf("stat workspace root: %w", err)
	}
	if pinnedRoot == nil || !os.SameFile(pinnedRoot, currentRoot) {
		return "", errors.New("workspace root changed after handler initialization")
	}
	requested = strings.TrimSpace(requested)
	if requested == "" || requested == "." {
		return root, nil
	}
	if filepath.IsAbs(requested) || filepath.VolumeName(requested) != "" {
		return "", errors.New("task working directory must be relative to workspace root")
	}
	cleaned := filepath.Clean(requested)
	if cleaned == ".." || strings.HasPrefix(cleaned, ".."+string(filepath.Separator)) {
		return "", errors.New("task working directory escapes workspace root")
	}
	candidate := filepath.Join(root, cleaned)
	canonical, err := filepath.EvalSymlinks(candidate)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return "", errors.New("task working directory must already exist")
		}
		return "", fmt.Errorf("resolve task working directory symlinks: %w", err)
	}
	info, err := os.Stat(canonical)
	if err != nil {
		return "", fmt.Errorf("stat task working directory: %w", err)
	}
	if !info.IsDir() {
		return "", errors.New("task working directory is not a directory")
	}
	relative, err := filepath.Rel(root, canonical)
	if err != nil {
		return "", fmt.Errorf("compare task working directory to workspace root: %w", err)
	}
	if relative == ".." || strings.HasPrefix(relative, ".."+string(filepath.Separator)) || filepath.IsAbs(relative) {
		return "", errors.New("task working directory resolves outside workspace root")
	}
	return filepath.Clean(canonical), nil
}

func (h *processHandler) command(raw json.RawMessage) (string, []string, map[string]string, string, error) {
	if h.kind == "command" {
		var payload CommandPayload
		if err := json.Unmarshal(raw, &payload); err != nil {
			return "", nil, nil, "", fmt.Errorf("decode command payload: %w", err)
		}
		if strings.TrimSpace(payload.Command) == "" {
			return "", nil, nil, "", errors.New("command is required")
		}
		environment, err := resolveSecretEnvironment(payload.Env, payload.SecretEnv, h.options.Secrets)
		if err != nil {
			return "", nil, nil, "", err
		}
		return payload.Command, payload.Args, environment, payload.Dir, nil
	}
	var payload ScriptPayload
	if err := json.Unmarshal(raw, &payload); err != nil {
		return "", nil, nil, "", fmt.Errorf("decode script payload: %w", err)
	}
	if payload.Script == "" {
		return "", nil, nil, "", errors.New("script is required")
	}
	command, prefix, err := scriptRuntime(h.kind)
	if err != nil {
		return "", nil, nil, "", err
	}
	args := append(prefix, payload.Script)
	if h.kind == "shell" && runtime.GOOS != "windows" {
		args = append(args, "vogo-task")
	}
	args = append(args, payload.Args...)
	environment, err := resolveSecretEnvironment(payload.Env, payload.SecretEnv, h.options.Secrets)
	if err != nil {
		return "", nil, nil, "", err
	}
	return command, args, environment, payload.Dir, nil
}

func resolveSecretEnvironment(values, references, secrets map[string]string) (map[string]string, error) {
	result := make(map[string]string, len(values)+len(references))
	for key, value := range values {
		result[key] = value
	}
	for environmentKey, secretKey := range references {
		if !taskEnvironmentKey(environmentKey) {
			return nil, errors.New("runtime secret environment variable name is invalid")
		}
		if _, exists := result[environmentKey]; exists {
			return nil, errors.New("task environment and secret environment contain the same variable")
		}
		value, exists := secrets[strings.TrimSpace(secretKey)]
		if !exists || strings.ContainsRune(value, '\x00') {
			return nil, errors.New("requested runtime secret is unavailable")
		}
		result[environmentKey] = value
	}
	return result, nil
}

func scriptRuntime(kind string) (string, []string, error) {
	switch kind {
	case "shell":
		if runtime.GOOS == "windows" {
			return "cmd.exe", []string{"/C"}, nil
		}
		return "/bin/sh", []string{"-c"}, nil
	case "python":
		return "python3", []string{"-c"}, nil
	case "nodejs":
		return "node", []string{"-e"}, nil
	case "php":
		return "php", []string{"-r"}, nil
	case "powershell":
		if runtime.GOOS == "windows" {
			return "powershell.exe", []string{"-NoProfile", "-NonInteractive", "-Command"}, nil
		}
		return "pwsh", []string{"-NoProfile", "-NonInteractive", "-Command"}, nil
	default:
		return "", nil, fmt.Errorf("unsupported script handler %q", kind)
	}
}

func commandAllowed(command string, allowed []string) bool {
	if len(allowed) == 0 {
		return false
	}
	for _, item := range allowed {
		item = strings.TrimSpace(item)
		if item != "" && item == command {
			return true
		}
	}
	return false
}

func processEnvironment(base []string, overrides map[string]string, task protocol.TaskSpec) []string {
	type environmentValue struct {
		key   string
		value string
	}
	values := make(map[string]environmentValue, len(base)+len(overrides))
	for _, item := range base {
		key, value, ok := strings.Cut(item, "=")
		if ok && inheritedEnvironmentKey(key) && !strings.ContainsRune(value, '\x00') {
			values[strings.ToUpper(key)] = environmentValue{key: key, value: value}
		}
	}
	for key, value := range overrides {
		if taskEnvironmentKey(key) && !strings.ContainsRune(value, '\x00') {
			values[strings.ToUpper(key)] = environmentValue{key: key, value: value}
		}
	}
	shardIndex, shardTotal, _ := taskShardCoordinates(task)
	values["VOGO_TASK_SHARD_INDEX"] = environmentValue{key: "VOGO_TASK_SHARD_INDEX", value: strconv.Itoa(shardIndex)}
	values["VOGO_TASK_SHARD_TOTAL"] = environmentValue{key: "VOGO_TASK_SHARD_TOTAL", value: strconv.Itoa(shardTotal)}
	keys := make([]string, 0, len(values))
	for key := range values {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	items := make([]string, 0, len(keys))
	for _, key := range keys {
		entry := values[key]
		items = append(items, entry.key+"="+entry.value)
	}
	return items
}

func inheritedEnvironmentKey(key string) bool {
	if !validEnvironmentKey(key) {
		return false
	}
	upper := strings.ToUpper(key)
	if strings.HasPrefix(upper, "LC_") {
		return true
	}
	switch upper {
	case "PATH", "HOME", "USER", "LOGNAME", "SHELL", "LANG", "LANGUAGE", "TZ",
		"TMP", "TEMP", "TMPDIR", "SYSTEMROOT", "WINDIR", "COMSPEC", "PATHEXT":
		return true
	default:
		return false
	}
}

func taskEnvironmentKey(key string) bool {
	if !validEnvironmentKey(key) {
		return false
	}
	upper := strings.ToUpper(key)
	return !strings.HasPrefix(upper, "VOGO_AGENT_") && !strings.HasPrefix(upper, "VOGO_TASK_")
}

func validEnvironmentKey(key string) bool {
	if key == "" || strings.ContainsAny(key, "=\x00") {
		return false
	}
	upper := strings.ToUpper(key)
	if strings.HasPrefix(upper, "DYLD_") {
		return false
	}
	switch upper {
	case "LD_PRELOAD", "LD_LIBRARY_PATH", "LD_AUDIT", "LD_DEBUG", "LD_PROFILE",
		"GCONV_PATH", "BASH_ENV", "ENV", "NODE_OPTIONS", "PYTHONPATH", "PYTHONHOME",
		"PYTHONINSPECT", "PYTHONSTARTUP", "PERL5OPT", "PERL5LIB", "RUBYOPT", "RUBYLIB":
		return false
	default:
		return true
	}
}

func exitCode(err error) int {
	if err == nil {
		return 0
	}
	var exitErr *exec.ExitError
	if errors.As(err, &exitErr) {
		return exitErr.ExitCode()
	}
	return -1
}

type streamWriter struct {
	stream string
	logger Logger
	output *boundedBuffer
}

func (w *streamWriter) Write(data []byte) (int, error) {
	w.output.Write(data)
	if w.logger != nil {
		_ = w.logger.Write(w.stream, data)
	}
	return len(data), nil
}

type boundedBuffer struct {
	mu        sync.Mutex
	buffer    bytes.Buffer
	max       int
	truncated bool
}

func newBoundedBuffer(max int) *boundedBuffer { return &boundedBuffer{max: max} }

func (b *boundedBuffer) Write(data []byte) {
	b.mu.Lock()
	defer b.mu.Unlock()
	remaining := b.max - b.buffer.Len()
	if remaining <= 0 {
		b.truncated = true
		return
	}
	if len(data) > remaining {
		data = data[:remaining]
		b.truncated = true
	}
	_, _ = b.buffer.Write(data)
}

func (b *boundedBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buffer.String()
}

func (b *boundedBuffer) Truncated() bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.truncated
}
