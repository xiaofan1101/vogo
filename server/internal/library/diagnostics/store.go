package diagnostics

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"io"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/encoding/gjson"
	"github.com/gogf/gf/v2/os/gtime"

	"vogo/internal/dao"
	"vogo/internal/library/i18n"
	"vogo/internal/library/pgmodel"
	"vogo/internal/library/tenancy"
	"vogo/internal/model/do"
	"vogo/internal/model/entity"
)

var (
	// ErrNotFound 表示记录或文件不存在（已删除或已过期清理）。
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

// cleanupBatch 是清理过期采集时一个事务删除的采集数（连同它们的分片）。
const cleanupBatch = 100

var idPattern = regexp.MustCompile(`^[0-9]{1,19}$`)

// Store 是诊断采集的记录和结果文件，存在 PostgreSQL：记录在 diagnostic_capture，打包的 zip 按 ChunkBytes 切片存在
// diagnostic_capture_chunk。所有 Server 节点共用：在哪个节点发起、Agent 的诊断通道连在哪个节点、在哪个节点下载都一样。
// 改记录的操作在事务里先锁住这一行。
type Store struct{}

// DefaultStore 是诊断采集的存储。
var DefaultStore = &Store{}

// ValidID 判断编号格式（雪花编号）。
func ValidID(id string) bool {
	return idPattern.MatchString(id)
}

func parseID(id string) (int64, error) {
	if !ValidID(id) {
		return 0, ErrNotFound
	}
	value, err := strconv.ParseInt(id, 10, 64)
	if err != nil || value <= 0 {
		return 0, ErrNotFound
	}
	return value, nil
}

func (s *Store) withTenant(ctx context.Context, tenantID string, fn func(ctx context.Context, tx gdb.TX) error) error {
	return tenancy.WithTenantContext(ctx, tenantID, fn)
}

func captureModel(ctx context.Context, tx gdb.TX) *gdb.Model {
	return tx.Model(dao.DiagnosticCapture.Table()).Ctx(ctx)
}

func chunkModel(ctx context.Context, tx gdb.TX) *gdb.Model {
	return tx.Model(dao.DiagnosticCaptureChunk.Table()).Ctx(ctx)
}

func timeOrNil(value *time.Time) *gtime.Time {
	if value == nil || value.IsZero() {
		return nil
	}
	return gtime.New(*value)
}

func timeFrom(value *gtime.Time) time.Time {
	if value == nil {
		return time.Time{}
	}
	return value.Time.UTC()
}

func optionalTime(value *gtime.Time) *time.Time {
	if value == nil || value.IsZero() {
		return nil
	}
	result := value.Time.UTC()
	return &result
}

func recordFromRow(row entity.DiagnosticCapture) Record {
	record := Record{
		ID: strconv.FormatInt(row.Id, 10), TenantID: row.TenantId, TargetType: TargetType(row.TargetType),
		TargetID: row.TargetId, TargetName: row.TargetName, Seconds: row.Seconds, Status: Status(row.Status),
		ErrorKey: row.ErrorKey, ErrorText: row.ErrorText, Size: row.Size, SHA256: row.Sha256,
		Received: row.ReceivedBytes, NextSeq: row.NextSeq, CreatedBy: row.CreatedBy,
		CreatedAt: timeFrom(row.CreatedAt), StartedAt: optionalTime(row.StartedAt),
		FinishedAt: optionalTime(row.FinishedAt), Deadline: timeFrom(row.Deadline),
	}
	if row.ProfileTypes != nil {
		for _, value := range row.ProfileTypes.Array() {
			if text, ok := value.(string); ok {
				record.ProfileTypes = append(record.ProfileTypes, ProfileType(text))
			}
		}
	}
	if row.ErrorParams != nil {
		if params := row.ErrorParams.Map(); len(params) > 0 {
			record.ErrorParams = i18n.Params(params)
		}
	}
	return record
}

func profileTypesJSON(types []ProfileType) *gjson.Json {
	values := make([]string, 0, len(types))
	for _, profileType := range types {
		values = append(values, string(profileType))
	}
	return gjson.New(values)
}

func errorParamsJSON(params i18n.Params) *gjson.Json {
	if params == nil {
		params = i18n.Params{}
	}
	return gjson.New(map[string]any(params))
}

// Create 写入一条新的采集记录；记录的创建时间以数据库写入时间为准。
func (s *Store) Create(ctx context.Context, record Record) error {
	id, err := parseID(record.ID)
	if err != nil {
		return err
	}
	return s.withTenant(ctx, record.TenantID, func(txCtx context.Context, tx gdb.TX) error {
		_, err := captureModel(txCtx, tx).Data(do.DiagnosticCapture{
			Id: id, TenantId: record.TenantID, TargetType: string(record.TargetType), TargetId: record.TargetID,
			TargetName: record.TargetName, ProfileTypes: profileTypesJSON(record.ProfileTypes), Seconds: record.Seconds,
			Status: string(record.Status), ErrorParams: errorParamsJSON(record.ErrorParams),
			Deadline: gtime.New(record.Deadline), CreatedBy: record.CreatedBy,
		}).Insert()
		return err
	})
}

// loadTx 读一条记录；lock 为 true 时锁住这一行直到事务结束。
func loadTx(ctx context.Context, tx gdb.TX, tenantID string, id int64, lock bool) (Record, error) {
	model := captureModel(ctx, tx).Where(do.DiagnosticCapture{Id: id, TenantId: tenantID})
	if lock {
		model = model.LockUpdate()
	}
	var row entity.DiagnosticCapture
	if err := model.Scan(&row); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return Record{}, ErrNotFound
		}
		return Record{}, err
	}
	if row.Id == 0 {
		return Record{}, ErrNotFound
	}
	return recordFromRow(row), nil
}

