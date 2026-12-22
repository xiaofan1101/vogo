package completion

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"vogo-task-agent/internal/protocol"
)

type Entry struct {
	ID            string                   `json:"id"`
	Request       protocol.CompleteRequest `json:"request"`
	Attempts      int                      `json:"attempts,omitempty"`
	NextAttemptAt time.Time                `json:"nextAttemptAt,omitempty"`
}

type Stats struct {
	Pending           int
	PendingBytes      int64
	DeadLetter        int
	DeadLetterBytes   int64
	DeadLetterEvicted uint64
}

type Outbox struct {
	dir                string
	deadLetterDir      string
	deadLetterMaxBytes int64
	pendingBytes       int64
	deadLetterEvicted  uint64
	mu                 sync.Mutex
}

const maxRecordedDeliveryAttempts = 24

func Open(dir string, deadLetterMaxBytes int64) (*Outbox, error) {
	if strings.TrimSpace(dir) == "" || deadLetterMaxBytes <= 0 {
		return nil, errors.New("completion outbox directory and positive dead-letter capacity are required")
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, fmt.Errorf("create completion outbox: %w", err)
	}
	if err := os.Chmod(dir, 0o700); err != nil {
		return nil, fmt.Errorf("secure completion outbox: %w", err)
	}
	deadLetterDir := filepath.Join(dir, "dead-letter")
	if err := os.MkdirAll(deadLetterDir, 0o700); err != nil {
		return nil, fmt.Errorf("create completion dead-letter directory: %w", err)
	}
	if err := os.Chmod(deadLetterDir, 0o700); err != nil {
		return nil, fmt.Errorf("secure completion dead-letter directory: %w", err)
	}
	for _, directory := range []string{dir, deadLetterDir} {
		temporary, err := filepath.Glob(filepath.Join(directory, "*.tmp"))
		if err != nil {
			return nil, fmt.Errorf("list temporary completion entries: %w", err)
		}
		for _, path := range temporary {
			if err = os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
				return nil, fmt.Errorf("remove temporary completion entry: %w", err)
			}
		}
	}
	outbox := &Outbox{dir: dir, deadLetterDir: deadLetterDir, deadLetterMaxBytes: deadLetterMaxBytes}
	pending, err := filepath.Glob(filepath.Join(dir, "*.json"))
	if err != nil {
		return nil, fmt.Errorf("list pending completion entries: %w", err)
	}
	for _, path := range pending {
		info, statErr := os.Stat(path)
		if statErr != nil {
			return nil, fmt.Errorf("stat pending completion entry: %w", statErr)
		}
		if err = os.Chmod(path, 0o600); err != nil {
			return nil, fmt.Errorf("secure pending completion entry: %w", err)
		}
		outbox.pendingBytes += info.Size()
	}
	if err = outbox.pruneDeadLettersLocked(); err != nil {
		return nil, err
	}
	return outbox, nil
}

func (o *Outbox) Enqueue(request protocol.CompleteRequest) (string, error) {
	o.mu.Lock()
	defer o.mu.Unlock()
	digest := sha256.Sum256([]byte(request.AttemptID + "\x00" + request.LeaseToken))
	id := hex.EncodeToString(digest[:])
	path := filepath.Join(o.dir, id+".json")
	if _, err := os.Stat(path); err == nil {
		return id, nil
	} else if !errors.Is(err, os.ErrNotExist) {
		return "", fmt.Errorf("inspect completion entry: %w", err)
	}
	if err := writeEntry(path, Entry{ID: id, Request: request}); err != nil {
		return "", err
	}
	info, err := os.Stat(path)
	if err != nil {
		return "", fmt.Errorf("stat completion entry: %w", err)
	}
	o.pendingBytes += info.Size()
	return id, nil
}

