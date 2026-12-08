package diagnostics

import (
	"archive/zip"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"

	"vogo/internal/library/datadir"
	"vogo/internal/library/i18n"
)

var (
	// ErrNotFound 表示记录或文件不存在（已删除、已过期清理，或在别的实例的数据目录里）。
	ErrNotFound = errors.New("diagnostics: record not found")
	// ErrFileTooLarge 表示剖析文件超过 MaxFileBytes。
	ErrFileTooLarge = errors.New("diagnostics: profile exceeds the size limit")
	// ErrChunkOutOfOrder 表示 Agent 回传的分片序号不对，或记录不在采集中、已过期限。
	ErrChunkOutOfOrder = errors.New("diagnostics: unexpected chunk")
	// ErrChecksumMismatch 表示收到的文件大小或摘要与 Agent 报的不一致。
	ErrChecksumMismatch = errors.New("diagnostics: received profile does not match its checksum")
	// ErrInvalidBundle 表示 Agent 传回的不是 zip，或包里的剖析与所选类型不一致。
	ErrInvalidBundle = errors.New("diagnostics: received bundle does not hold the selected profiles")
)

// bundleSuffix 是已完成的采集打包文件的后缀。
const bundleSuffix = ".zip"

var (
	idPattern     = regexp.MustCompile(`^[0-9]{1,20}$`)
	tenantPattern = regexp.MustCompile(`^[A-Za-z0-9_-]{1,64}$`)
)

// Store 是数据目录下的诊断文件：每个租户一个目录，每次采集一个说明（<编号>.json）和一个打包的剖析文件（<编号>.zip），
// 回传中的文件是 <编号>.part。同一进程里对说明的读改写加锁；不同实例只处理各自负责的那一步，不会同时改同一条。
type Store struct {
	root func() string
	mu   sync.Mutex
}

// DefaultStore 是数据目录下 diagnostics/ 的诊断文件。
var DefaultStore = NewStore(func() string { return datadir.Path(datadir.Diagnostics) })

// NewStore 返回以 root 为根目录的诊断文件；测试用临时目录。
func NewStore(root func() string) *Store {
	return &Store{root: root}
}

// ValidID 判断编号格式（雪花编号），防止拼出目录外的路径。
func ValidID(id string) bool {
	return idPattern.MatchString(id)
}

func (s *Store) dir(tenantID string) (string, error) {
	if !tenantPattern.MatchString(tenantID) {
		return "", fmt.Errorf("diagnostics: invalid tenant %q", tenantID)
	}
	return filepath.Join(s.root(), tenantID), nil
}

func (s *Store) path(tenantID, id, suffix string) (string, error) {
	if !ValidID(id) {
		return "", ErrNotFound
	}
	dir, err := s.dir(tenantID)
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, id+suffix), nil
}

// BundlePath 返回已完成的采集打包文件（zip）的路径。
func (s *Store) BundlePath(tenantID, id string) (string, error) {
	return s.path(tenantID, id, bundleSuffix)
}

// Create 写入一条新的采集说明。
func (s *Store) Create(record Record) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	dir, err := s.dir(record.TenantID)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	return s.writeRecord(record)
}

// writeRecord 先写临时文件再改名，读的一方不会读到写了一半的说明。
func (s *Store) writeRecord(record Record) error {
	path, err := s.path(record.TenantID, record.ID, ".json")
	if err != nil {
		return err
	}
	data, err := json.Marshal(record)
	if err != nil {
		return err
	}
	temp := path + ".tmp"
	if err := os.WriteFile(temp, data, 0o600); err != nil {
		return err
	}
	return os.Rename(temp, path)
}

// Load 读取一条采集说明。
func (s *Store) Load(tenantID, id string) (Record, error) {
	path, err := s.path(tenantID, id, ".json")
	if err != nil {
		return Record{}, err
	}
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return Record{}, ErrNotFound
	}
	if err != nil {
		return Record{}, err
	}
	var record Record
	if err := json.Unmarshal(data, &record); err != nil {
		return Record{}, err
	}
	if record.ID != id || record.TenantID != tenantID {
		return Record{}, ErrNotFound
	}
	return record, nil
}

// Update 读出说明，交给 change 修改后写回；change 返回错误时不写。
func (s *Store) Update(tenantID, id string, change func(*Record) error) (Record, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	record, err := s.Load(tenantID, id)
	if err != nil {
		return Record{}, err
	}
	if err := change(&record); err != nil {
		return Record{}, err
	}
	return record, s.writeRecord(record)
}

