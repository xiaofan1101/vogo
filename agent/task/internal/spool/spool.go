package spool

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"vogo-task-agent/internal/protocol"
)

var ErrEntryTooLarge = errors.New("log entry exceeds spool capacity")

type Entry struct {
	ID    string            `json:"id"`
	Chunk protocol.LogChunk `json:"chunk"`
}

type Store struct {
	dir                string
	deadLetterDir      string
	maxBytes           int64
	deadLetterMaxBytes int64
	mu                 sync.Mutex
	size               int64
	dropped            uint64
	deadLetterEvicted  uint64
	counter            atomic.Uint64
}

type Stats struct {
	ActiveItems     int
	ActiveBytes     int64
	DeadLetterItems int
	DeadLetterBytes int64
}

func Open(dir string, maxBytes, deadLetterMaxBytes int64) (*Store, error) {
	if strings.TrimSpace(dir) == "" || maxBytes <= 0 || deadLetterMaxBytes <= 0 {
		return nil, errors.New("spool directory and positive active/dead-letter capacities are required")
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, fmt.Errorf("create spool directory: %w", err)
	}
	if err := os.Chmod(dir, 0o700); err != nil {
		return nil, fmt.Errorf("secure spool directory: %w", err)
	}
	deadLetterDir := filepath.Join(filepath.Dir(filepath.Clean(dir)), "spool-dead-letter")
	if err := os.MkdirAll(deadLetterDir, 0o700); err != nil {
		return nil, fmt.Errorf("create spool dead-letter directory: %w", err)
	}
	if err := os.Chmod(deadLetterDir, 0o700); err != nil {
		return nil, fmt.Errorf("secure spool dead-letter directory: %w", err)
	}
	store := &Store{dir: dir, deadLetterDir: deadLetterDir, maxBytes: maxBytes, deadLetterMaxBytes: deadLetterMaxBytes}
	if err := store.pruneDeadLettersLocked(); err != nil {
		return nil, err
	}
	temporary, err := filepath.Glob(filepath.Join(dir, "*.tmp"))
	if err != nil {
		return nil, fmt.Errorf("list temporary spool entries: %w", err)
	}
	for _, path := range temporary {
		if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
			return nil, fmt.Errorf("remove temporary spool entry: %w", err)
		}
	}
	files, err := store.filesLocked()
	if err != nil {
		return nil, err
	}
	for _, path := range files {
		info, statErr := os.Stat(path)
		if statErr != nil {
			return nil, fmt.Errorf("stat spool entry: %w", statErr)
		}
		if err := os.Chmod(path, 0o600); err != nil {
			return nil, fmt.Errorf("secure spool entry: %w", err)
		}
		store.size += info.Size()
	}
	for store.size > store.maxBytes && len(files) > 0 {
		oldest := files[0]
		files = files[1:]
		info, err := os.Stat(oldest)
		if err != nil {
			return nil, fmt.Errorf("stat oversized spool entry: %w", err)
		}
		if err := os.Remove(oldest); err != nil {
			return nil, fmt.Errorf("evict oversized spool entry: %w", err)
		}
		store.size -= info.Size()
		store.dropped++
	}
	return store, nil
}

func (s *Store) Enqueue(chunk protocol.LogChunk) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	id := fmt.Sprintf("%020d-%020d", time.Now().UnixNano(), s.counter.Add(1))
	raw, err := json.Marshal(Entry{ID: id, Chunk: chunk})
	if err != nil {
		return "", fmt.Errorf("encode spool entry: %w", err)
	}
	raw = append(raw, '\n')
	if int64(len(raw)) > s.maxBytes {
		return "", ErrEntryTooLarge
	}
	files, err := s.filesLocked()
	if err != nil {
		return "", err
	}
	for s.size+int64(len(raw)) > s.maxBytes && len(files) > 0 {
		oldest := files[0]
		files = files[1:]
		info, statErr := os.Stat(oldest)
		if statErr == nil {
			s.size -= info.Size()
		}
		if removeErr := os.Remove(oldest); removeErr != nil && !errors.Is(removeErr, os.ErrNotExist) {
			return "", fmt.Errorf("evict spool entry: %w", removeErr)
		}
		s.dropped++
	}
	path := filepath.Join(s.dir, id+".json")
	temp := path + ".tmp"
	if err := os.WriteFile(temp, raw, 0o600); err != nil {
		return "", fmt.Errorf("write spool entry: %w", err)
	}
	if err := os.Rename(temp, path); err != nil {
		_ = os.Remove(temp)
		return "", fmt.Errorf("commit spool entry: %w", err)
	}
	s.size += int64(len(raw))
	return id, nil
}

