// Package processcheck runs opt-in fault drills against disposable databases.
package processcheck

import (
	"errors"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"testing"
	"time"

	"vogo/internal/test/pgtest"
)

const EnabledEnv = "VOGO_RUN_PROCESS_TESTS"

// Require rejects ordinary databases before starting or killing any worker.
func Require(t *testing.T, enabledEnv string) {
	t.Helper()
	if os.Getenv(enabledEnv) != "1" {
		t.Skip("set " + enabledEnv + "=1 for disposable-database runtime drills")
	}
	u, err := url.Parse(os.Getenv(pgtest.PostgresDSNEnv))
	if err != nil || os.Getenv(pgtest.RunDBTestsEnv) != "1" || !regexp.MustCompile(`^/vogo_deleted_test_[a-zA-Z0-9_]+$`).MatchString(u.Path) {
		t.Fatal("runtime drills require an explicitly enabled disposable PostgreSQL database")
	}
}

type Worker struct {
	cmd  *exec.Cmd
	done chan struct{}
	err  error
}

// Start launches only this package's named test helper. Cleanup kills and waits
// for that exact child; it never finds processes by name or touches a service.
func Start(t *testing.T, helper, application string, env map[string]string) *Worker {
	t.Helper()
	Require(t, EnabledEnv)
	executable, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	u, err := url.Parse(os.Getenv(pgtest.PostgresDSNEnv))
	if err != nil {
		t.Fatal("invalid test database URL")
	}
	query := u.Query()
	query.Set("application_name", application)
	u.RawQuery = query.Encode()
	cmd := exec.Command(executable, "-test.run=^"+regexp.QuoteMeta(helper)+"$", "-test.v", "-test.timeout=2m")
	// 子进程始终只持有受限账号。测试分区的清理由父进程负责。
	cmd.Env = append(os.Environ(), pgtest.PostgresDSNEnv+"="+u.String(), pgtest.PartitionCleanupDSNEnv+"=")
	for key, value := range env {
		cmd.Env = append(cmd.Env, key+"="+value)
	}
	logPath := filepath.Join(t.TempDir(), "worker.log")
	output, err := os.OpenFile(logPath, os.O_CREATE|os.O_WRONLY, 0o600)
	if err != nil {
		t.Fatal(err)
	}
	cmd.Stdout, cmd.Stderr = output, output
	if err = cmd.Start(); err != nil {
		_ = output.Close()
		t.Fatal(err)
	}
	w := &Worker{cmd: cmd, done: make(chan struct{})}
	go func() {
		w.err = cmd.Wait()
		_ = output.Close()
		close(w.done)
	}()
	t.Cleanup(func() {
		select {
		case <-w.done:
		default:
			_ = cmd.Process.Kill()
			<-w.done
		}
		if t.Failed() {
			raw, _ := os.ReadFile(logPath)
			t.Logf("worker diagnostics: %s", raw)
		}
	})
	return w
}

func (w *Worker) Kill(t *testing.T) {
	t.Helper()
	if err := w.cmd.Process.Kill(); err != nil {
		t.Fatalf("kill owned worker: %v", err)
	}
	<-w.done
	var exit *exec.ExitError
	if !errors.As(w.err, &exit) || exit.ExitCode() != -1 {
		t.Fatalf("worker did not terminate by signal: %v", w.err)
	}
}

func Wait(t *testing.T, limit time.Duration, description string, ready func() (bool, error)) {
	t.Helper()
	deadline := time.Now().Add(limit)
	for {
		ok, err := ready()
		if err != nil {
			t.Fatalf("%s: %v", description, err)
		}
		if ok {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("timeout waiting for %s", description)
		}
		time.Sleep(50 * time.Millisecond)
	}
}

func WaitFile(t *testing.T, path string) {
	t.Helper()
	Wait(t, 15*time.Second, filepath.Base(path), func() (bool, error) {
		_, err := os.Stat(path)
		if os.IsNotExist(err) {
			return false, nil
		}
		return err == nil, err
	})
}