// List 返回租户的全部采集说明，新的在前；目录不存在时为空。
func (s *Store) List(tenantID string) ([]Record, error) {
	dir, err := s.dir(tenantID)
	if err != nil {
		return nil, err
	}
	entries, err := os.ReadDir(dir)
	if errors.Is(err, os.ErrNotExist) {
		return []Record{}, nil
	}
	if err != nil {
		return nil, err
	}
	records := make([]Record, 0, len(entries))
	for _, entry := range entries {
		id, ok := strings.CutSuffix(entry.Name(), ".json")
		if !ok || entry.IsDir() || !ValidID(id) {
			continue
		}
		record, err := s.Load(tenantID, id)
		if err != nil {
			continue
		}
		records = append(records, record)
	}
	sort.Slice(records, func(i, j int) bool { return records[i].CreatedAt.After(records[j].CreatedAt) })
	return records, nil
}

// Delete 删除说明和剖析文件（含回传中的临时文件）；已经不存在的视为删除成功。
func (s *Store) Delete(tenantID, id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, suffix := range []string{bundleSuffix, ".part", ".json"} {
		path, err := s.path(tenantID, id, suffix)
		if err != nil {
			return err
		}
		if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
	}
	return nil
}

// WriteBundle 把采集结果写进打包文件并把说明改成已完成：先写临时文件，超过上限时报 ErrFileTooLarge。
// write 负责写出 zip 内容（Server 自己采集时用）。
func (s *Store) WriteBundle(tenantID, id string, write func(io.Writer) error) error {
	part, err := s.path(tenantID, id, ".part")
	if err != nil {
		return err
	}
	file, err := os.OpenFile(part, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	hasher := sha256.New()
	limited := &limitWriter{writer: io.MultiWriter(file, hasher), remaining: MaxFileBytes}
	writeErr := write(limited)
	closeErr := file.Close()
	if err := errors.Join(writeErr, closeErr); err != nil {
		_ = os.Remove(part)
		return err
	}
	return s.complete(tenantID, id, part, limited.written, hex.EncodeToString(hasher.Sum(nil)))
}

// AppendChunk 追加 Agent 回传的一片：序号必须是下一片，记录必须在采集中，总大小不能超过上限。
func (s *Store) AppendChunk(tenantID, id string, seq int, data []byte) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	record, err := s.Load(tenantID, id)
	if err != nil {
		return err
	}
	if record.DisplayStatus(time.Now()) != StatusCollecting || seq != record.NextSeq {
		return ErrChunkOutOfOrder
	}
	if record.Received+int64(len(data)) > MaxFileBytes {
		return ErrFileTooLarge
	}
	part, err := s.path(tenantID, id, ".part")
	if err != nil {
		return err
	}
	flags := os.O_CREATE | os.O_WRONLY | os.O_APPEND
	if seq == 0 {
		flags = os.O_CREATE | os.O_WRONLY | os.O_TRUNC
	}
	file, err := os.OpenFile(part, flags, 0o600)
	if err != nil {
		return err
	}
	if _, err := file.Write(data); err != nil {
		_ = file.Close()
		return err
	}
	if err := file.Close(); err != nil {
		return err
	}
	record.Received += int64(len(data))
	record.NextSeq++
	return s.writeRecord(record)
}

// FinishUpload 核对 Agent 回传的文件大小和摘要，一致时改成已完成；记录必须在采集中且没过期限。
func (s *Store) FinishUpload(tenantID, id string, size int64, checksum string) error {
	record, err := s.Load(tenantID, id)
	if err != nil {
		return err
	}
	if record.DisplayStatus(time.Now()) != StatusCollecting {
		return ErrChunkOutOfOrder
	}
	part, err := s.path(tenantID, id, ".part")
	if err != nil {
		return err
	}
	file, err := os.Open(part)
	if err != nil {
		return ErrChecksumMismatch
	}
	hasher := sha256.New()
	written, copyErr := io.Copy(hasher, file)
	_ = file.Close()
	actual := hex.EncodeToString(hasher.Sum(nil))
	if copyErr != nil || written != size || !strings.EqualFold(actual, checksum) {
		_ = os.Remove(part)
		return ErrChecksumMismatch
	}
	if !bundleHolds(part, record.ProfileTypes) {
		_ = os.Remove(part)
		return ErrInvalidBundle
	}
	return s.complete(tenantID, id, part, size, actual)
}