func (o *Outbox) Batch(limit int, now time.Time) ([]Entry, error) {
	o.mu.Lock()
	defer o.mu.Unlock()
	if limit <= 0 {
		return []Entry{}, nil
	}
	files, err := filepath.Glob(filepath.Join(o.dir, "*.json"))
	if err != nil {
		return nil, fmt.Errorf("list completion entries: %w", err)
	}
	sort.Strings(files)
	entries := make([]Entry, 0, min(limit, len(files)))
	for _, path := range files {
		raw, readErr := os.ReadFile(path)
		if readErr != nil {
			if quarantineErr := o.quarantineLocked(path); quarantineErr != nil {
				return nil, fmt.Errorf("read completion entry: %w; quarantine: %v", readErr, quarantineErr)
			}
			continue
		}
		var entry Entry
		if decodeErr := json.Unmarshal(raw, &entry); decodeErr != nil {
			if quarantineErr := o.quarantineLocked(path); quarantineErr != nil {
				return nil, fmt.Errorf("decode completion entry %s: %w; quarantine: %v", filepath.Base(path), decodeErr, quarantineErr)
			}
			continue
		}
		if !entry.NextAttemptAt.IsZero() && entry.NextAttemptAt.After(now) {
			continue
		}
		entries = append(entries, entry)
		if len(entries) == limit {
			break
		}
	}
	return entries, nil
}

func (o *Outbox) Fail(id string, permanent bool, now time.Time) error {
	o.mu.Lock()
	defer o.mu.Unlock()
	if err := validateID(id); err != nil {
		return err
	}
	path := filepath.Join(o.dir, id+".json")
	raw, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("read failed completion entry: %w", err)
	}
	var entry Entry
	if err = json.Unmarshal(raw, &entry); err != nil {
		return fmt.Errorf("decode failed completion entry: %w", err)
	}
	if entry.Attempts < maxRecordedDeliveryAttempts {
		entry.Attempts++
	}
	if permanent {
		entry.NextAttemptAt = time.Time{}
		deadLetterPath := filepath.Join(o.deadLetterDir, id+".json")
		if err = writeEntry(deadLetterPath, entry); err != nil {
			return err
		}
		if err = os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
			return fmt.Errorf("remove dead-lettered completion entry: %w", err)
		}
		o.pendingBytes -= int64(len(raw))
		if o.pendingBytes < 0 {
			o.pendingBytes = 0
		}
		return o.pruneDeadLettersLocked()
	}
	entry.NextAttemptAt = now.Add(deliveryBackoff(entry.Attempts))
	if err = writeEntry(path, entry); err != nil {
		return err
	}
	info, err := os.Stat(path)
	if err != nil {
		return fmt.Errorf("stat failed completion entry: %w", err)
	}
	o.pendingBytes += info.Size() - int64(len(raw))
	return nil
}

// Postpone keeps a completion pending until at without counting a failed
// delivery: the Server refused it only because the tenant is in maintenance,
// so it neither backs off nor moves towards the dead-letter directory.
func (o *Outbox) Postpone(id string, at time.Time) error {
	o.mu.Lock()
	defer o.mu.Unlock()
	if err := validateID(id); err != nil {
		return err
	}
	path := filepath.Join(o.dir, id+".json")
	raw, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("read postponed completion entry: %w", err)
	}
	var entry Entry
	if err = json.Unmarshal(raw, &entry); err != nil {
		return fmt.Errorf("decode postponed completion entry: %w", err)
	}
	entry.NextAttemptAt = at
	if err = writeEntry(path, entry); err != nil {
		return err
	}
	info, err := os.Stat(path)
	if err != nil {
		return fmt.Errorf("stat postponed completion entry: %w", err)
	}
	o.pendingBytes += info.Size() - int64(len(raw))
	return nil
}

func (o *Outbox) quarantineLocked(path string) error {
	info, err := os.Stat(path)
	if err != nil {
		return err
	}
	name := filepath.Base(path)
	target := filepath.Join(o.deadLetterDir, name)
	if _, err = os.Stat(target); err == nil {
		extension := filepath.Ext(name)
		stem := strings.TrimSuffix(name, extension)
		target = filepath.Join(o.deadLetterDir, fmt.Sprintf("%s-corrupt-%d%s", stem, time.Now().UnixNano(), extension))
	} else if !errors.Is(err, os.ErrNotExist) {
		return err
	}
	if err := os.Rename(path, target); err != nil {
		return err
	}
	if err = os.Chmod(target, 0o600); err != nil {
		return err
	}
	o.pendingBytes -= info.Size()
	if o.pendingBytes < 0 {
		o.pendingBytes = 0
	}
	return o.pruneDeadLettersLocked()
}

