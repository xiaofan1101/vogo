package executor

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"vogo-task-agent/internal/config"
	"vogo-task-agent/internal/protocol"
	"vogo-task-agent/scripts"
)

// 只在测试程序里登记的 Go 脚本：异常退出、不理会取消。
func init() {
	scripts.RegisterGo(scripts.Spec{Name: "test_panic", Description: "test"}, func(context.Context, scripts.GoInput) error {
		panic("boom")
	})
	scripts.RegisterGo(scripts.Spec{Name: "test_block", Description: "test"}, func(context.Context, scripts.GoInput) error {
		<-blockRelease
		return nil
	})
}

var blockRelease = make(chan struct{})

type recordingLogger struct {
	mu     sync.Mutex
	buffer bytes.Buffer
}

func (l *recordingLogger) Write(_ string, data []byte) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.buffer.Write(data)
	return nil
}

func (l *recordingLogger) String() string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.buffer.String()
}

func testScriptOptions(t *testing.T) ScriptOptions {
	t.Helper()
	root := t.TempDir()
	return ScriptOptions{
		PythonInterpreter: config.DefaultPythonInterpreter,
		WorkspaceRoot:     filepath.Join(root, "workspace"), StateRoot: filepath.Join(root, "state"),
		MaxOutputBytes: 4096, KillGrace: 100 * time.Millisecond,
	}
}

func requirePython(t *testing.T) {
	t.Helper()
	if err := validateInterpreter(config.DefaultPythonInterpreter); err != nil {
		t.Skipf("Python interpreter is unavailable: %v", err)
	}
}

func scriptTask(t *testing.T, attemptID string, payload any) protocol.TaskSpec {
	t.Helper()
	raw, err := json.Marshal(payload)
	if err != nil {
		t.Fatal(err)
	}
	return protocol.TaskSpec{ExecutionID: "11", JobID: "22", AttemptID: attemptID, AttemptNo: 1, Payload: raw}
}

func newTestScriptHandler(t *testing.T, kind string, options ScriptOptions) *scriptHandler {
	t.Helper()
	handler, err := newScriptHandler(kind, options)
	if err != nil {
		t.Fatal(err)
	}
	return handler
}

func TestPythonScriptGetsParamsOnStdinAndMasksEncryptedValues(t *testing.T) {
	requirePython(t)
	options := testScriptOptions(t)
	handler := newTestScriptHandler(t, scripts.TypePython, options)
	logger := &recordingLogger{}
	result := handler.Run(context.Background(), scriptTask(t, "101", ScriptPayload{
		Script:       "example_echo",
		Params:       map[string]any{"message": "hello", "repeat": 2, "password": "s3cret-value"},
		SecretParams: []string{"password"},
	}), logger)
	if result.Error != "" || result.ExitCode != 0 {
		t.Fatalf("built-in Python script failed: %#v", result)
	}
	if strings.Count(result.Output, "hello") != 2 || !strings.Contains(result.Output, "password=******") {
		t.Fatalf("script output does not show the params and the mask: %q", result.Output)
	}
	if strings.Contains(result.Output, "s3cret") || strings.Contains(logger.String(), "s3cret") {
		t.Fatalf("encrypted param leaked: output=%q log=%q", result.Output, logger.String())
	}
	if _, err := os.Stat(filepath.Join(options.WorkspaceRoot, "101")); !os.IsNotExist(err) {
		t.Fatalf("the execution directory must be removed after the run: %v", err)
	}
	if info, err := os.Stat(filepath.Join(options.StateRoot, "python", "example_echo")); err != nil || !info.IsDir() {
		t.Fatalf("the script's state directory was not created: %v", err)
	}
}

func TestPythonScriptFailureIsReportedWithStderr(t *testing.T) {
	requirePython(t)
	handler := newTestScriptHandler(t, scripts.TypePython, testScriptOptions(t))
	result := handler.Run(context.Background(), scriptTask(t, "102", ScriptPayload{
		Script: "example_echo", Params: map[string]any{"message": "x", "fail": true},
	}), DiscardLogger{})
	if result.ExitCode != 1 || result.Error == "" || !strings.Contains(result.Output, "failed on request") {
		t.Fatalf("a failing script must report its exit code and stderr: %#v", result)
	}
}