// Load 读取一条采集记录。
func (s *Store) Load(ctx context.Context, tenantID, id string) (Record, error) {
	captureID, err := parseID(id)
	if err != nil {
		return Record{}, err
	}
	var record Record
	err = s.withTenant(ctx, tenantID, func(txCtx context.Context, tx gdb.TX) error {
		record, err = loadTx(txCtx, tx, tenantID, captureID, false)
		return err
	})
	return record, err
}

// saveTx 把记录里会变的字段写回。
func saveTx(ctx context.Context, tx gdb.TX, record Record) error {
	id, err := parseID(record.ID)
	if err != nil {
		return err
	}
	_, err = captureModel(ctx, tx).Where(do.DiagnosticCapture{Id: id, TenantId: record.TenantID}).Data(do.DiagnosticCapture{
		Status: string(record.Status), ErrorKey: record.ErrorKey, ErrorParams: errorParamsJSON(record.ErrorParams),
		ErrorText: record.ErrorText, Size: record.Size, Sha256: record.SHA256, ReceivedBytes: record.Received,
		NextSeq: record.NextSeq, StartedAt: timeOrNil(record.StartedAt), FinishedAt: timeOrNil(record.FinishedAt),
	}).Update()
	return err
}

// Update 锁住记录，交给 change 修改后写回；change 返回错误时不写。
func (s *Store) Update(ctx context.Context, tenantID, id string, change func(*Record) error) (Record, error) {
	captureID, err := parseID(id)
	if err != nil {
		return Record{}, err
	}
	var record Record
	err = s.withTenant(ctx, tenantID, func(txCtx context.Context, tx gdb.TX) error {
		record, err = loadTx(txCtx, tx, tenantID, captureID, true)
		if err != nil {
			return err
		}
		if err = change(&record); err != nil {
			return err
		}
		return saveTx(txCtx, tx, record)
	})
	return record, err
}