func (o *Outbox) Ack(id string) error {
	o.mu.Lock()
	defer o.mu.Unlock()
	if err := validateID(id); err != nil {
		return err
	}
	path := filepath.Join(o.dir, id+".json")
	info, statErr := os.Stat(path)
	if statErr != nil && !errors.Is(statErr, os.ErrNotExist) {
		return fmt.Errorf("stat completion entry: %w", statErr)
	}
	if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("remove completion entry: %w", err)
	}
	if info != nil {
		o.pendingBytes -= info.Size()
		if o.pendingBytes < 0 {
			o.pendingBytes = 0
		}
	}
	return nil
}

func (o *Outbox) PendingBytes() int64 {
	o.mu.Lock()
	defer o.mu.Unlock()
	return o.pendingBytes
}

func (o *Outbox) Stats() (Stats, error) {
	o.mu.Lock()
	defer o.mu.Unlock()
	pending, err := filepath.Glob(filepath.Join(o.dir, "*.json"))
	if err != nil {
		return Stats{}, fmt.Errorf("list pending completion entries: %w", err)
	}
	deadLetter, err := filepath.Glob(filepath.Join(o.deadLetterDir, "*.json"))
	if err != nil {
		return Stats{}, fmt.Errorf("list dead-letter completion entries: %w", err)
	}
	var deadLetterBytes int64
	for _, path := range deadLetter {
		info, statErr := os.Stat(path)
		if statErr != nil {
			return Stats{}, fmt.Errorf("stat dead-letter completion entry: %w", statErr)
		}
		deadLetterBytes += info.Size()
	}
	return Stats{Pending: len(pending), PendingBytes: o.pendingBytes, DeadLetter: len(deadLetter), DeadLetterBytes: deadLetterBytes, DeadLetterEvicted: o.deadLetterEvicted}, nil
}

func (o *Outbox) pruneDeadLettersLocked() error {
	files, err := filepath.Glob(filepath.Join(o.deadLetterDir, "*.json"))
	if err != nil {
		return fmt.Errorf("list completion dead-letter entries: %w", err)
	}
	type fileState struct {
		path    string
		size    int64
		modTime time.Time
	}
	states := make([]fileState, 0, len(files))
	var total int64
	for _, path := range files {
		info, statErr := os.Stat(path)
		if statErr != nil {
			return fmt.Errorf("stat completion dead-letter entry: %w", statErr)
		}
		if err = os.Chmod(path, 0o600); err != nil {
			return fmt.Errorf("secure completion dead-letter entry: %w", err)
		}
		states = append(states, fileState{path: path, size: info.Size(), modTime: info.ModTime()})
		total += info.Size()
	}
	sort.Slice(states, func(left, right int) bool {
		if states[left].modTime.Equal(states[right].modTime) {
			return states[left].path < states[right].path
		}
		return states[left].modTime.Before(states[right].modTime)
	})
	for total > o.deadLetterMaxBytes && len(states) > 0 {
		oldest := states[0]
		states = states[1:]
		if err = os.Remove(oldest.path); err != nil && !errors.Is(err, os.ErrNotExist) {
			return fmt.Errorf("evict oldest completion dead-letter entry: %w", err)
		}
		total -= oldest.size
		o.deadLetterEvicted++
	}
	return nil
}

func writeEntry(path string, entry Entry) error {
	raw, err := json.Marshal(entry)
	if err != nil {
		return fmt.Errorf("encode completion entry: %w", err)
	}
	raw = append(raw, '\n')
	temporary := path + ".tmp"
	if err = os.WriteFile(temporary, raw, 0o600); err != nil {
		return fmt.Errorf("write completion entry: %w", err)
	}
	if err = os.Rename(temporary, path); err != nil {
		_ = os.Remove(temporary)
		return fmt.Errorf("commit completion entry: %w", err)
	}
	return nil
}

func validateID(id string) error {
	if len(id) != sha256.Size*2 || filepath.Base(id) != id {
		return errors.New("invalid completion entry id")
	}
	if _, err := hex.DecodeString(id); err != nil {
		return errors.New("invalid completion entry id")
	}
	return nil
}

func deliveryBackoff(attempts int) time.Duration {
	backoff := time.Second
	for i := 1; i < attempts && backoff < 5*time.Minute; i++ {
		backoff *= 2
	}
	if backoff > 5*time.Minute {
		return 5 * time.Minute
	}
	return backoff
}