func TestScriptEnvironmentDoesNotInheritTheAgentEnvironment(t *testing.T) {
	t.Setenv("VOGO_TEST_AGENT_SECRET", "agent-only")
	t.Setenv("PYTHONPATH", "/tmp/attacker")
	environment := strings.Join(scriptEnvironment("/work"), "\n")
	for _, leaked := range []string{"VOGO_TEST_AGENT_SECRET", "agent-only", "PYTHONPATH"} {
		if strings.Contains(environment, leaked) {
			t.Fatalf("script environment inherited %q from the Agent: %s", leaked, environment)
		}
	}
}

func TestScriptHandlerRejectsCommandsOutsideTheScriptContract(t *testing.T) {
	handler := newTestScriptHandler(t, scripts.TypeGo, testScriptOptions(t))
	for name, payload := range map[string]string{
		"unknown script":         `{"script":"rm_everything"}`,
		"path as script":         `{"script":"../example_echo"}`,
		"undeclared param":       `{"script":"example_echo","params":{"message":"x","command":"id"}}`,
		"missing required param": `{"script":"example_echo","params":{}}`,
		"wrong param type":       `{"script":"example_echo","params":{"message":1}}`,
		"out of range":           `{"script":"example_echo","params":{"message":"x","repeat":11}}`,
		"fractional integer":     `{"script":"example_echo","params":{"message":"x","repeat":1.5}}`,
		"too long":               `{"script":"example_echo","params":{"message":"` + strings.Repeat("x", 201) + `"}}`,
		"unknown payload field":  `{"script":"example_echo","params":{"message":"x"},"code":"print(1)"}`,
		"secret is not a string": `{"script":"example_echo","params":{"message":"x","fail":false},"secretParams":["fail"]}`,
		"secret is not declared": `{"script":"example_echo","params":{"message":"x"},"secretParams":["token"]}`,
		"trailing data":          `{"script":"example_echo","params":{"message":"x"}} {}`,
	} {
		t.Run(name, func(t *testing.T) {
			task := protocol.TaskSpec{AttemptID: "103", Payload: json.RawMessage(payload)}
			if result := handler.Run(context.Background(), task, DiscardLogger{}); result.Error == "" {
				t.Fatalf("payload was accepted: %#v", result)
			}
		})
	}
}

func TestLocalScriptsSettingNarrowsWhatTheServerCanStart(t *testing.T) {
	options := testScriptOptions(t)
	options.Scripts = []string{"go/test_panic"}
	handler := newTestScriptHandler(t, scripts.TypeGo, options)
	if catalog := handler.Catalog(); len(catalog) != 1 || catalog[0].Name != "test_panic" {
		t.Fatalf("catalog must only report locally enabled scripts: %#v", catalog)
	}
	result := handler.Run(context.Background(), scriptTask(t, "104", ScriptPayload{
		Script: "example_echo", Params: map[string]any{"message": "x"},
	}), DiscardLogger{})
	if result.Error == "" {
		t.Fatal("a built-in script outside scripts.enabled was started")
	}
	options.Scripts = []string{"go/not_built_in"}
	if _, err := newScriptHandler(scripts.TypeGo, options); err == nil {
		t.Fatal("scripts.enabled naming a script that is not built in must fail startup")
	}
}

func TestGoScriptRunsInProcessAndMasksEncryptedValues(t *testing.T) {
	handler := newTestScriptHandler(t, scripts.TypeGo, testScriptOptions(t))
	result := handler.Run(context.Background(), scriptTask(t, "105", ScriptPayload{
		Script: "example_echo", Params: map[string]any{"message": "hello", "password": "go-secret"}, SecretParams: []string{"password"},
	}), DiscardLogger{})
	if result.Error != "" || !strings.Contains(result.Output, "hello") || !strings.Contains(result.Output, "password=******") ||
		strings.Contains(result.Output, "go-secret") {
		t.Fatalf("unexpected Go script result: %#v", result)
	}
}