// List 返回租户最近的 MaxListed 条采集记录（不含文件内容），新的在前。
func (s *Store) List(ctx context.Context, tenantID string) ([]Record, error) {
	var rows []entity.DiagnosticCapture
	err := s.withTenant(ctx, tenantID, func(txCtx context.Context, tx gdb.TX) error {
		columns := dao.DiagnosticCapture.Columns()
		return captureModel(txCtx, tx).Where(do.DiagnosticCapture{TenantId: tenantID}).
			OrderDesc(columns.CreatedAt).OrderDesc(columns.Id).Limit(MaxListed).Scan(&rows)
	})
	if err != nil {
		return nil, err
	}
	records := make([]Record, 0, len(rows))
	for _, row := range rows {
		records = append(records, recordFromRow(row))
	}
	return records, nil
}

func deleteChunksTx(ctx context.Context, tx gdb.TX, tenantID string, captureIDs ...int64) error {
	if len(captureIDs) == 0 {
		return nil
	}
	_, err := chunkModel(ctx, tx).Where(do.DiagnosticCaptureChunk{TenantId: tenantID}).
		WhereIn(dao.DiagnosticCaptureChunk.Columns().CaptureId, captureIDs).Delete()
	return err
}

// Delete 删除记录和结果文件；已经不存在的视为删除成功。
func (s *Store) Delete(ctx context.Context, tenantID, id string) error {
	captureID, err := parseID(id)
	if err != nil {
		return nil
	}
	return s.withTenant(ctx, tenantID, func(txCtx context.Context, tx gdb.TX) error {
		if err := deleteChunksTx(txCtx, tx, tenantID, captureID); err != nil {
			return err
		}
		_, err := captureModel(txCtx, tx).Where(do.DiagnosticCapture{Id: captureID, TenantId: tenantID}).Delete()
		return err
	})
}

// writeChunksTx 把整个 zip 按 ChunkBytes 切片写进分片表（先删掉已有的分片）。
func writeChunksTx(ctx context.Context, tx gdb.TX, tenantID string, captureID int64, data []byte) error {
	if err := deleteChunksTx(ctx, tx, tenantID, captureID); err != nil {
		return err
	}
	for seq, start := 0, 0; start < len(data); seq, start = seq+1, start+ChunkBytes {
		end := min(start+ChunkBytes, len(data))
		if _, err := chunkModel(ctx, tx).Data(do.DiagnosticCaptureChunk{
			TenantId: tenantID, CaptureId: captureID, Seq: seq, Data: data[start:end],
		}).Insert(); err != nil {
			return err
		}
	}
	return nil
}

// readChunksTx 按序号拼出结果文件；分片不连续时报 ErrNotFound。
func readChunksTx(ctx context.Context, tx gdb.TX, tenantID string, captureID int64) ([]byte, error) {
	var chunks []entity.DiagnosticCaptureChunk
	columns := dao.DiagnosticCaptureChunk.Columns()
	if err := chunkModel(ctx, tx).Where(do.DiagnosticCaptureChunk{TenantId: tenantID, CaptureId: captureID}).
		OrderAsc(columns.Seq).Scan(&chunks); err != nil {
		return nil, err
	}
	var buffer bytes.Buffer
	for index, chunk := range chunks {
		if chunk.Seq != index {
			return nil, ErrNotFound
		}
		buffer.Write(chunk.Data)
	}
	if buffer.Len() == 0 {
		return nil, ErrNotFound
	}
	return buffer.Bytes(), nil
}

// completeTx 存下结果文件并把记录改成已完成。
func completeTx(ctx context.Context, tx gdb.TX, record Record, data []byte, checksum string) error {
	captureID, err := parseID(record.ID)
	if err != nil {
		return err
	}
	if err = writeChunksTx(ctx, tx, record.TenantID, captureID, data); err != nil {
		return err
	}
	now := time.Now().UTC()
	record.Status, record.Size, record.SHA256, record.FinishedAt = StatusDone, int64(len(data)), checksum, &now
	record.Received, record.NextSeq = 0, 0
	return saveTx(ctx, tx, record)
}