func (s *Store) Batch(limit int) ([]Entry, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if limit <= 0 {
		return []Entry{}, nil
	}
	files, err := s.filesLocked()
	if err != nil {
		return nil, err
	}
	entries := make([]Entry, 0, min(limit, len(files)))
	for _, path := range files {
		raw, readErr := os.ReadFile(path)
		if readErr != nil {
			if quarantineErr := s.quarantineLocked(path); quarantineErr != nil {
				return nil, fmt.Errorf("read spool entry: %w; quarantine: %v", readErr, quarantineErr)
			}
			continue
		}
		var entry Entry
		if decodeErr := json.Unmarshal(raw, &entry); decodeErr != nil {
			if quarantineErr := s.quarantineLocked(path); quarantineErr != nil {
				return nil, fmt.Errorf("decode spool entry %s: %w; quarantine: %v", filepath.Base(path), decodeErr, quarantineErr)
			}
			continue
		}
		entries = append(entries, entry)
		if len(entries) == limit {
			break
		}
	}
	return entries, nil
}

func (s *Store) quarantineLocked(path string) error {
	info, err := os.Stat(path)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	target := filepath.Join(s.deadLetterDir, filepath.Base(path))
	if err = os.Rename(path, target); err != nil {
		return err
	}
	if err = os.Chmod(target, 0o600); err != nil {
		return err
	}
	if info != nil {
		s.size -= info.Size()
		if s.size < 0 {
			s.size = 0
		}
	}
	s.dropped++
	return s.pruneDeadLettersLocked()
}

func (s *Store) Ack(ids []string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, id := range ids {
		if id == "" || filepath.Base(id) != id {
			return errors.New("invalid spool entry id")
		}
		path := filepath.Join(s.dir, id+".json")
		info, err := os.Stat(path)
		if err != nil {
			if errors.Is(err, os.ErrNotExist) {
				continue
			}
			return fmt.Errorf("stat acknowledged spool entry: %w", err)
		}
		if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
			return fmt.Errorf("remove acknowledged spool entry: %w", err)
		}
		s.size -= info.Size()
		if s.size < 0 {
			s.size = 0
		}
	}
	return nil
}

// DeadLetter removes a permanently rejected batch from the active queue while
// retaining its contents for operator inspection.
func (s *Store) DeadLetter(ids []string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, id := range ids {
		if id == "" || filepath.Base(id) != id {
			return errors.New("invalid spool entry id")
		}
	}
	for _, id := range ids {
		path := filepath.Join(s.dir, id+".json")
		if _, err := os.Stat(path); err != nil {
			if errors.Is(err, os.ErrNotExist) {
				continue
			}
			return fmt.Errorf("stat rejected spool entry: %w", err)
		}
		if err := s.quarantineLocked(path); err != nil {
			return fmt.Errorf("dead-letter rejected spool entry: %w", err)
		}
	}
	return nil
}

func (s *Store) Size() int64 {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.size
}

func (s *Store) Dropped() uint64 {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.dropped
}

func (s *Store) DeadLetterEvicted() uint64 {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.deadLetterEvicted
}

func (s *Store) Stats() (Stats, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	active, err := s.filesLocked()
	if err != nil {
		return Stats{}, err
	}
	deadLetters, err := filepath.Glob(filepath.Join(s.deadLetterDir, "*.json"))
	if err != nil {
		return Stats{}, fmt.Errorf("list spool dead-letter entries: %w", err)
	}
	var deadLetterBytes int64
	for _, path := range deadLetters {
		info, statErr := os.Stat(path)
		if statErr != nil {
			return Stats{}, fmt.Errorf("stat spool dead-letter entry: %w", statErr)
		}
		deadLetterBytes += info.Size()
	}
	return Stats{
		ActiveItems: len(active), ActiveBytes: s.size,
		DeadLetterItems: len(deadLetters), DeadLetterBytes: deadLetterBytes,
	}, nil
}

func (s *Store) pruneDeadLettersLocked() error {
	files, err := filepath.Glob(filepath.Join(s.deadLetterDir, "*.json"))
	if err != nil {
		return fmt.Errorf("list spool dead-letter entries: %w", err)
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
			return fmt.Errorf("stat spool dead-letter entry: %w", statErr)
		}
		if err = os.Chmod(path, 0o600); err != nil {
			return fmt.Errorf("secure spool dead-letter entry: %w", err)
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
	for total > s.deadLetterMaxBytes && len(states) > 0 {
		oldest := states[0]
		states = states[1:]
		if err = os.Remove(oldest.path); err != nil && !errors.Is(err, os.ErrNotExist) {
			return fmt.Errorf("evict oldest spool dead-letter entry: %w", err)
		}
		total -= oldest.size
		s.deadLetterEvicted++
	}
	return nil
}

func (s *Store) filesLocked() ([]string, error) {
	items, err := filepath.Glob(filepath.Join(s.dir, "*.json"))
	if err != nil {
		return nil, fmt.Errorf("list spool entries: %w", err)
	}
	sort.Strings(items)
	return items, nil
}