func TestGoScriptPanicFailsOnlyThatExecution(t *testing.T) {
	handler := newTestScriptHandler(t, scripts.TypeGo, testScriptOptions(t))
	result := handler.Run(context.Background(), scriptTask(t, "106", ScriptPayload{Script: "test_panic"}), DiscardLogger{})
	if result.Error == "" || !strings.Contains(result.Error, "panicked") {
		t.Fatalf("a panicking Go script must fail its execution: %#v", result)
	}
}

func TestGoScriptIgnoringCancellationStillReleasesTheSlot(t *testing.T) {
	options := testScriptOptions(t)
	handler := newTestScriptHandler(t, scripts.TypeGo, options)
	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()
	started := time.Now()
	result := handler.Run(ctx, scriptTask(t, "107", ScriptPayload{Script: "test_block"}), DiscardLogger{})
	if time.Since(started) > 2*time.Second || result.Error == "" {
		t.Fatalf("a Go script that ignores cancellation must time out after the kill grace: took=%s result=%#v", time.Since(started), result)
	}
	workDir := filepath.Join(options.WorkspaceRoot, "107")
	if _, err := os.Stat(workDir); err != nil {
		t.Fatalf("the execution directory must stay while the script is still running: %v", err)
	}
	close(blockRelease)
	deadline := time.Now().Add(2 * time.Second)
	for {
		if _, err := os.Stat(workDir); os.IsNotExist(err) {
			return
		}
		if time.Now().After(deadline) {
			t.Fatal("the execution directory must be removed once the script returns")
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func TestExecutionDirectoryIsNamedByTheAttemptID(t *testing.T) {
	handler := newTestScriptHandler(t, scripts.TypeGo, testScriptOptions(t))
	for _, attemptID := range []string{"", "0", "../../etc", "01", "1/2"} {
		result := handler.Run(context.Background(), scriptTask(t, attemptID, ScriptPayload{
			Script: "example_echo", Params: map[string]any{"message": "x"},
		}), DiscardLogger{})
		if result.Error == "" {
			t.Fatalf("attempt id %q was used as a directory name", attemptID)
		}
	}
}

func TestCleanWorkspaceRemovesLeftoverExecutionDirectories(t *testing.T) {
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "42", "nested"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "43"), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := CleanWorkspace(root); err != nil {
		t.Fatal(err)
	}
	if entries, _ := os.ReadDir(root); len(entries) != 0 {
		t.Fatalf("leftover execution directories remain: %v", entries)
	}
	if err := CleanWorkspace(filepath.Join(root, "missing")); err != nil {
		t.Fatalf("a missing workspace is not an error: %v", err)
	}
}

func TestPythonInterpreterMustBeAnAbsoluteExecutable(t *testing.T) {
	options := testScriptOptions(t)
	directory := t.TempDir()
	notExecutable := filepath.Join(directory, "python3")
	if err := os.WriteFile(notExecutable, []byte(""), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, interpreter := range []string{"python3", filepath.Join(directory, "missing"), directory, notExecutable} {
		options.PythonInterpreter = interpreter
		if _, err := newScriptHandler(scripts.TypePython, options); err == nil {
			t.Fatalf("interpreter %q was accepted", interpreter)
		}
	}
}

func TestMaskedWriterMasksValuesSplitAcrossWrites(t *testing.T) {
	var output bytes.Buffer
	writer := newMasker([]string{"secret", "", "secretive"}).Writer(&output)
	for _, part := range []string{"a sec", "ret b secr", "etive c se"} {
		if _, err := writer.Write([]byte(part)); err != nil {
			t.Fatal(err)
		}
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	if got := output.String(); got != "a ****** b ****** c se" {
		t.Fatalf("unexpected masked output: %q", got)
	}
	if _, err := writer.Write([]byte("secret after close")); err != nil || strings.Contains(output.String(), "after close") {
		t.Fatalf("writes after close must be dropped: %q", output.String())
	}
}