// WriteBundle 把采集结果存下并把记录改成已完成，超过上限时报 ErrFileTooLarge。write 负责写出 zip 内容（Server 自己采集时用）。
func (s *Store) WriteBundle(ctx context.Context, tenantID, id string, write func(io.Writer) error) error {
	captureID, err := parseID(id)
	if err != nil {
		return err
	}
	var buffer bytes.Buffer
	hasher := sha256.New()
	limited := &limitWriter{writer: io.MultiWriter(&buffer, hasher), remaining: MaxFileBytes}
	if err = write(limited); err != nil {
		return err
	}
	checksum := hex.EncodeToString(hasher.Sum(nil))
	return s.withTenant(ctx, tenantID, func(txCtx context.Context, tx gdb.TX) error {
		record, err := loadTx(txCtx, tx, tenantID, captureID, true)
		if err != nil {
			return err
		}
		return completeTx(txCtx, tx, record, buffer.Bytes(), checksum)
	})
}

// AppendChunk 追加 Agent 回传的一片：序号必须是下一片，记录必须在采集中，总大小不能超过上限。
func (s *Store) AppendChunk(ctx context.Context, tenantID, id string, seq int, data []byte) error {
	captureID, err := parseID(id)
	if err != nil {
		return err
	}
	return s.withTenant(ctx, tenantID, func(txCtx context.Context, tx gdb.TX) error {
		record, err := loadTx(txCtx, tx, tenantID, captureID, true)
		if err != nil {
			return err
		}
		if record.DisplayStatus(time.Now()) != StatusCollecting || seq != record.NextSeq {
			return ErrChunkOutOfOrder
		}
		if record.Received+int64(len(data)) > MaxFileBytes {
			return ErrFileTooLarge
		}
		if seq == 0 {
			// 重新开始回传（Agent 重试）时清掉上一次留下的分片。
			if err = deleteChunksTx(txCtx, tx, tenantID, captureID); err != nil {
				return err
			}
		}
		if _, err = chunkModel(txCtx, tx).Data(do.DiagnosticCaptureChunk{
			TenantId: tenantID, CaptureId: captureID, Seq: seq, Data: data,
		}).Insert(); err != nil {
			return err
		}
		record.Received += int64(len(data))
		record.NextSeq++
		return saveTx(txCtx, tx, record)
	})
}

// FinishUpload 核对 Agent 回传的文件大小、摘要和内容，一致时改成已完成；记录必须在采集中且没过期限。
// 核对不通过时删掉已收到的分片并返回 ErrChecksumMismatch 或 ErrInvalidBundle，由调用方记失败原因。
func (s *Store) FinishUpload(ctx context.Context, tenantID, id string, size int64, checksum string) error {
	captureID, err := parseID(id)
	if err != nil {
		return err
	}
	var mismatch error
	err = s.withTenant(ctx, tenantID, func(txCtx context.Context, tx gdb.TX) error {
		record, err := loadTx(txCtx, tx, tenantID, captureID, true)
		if err != nil {
			return err
		}
		if record.DisplayStatus(time.Now()) != StatusCollecting {
			return ErrChunkOutOfOrder
		}
		data, err := readChunksTx(txCtx, tx, tenantID, captureID)
		if errors.Is(err, ErrNotFound) {
			data, err = nil, nil
		}
		if err != nil {
			return err
		}
		sum := sha256.Sum256(data)
		actual := hex.EncodeToString(sum[:])
		switch {
		case int64(len(data)) != size || !strings.EqualFold(actual, checksum):
			mismatch = ErrChecksumMismatch
		case !bundleHolds(data, record.ProfileTypes):
			mismatch = ErrInvalidBundle
		default:
			return completeTx(txCtx, tx, record, data, actual)
		}
		return deleteChunksTx(txCtx, tx, tenantID, captureID)
	})
	if err != nil {
		return err
	}
	return mismatch
}

