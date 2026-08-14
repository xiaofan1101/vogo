package identity

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"

	"vogo-agent-client/protocol"
)

var prefixPattern = regexp.MustCompile(`^[a-z][a-z0-9_-]{0,30}$`)

// LoadOrCreate returns a stable local identity. Different Agent types should
// share one machine path and use distinct per-instance Agent ID paths.
func LoadOrCreate(path, prefix string) (string, error) {
	path = strings.TrimSpace(path)
	prefix = strings.TrimSpace(prefix)
	if path == "" || !prefixPattern.MatchString(prefix) {
		return "", errors.New("Agent identity path or prefix is invalid")
	}
	if value, err := read(path); err == nil {
		return value, nil
	} else if !errors.Is(err, os.ErrNotExist) {
		return "", err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return "", fmt.Errorf("create Agent identity directory: %w", err)
	}
	random := make([]byte, 16)
	if _, err := rand.Read(random); err != nil {
		return "", fmt.Errorf("generate Agent identity: %w", err)
	}
	value := prefix + "-" + hex.EncodeToString(random)
	file, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if errors.Is(err, os.ErrExist) {
		return read(path)
	}
	if err != nil {
		return "", fmt.Errorf("create Agent identity file: %w", err)
	}
	_, writeErr := file.WriteString(value + "\n")
	if writeErr == nil {
		writeErr = file.Sync()
	}
	if closeErr := file.Close(); writeErr == nil {
		writeErr = closeErr
	}
	if writeErr != nil {
		return "", fmt.Errorf("persist Agent identity: %w", writeErr)
	}
	return value, nil
}

func read(path string) (string, error) {
	info, err := os.Lstat(path)
	if err != nil {
		return "", err
	}
	if !info.Mode().IsRegular() {
		return "", errors.New("Agent identity path must be a regular file")
	}
	if runtime.GOOS != "windows" && info.Mode().Perm()&0o077 != 0 {
		return "", errors.New("Agent identity file must not be accessible by group or other users")
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return "", fmt.Errorf("read Agent identity file: %w", err)
	}
	value := strings.TrimSpace(string(raw))
	if err := protocol.ValidateAgentID(value); err != nil {
		return "", fmt.Errorf("invalid Agent identity file: %w", err)
	}
	return value, nil
}