func (s *Store) complete(tenantID, id, part string, size int64, checksum string) error {
	final, err := s.path(tenantID, id, bundleSuffix)
	if err != nil {
		return err
	}
	if err := os.Rename(part, final); err != nil {
		return err
	}
	now := time.Now()
	_, err = s.Update(tenantID, id, func(record *Record) error {
		record.Status, record.Size, record.SHA256, record.FinishedAt = StatusDone, size, checksum, &now
		record.Received, record.NextSeq = 0, 0
		return nil
	})
	return err
}

// Fail 把说明改成失败并删掉回传了一半的文件；已经完成或失败的不改。reason 是按编码记的失败原因，
// errorText 是附带的原文（采集报错、Agent 报回的原因）。
func (s *Store) Fail(tenantID, id string, reason i18n.Message, errorText string) error {
	if part, err := s.path(tenantID, id, ".part"); err == nil {
		_ = os.Remove(part)
	}
	now := time.Now()
	_, err := s.Update(tenantID, id, func(record *Record) error {
		if record.Status == StatusDone || record.Status == StatusFailed {
			return nil
		}
		record.Status, record.FinishedAt = StatusFailed, &now
		record.ErrorKey, record.ErrorParams, record.ErrorText = reason.Key, reason.Params, errorText
		return nil
	})
	return err
}

// Cleanup 删除创建超过 Retention 的说明和文件，以及没有说明的残留文件；返回删除的采集数。
func (s *Store) Cleanup(now time.Time) (int, error) {
	tenants, err := os.ReadDir(s.root())
	if errors.Is(err, os.ErrNotExist) {
		return 0, nil
	}
	if err != nil {
		return 0, err
	}
	removed := 0
	var errs []error
	for _, tenant := range tenants {
		if !tenant.IsDir() || !tenantPattern.MatchString(tenant.Name()) {
			continue
		}
		dir := filepath.Join(s.root(), tenant.Name())
		entries, err := os.ReadDir(dir)
		if err != nil {
			errs = append(errs, err)
			continue
		}
		for _, entry := range entries {
			info, err := entry.Info()
			if err != nil || entry.IsDir() || now.Sub(info.ModTime()) < Retention {
				continue
			}
			id, _, _ := strings.Cut(entry.Name(), ".")
			if !ValidID(id) {
				continue
			}
			err = os.Remove(filepath.Join(dir, entry.Name()))
			if err != nil && !errors.Is(err, os.ErrNotExist) {
				errs = append(errs, err)
				continue
			}
			if err == nil && strings.HasSuffix(entry.Name(), ".json") {
				removed++
			}
		}
	}
	return removed, errors.Join(errs...)
}

// limitWriter 写满 remaining 后报 ErrFileTooLarge。
type limitWriter struct {
	writer    io.Writer
	remaining int64
	written   int64
}

func (w *limitWriter) Write(data []byte) (int, error) {
	if int64(len(data)) > w.remaining {
		return 0, ErrFileTooLarge
	}
	n, err := w.writer.Write(data)
	w.remaining -= int64(n)
	w.written += int64(n)
	return n, err
}

// OpenProfile 从一次采集的打包文件里读出一种剖析；包里没有这种剖析时报 ErrNotFound。
func (s *Store) OpenProfile(tenantID, id string, profileType ProfileType) ([]byte, error) {
	path, err := s.BundlePath(tenantID, id)
	if err != nil {
		return nil, err
	}
	archive, err := zip.OpenReader(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	defer archive.Close()
	for _, entry := range archive.File {
		if entry.Name != profileType.EntryName() {
			continue
		}
		if entry.UncompressedSize64 > uint64(MaxFileBytes) {
			return nil, ErrFileTooLarge
		}
		reader, err := entry.Open()
		if err != nil {
			return nil, err
		}
		defer reader.Close()
		return io.ReadAll(io.LimitReader(reader, MaxFileBytes))
	}
	return nil, ErrNotFound
}

// bundleHolds 判断 zip 里恰好是所选的几种剖析，每种一个文件。
func bundleHolds(path string, types []ProfileType) bool {
	archive, err := zip.OpenReader(path)
	if err != nil {
		return false
	}
	defer archive.Close()
	expected := make(map[string]bool, len(types))
	for _, profileType := range types {
		expected[profileType.EntryName()] = true
	}
	if len(archive.File) != len(expected) {
		return false
	}
	for _, entry := range archive.File {
		if !expected[entry.Name] {
			return false
		}
		delete(expected, entry.Name)
	}
	return true
}