// Fail 把记录改成失败并删掉回传了一半的文件；已经完成或失败的不改。reason 是按编码记的失败原因，
// errorText 是附带的原文（采集报错、Agent 报回的原因）。
func (s *Store) Fail(ctx context.Context, tenantID, id string, reason i18n.Message, errorText string) error {
	captureID, err := parseID(id)
	if err != nil {
		return err
	}
	return s.withTenant(ctx, tenantID, func(txCtx context.Context, tx gdb.TX) error {
		record, err := loadTx(txCtx, tx, tenantID, captureID, true)
		if err != nil {
			return err
		}
		if record.Status == StatusDone || record.Status == StatusFailed {
			return nil
		}
		if err = deleteChunksTx(txCtx, tx, tenantID, captureID); err != nil {
			return err
		}
		now := time.Now().UTC()
		record.Status, record.FinishedAt = StatusFailed, &now
		record.ErrorKey, record.ErrorParams, record.ErrorText = reason.Key, reason.Params, errorText
		record.Received, record.NextSeq = 0, 0
		return saveTx(txCtx, tx, record)
	})
}

// ReadBundle 读出一次已完成采集的 zip。
func (s *Store) ReadBundle(ctx context.Context, tenantID, id string) ([]byte, error) {
	captureID, err := parseID(id)
	if err != nil {
		return nil, err
	}
	var data []byte
	err = s.withTenant(ctx, tenantID, func(txCtx context.Context, tx gdb.TX) error {
		data, err = readChunksTx(txCtx, tx, tenantID, captureID)
		return err
	})
	return data, err
}

// Cleanup 删除创建超过 Retention 的采集（连同结果文件），返回删除的采集数。每个租户分批删除，每批一个事务。
// 跳过维护中的租户（可能正在恢复数据，恢复事务锁着这些行），维护结束后下一轮再删。
func (s *Store) Cleanup(ctx context.Context, now time.Time) (int, error) {
	var tenants []entity.Tenant
	if err := pgmodel.Public(ctx, dao.Tenant).Fields(dao.Tenant.Columns().Id).Scan(&tenants); err != nil {
		return 0, err
	}
	maintenance, err := tenancy.LoadMaintenanceTenants(ctx)
	if err != nil {
		return 0, err
	}
	cutoff := gtime.New(now.Add(-Retention))
	removed := 0
	var errs []error
	for _, tenant := range tenants {
		if maintenance.Has(tenant.Id) {
			continue
		}
		for ctx.Err() == nil {
			count, err := s.cleanupBatch(ctx, tenant.Id, cutoff)
			if err != nil {
				errs = append(errs, err)
				break
			}
			removed += count
			if count < cleanupBatch {
				break
			}
		}
	}
	return removed, errors.Join(errs...)
}

func (s *Store) cleanupBatch(ctx context.Context, tenantID string, cutoff *gtime.Time) (int, error) {
	var ids []int64
	err := s.withTenant(ctx, tenantID, func(txCtx context.Context, tx gdb.TX) error {
		columns := dao.DiagnosticCapture.Columns()
		values, err := captureModel(txCtx, tx).Fields(columns.Id).Where(do.DiagnosticCapture{TenantId: tenantID}).
			WhereLT(columns.CreatedAt, cutoff).OrderAsc(columns.CreatedAt).Limit(cleanupBatch).Array()
		if err != nil {
			return err
		}
		for _, value := range values {
			ids = append(ids, value.Int64())
		}
		if len(ids) == 0 {
			return nil
		}
		if err = deleteChunksTx(txCtx, tx, tenantID, ids...); err != nil {
			return err
		}
		_, err = captureModel(txCtx, tx).Where(do.DiagnosticCapture{TenantId: tenantID}).WhereIn(columns.Id, ids).Delete()
		return err
	})
	return len(ids), err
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

// OpenProfile 从一次采集的结果文件里读出一种剖析；包里没有这种剖析时报 ErrNotFound。
func (s *Store) OpenProfile(ctx context.Context, tenantID, id string, profileType ProfileType) ([]byte, error) {
	data, err := s.ReadBundle(ctx, tenantID, id)
	if err != nil {
		return nil, err
	}
	archive, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return nil, err
	}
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
func bundleHolds(data []byte, types []ProfileType) bool {
	archive, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return false
	}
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
