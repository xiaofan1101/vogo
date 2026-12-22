package backup

import (
	"archive/zip"
	"bytes"
	"compress/flate"
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"hash"
	"hash/crc32"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/errors/gerror"
	"github.com/gogf/gf/v2/frame/g"

	"vogo/internal/library/datadir"
	"vogo/internal/library/resourceguard"
	"vogo/internal/library/tenancy"
)

// 人工备份和删除前归档按批断点续做（2026-12-16 维护人定：有的表几千万行，失败一次从头来不行，每 5000 行记一次断点）。
// 备份只在租户维护期间做，数据不变，所以不用一个长快照事务：每批在自己的短事务里按主键往后取 5000 行（backupBatchRows），
// 压缩后追加到这张表的片段文件，落盘后把断点（做到哪一行的主键、行数、片段长度、CRC32 和 sha256 的中间状态）记到
// tenant_backup_record.progress。中断后下一次尝试从断点接着做：做完的表直接用原来的片段，做到一半的表把断点以前的部分复制到
// 自己的片段文件再接着写（不和可能还没停下的上一次尝试共用文件）。全部表做完后把片段原样拼成 zip（每个片段就是这个表文件的
// Deflate 数据，不再压缩一遍），格式和 backup_archive.go 说的一样。成功或最终失败后删掉片段。

// backupCheckpointVersion 是断点格式的版本；对不上时从头做。
const backupCheckpointVersion = 1

// backupCheckpoint 是一次备份的断点。Tables 按备份读表的顺序，只含已经开始的表。
type backupCheckpoint struct {
	Version   int                     `json:"version"`
	CreatedAt string                  `json:"createdAt"`
	Tables    []backupTableCheckpoint `json:"tables"`
}

// backupTableCheckpoint 是一张表的断点：Part 是片段文件（相对备份目录），Compressed 是片段里有效的字节数，Size、CRC32 是解压后的
// 长度和 CRC32，Digest 在做完前是 sha256 的中间状态（base64），做完后是最终的十六进制值；LastKey 是最后写出的一行的主键。
type backupTableCheckpoint struct {
	Schema     string   `json:"schema"`
	Name       string   `json:"name"`
	Part       string   `json:"part"`
	Rows       int64    `json:"rows"`
	Size       int64    `json:"size"`
	Compressed int64    `json:"compressed"`
	CRC32      uint32   `json:"crc32"`
	Digest     string   `json:"digest"`
	LastKey    []string `json:"lastKey"`
	Done       bool     `json:"done"`
}

// parseBackupCheckpoint 读出记录上的断点；没有、版本不对或表的顺序和现在的不一致（中间改过表结构）时从头做。
func parseBackupCheckpoint(raw string, sources []backupTableSource, now time.Time) backupCheckpoint {
	fresh := backupCheckpoint{Version: backupCheckpointVersion, CreatedAt: now.UTC().Format(time.RFC3339)}
	var checkpoint backupCheckpoint
	if strings.TrimSpace(raw) == "" || json.Unmarshal([]byte(raw), &checkpoint) != nil || checkpoint.Version != backupCheckpointVersion ||
		checkpoint.CreatedAt == "" || len(checkpoint.Tables) > len(sources) {
		return fresh
	}
	for i, table := range checkpoint.Tables {
		if table.Schema != sources[i].schema || table.Name != sources[i].name || (i < len(checkpoint.Tables)-1 && !table.Done) {
			return fresh
		}
	}
	return checkpoint
}

// backupPartsDir 是一条备份记录的片段目录：在备份文件旁边，按尝试分子目录。
func backupPartsDir(job tenantBackupExportJob) string {
	return filepath.Join(filepath.Dir(job.path), job.id+".parts")
}

// writeTenantBackupResumable 按断点做完一次备份尝试，写出 job.path 上的 zip，返回文件大小。
func (s *TenantBackupService) writeTenantBackupResumable(ctx context.Context, job tenantBackupExportJob, now time.Time) (int64, error) {
	if err := ensureTenantLiveForBackup(ctx, job.tenantId); err != nil {
		return 0, err
	}
	sources, err := tenantArchiveTables()
	if err != nil {
		return 0, err
	}
	checkpoint := parseBackupCheckpoint(job.progress, sources, now)
	attemptDir := filepath.Join(backupPartsDir(job), fmt.Sprintf("attempt-%d", job.attempt))
	if err := os.MkdirAll(attemptDir, 0o700); err != nil {
		return 0, err
	}
	save := func() error { return saveBackupCheckpoint(ctx, job, checkpoint) }
	for i, source := range sources {
		if i == len(checkpoint.Tables) {
			checkpoint.Tables = append(checkpoint.Tables, backupTableCheckpoint{Schema: source.schema, Name: source.name})
		}
		if checkpoint.Tables[i].Done {
			continue
		}
		part := filepath.Join(attemptDir, fmt.Sprintf("%03d-%s.deflate", i, source.qualified()))
		if err := backupTableResumable(ctx, job.tenantId, source, &checkpoint.Tables[i], part, save); err != nil {
			return 0, err
		}
	}
	return assembleBackupArchive(ctx, job, checkpoint, now)
}

// ensureTenantLiveForBackup 核对租户存在、没有删除：删除后的租户不再备份。
func ensureTenantLiveForBackup(ctx context.Context, tenantId string) error {
	return readTenantSnapshotTx(ctx, tenantId, func(context.Context, gdb.TX) error { return nil })
}

// saveBackupCheckpoint 把断点记到备份记录上；只认这次尝试的租约，租约已被别的执行者接手时报 errTenantBackupLeaseLost，这次尝试停下。
func saveBackupCheckpoint(ctx context.Context, job tenantBackupExportJob, checkpoint backupCheckpoint) error {
	raw, err := json.Marshal(checkpoint)
	if err != nil {
		return err
	}
	return tenantBackupChangedOne(g.DB().Exec(ctx, `UPDATE public.tenant_backup_record SET progress = $1::jsonb, updated_at = NOW()
		WHERE id = $2 AND tenant_id = $3 AND status = 'running' AND lease_token = $4 AND attempts = $5`,
		string(raw), job.id, job.tenantId, job.lease, job.attempt))
}

// backupTablePart 是一张表正在写的片段：压缩后写进文件，同时算解压后的长度、CRC32 和 sha256。
type backupTablePart struct {
	file       *os.File
	compressor *flate.Writer
	digest     hash.Hash
	state      *backupTableCheckpoint
}

// openBackupTablePart 新建这次尝试的片段文件；断点在表中间时先把原来片段里断点以前的部分复制过来，恢复 sha256 的中间状态。
func openBackupTablePart(state *backupTableCheckpoint, path string) (*backupTablePart, error) {
	file, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return nil, err
	}
	part := &backupTablePart{file: file, digest: sha256.New(), state: state}
	if err := part.resume(); err != nil {
		_ = file.Close()
		return nil, err
	}
	if part.compressor, err = flate.NewWriter(file, flate.DefaultCompression); err != nil {
		_ = file.Close()
		return nil, err
	}
	relative, err := filepath.Rel(datadir.Path(datadir.Backups), path)
	if err != nil {
		_ = file.Close()
		return nil, err
	}
	state.Part = relative
	return part, nil
}

func (p *backupTablePart) resume() error {
	if p.state.Compressed == 0 {
		*p.state = backupTableCheckpoint{Schema: p.state.Schema, Name: p.state.Name}
		return nil
	}
	previous, err := openBackupPartFile(p.state.Part)
	if err != nil {
		return err
	}
	defer previous.Close()
	if _, err := io.CopyN(p.file, previous, p.state.Compressed); err != nil {
		return err
	}
	saved, err := base64.StdEncoding.DecodeString(p.state.Digest)
	if err != nil {
		return err
	}
	return p.digest.(encoding.BinaryUnmarshaler).UnmarshalBinary(saved)
}

// openBackupPartFile 打开断点里记的片段文件，先确认它在备份目录内（路径来自数据库）。
func openBackupPartFile(relative string) (*os.File, error) {
	root := datadir.Path(datadir.Backups)
	path, err := validateTenantBackupDownloadPath(root, filepath.Join(root, relative))
	if err != nil {
		return nil, err
	}
	return os.Open(path)
}

// writeRow 写一行（和 backupTableWriter.writeRow 一样：json 列原文里的换行先压紧）。
func (p *backupTablePart) writeRow(line []byte) error {
	if bytes.IndexByte(line, '\n') >= 0 {
		var compact bytes.Buffer
		if err := json.Compact(&compact, line); err != nil {
			return err
		}
		line = compact.Bytes()
	}
	for _, chunk := range [][]byte{line, {'\n'}} {
		if _, err := p.compressor.Write(chunk); err != nil {
			return err
		}
		p.digest.Write(chunk)
		p.state.CRC32 = crc32.Update(p.state.CRC32, crc32.IEEETable, chunk)
		p.state.Size += int64(len(chunk))
	}
	p.state.Rows++
	return nil
}

// checkpoint 把这一批落盘（压缩器刷到字节边界、文件同步），记下片段长度和 sha256 的中间状态；done 时写完压缩流的结尾。
func (p *backupTablePart) checkpoint(done bool) error {
	var err error
	if done {
		err = p.compressor.Close()
	} else {
		err = p.compressor.Flush()
	}
	if err == nil {
		err = p.file.Sync()
	}
	if err != nil {
		return err
	}
	if p.state.Compressed, err = p.file.Seek(0, io.SeekCurrent); err != nil {
		return err
	}
	p.state.Done = done
	if done {
		p.state.Digest = hex.EncodeToString(p.digest.Sum(nil))
		return nil
	}
	saved, err := p.digest.(encoding.BinaryMarshaler).MarshalBinary()
	p.state.Digest = base64.StdEncoding.EncodeToString(saved)
	return err
}

// backupCheckpointHook 在一张表每记完一次断点后调用，返回报错时这次尝试停下（测试里模拟一次尝试做到一半中断）。正式运行时为空。
var backupCheckpointHook func(table string, state backupTableCheckpoint) error

// backupTableResumable 从断点接着备份一张表：每批先查磁盘，取一批、写进片段、落盘、记断点，直到取不满一批。
func backupTableResumable(ctx context.Context, tenantId string, source backupTableSource, state *backupTableCheckpoint, path string, save func() error) error {
	keys, err := primaryKeyColumns(ctx, tenantId, source)
	if err != nil {
		return err
	}
	part, err := openBackupTablePart(state, path)
	if err != nil {
		return err
	}
	defer part.file.Close()
	heartbeat := backupHeartbeatFrom(ctx)
	for {
		if err := ctx.Err(); err != nil {
			return err
		}
		if err := resourceguard.EnsureDiskSpace(datadir.Path(datadir.Backups)); err != nil {
			return err
		}
		fetched, err := fetchBackupBatch(ctx, tenantId, source, keys, part)
		if err != nil {
			return err
		}
		done := fetched < backupBatchRows
		if err := part.checkpoint(done); err != nil {
			return err
		}
		heartbeat.mark()
		if err := save(); err != nil {
			return err
		}
		if backupCheckpointHook != nil {
			if err := backupCheckpointHook(source.name, *state); err != nil {
				return err
			}
		}
		if done {
			return nil
		}
	}
}

// backupKeyColumn 是主键的一列：带引号的列名和 SQL 类型名。
type backupKeyColumn struct {
	Name string `json:"name"`
	Type string `json:"type"`
}

// primaryKeyColumns 读出表的主键列（按主键里的顺序）；备份按主键往后翻页，没有主键的表不能断点续做。
func primaryKeyColumns(ctx context.Context, tenantId string, source backupTableSource) ([]backupKeyColumn, error) {
	var keys []backupKeyColumn
	err := readTenantBatchTx(ctx, tenantId, func(ctx context.Context, tx gdb.TX) error {
		return tx.GetScan(&keys, `SELECT quote_ident(a.attname) AS name, format_type(a.atttypid, a.atttypmod) AS type
			  FROM pg_index i
			 CROSS JOIN LATERAL unnest(i.indkey) WITH ORDINALITY AS k(attnum, ord)
			  JOIN pg_attribute a ON a.attrelid = i.indrelid AND a.attnum = k.attnum
			 WHERE i.indrelid = $1::regclass AND i.indisprimary
			 ORDER BY k.ord`, source.qualified())
	})
	if err == nil && len(keys) == 0 {
		err = gerror.Newf("备份表 %s 没有主键，不能按批断点续做", source.qualified())
	}
	return keys, err
}

// readTenantBatchTx 开一个只读短事务、进入租户的数据范围，读一批。
func readTenantBatchTx(ctx context.Context, tenantId string, read func(ctx context.Context, tx gdb.TX) error) error {
	return g.DB().TransactionWithOptions(ctx, gdb.TxOptions{Propagation: gdb.PropagationRequiresNew, ReadOnly: true}, func(ctx context.Context, tx gdb.TX) error {
		if err := tenancy.SetTenantScopeTx(ctx, tx, tenantId); err != nil {
			return err
		}
		return read(ctx, tx)
	})
}

// fetchBackupBatch 在一个短事务里按主键取断点之后的一批（backupBatchRows 行），逐行写进片段，记下最后一行的主键，返回取到的行数。
func fetchBackupBatch(ctx context.Context, tenantId string, source backupTableSource, keys []backupKeyColumn, part *backupTablePart) (int, error) {
	names := make([]string, len(keys))
	for i, key := range keys {
		names[i] = "t." + key.Name
	}
	order := strings.Join(names, ", ")
	args := []any{tenantId}
	after := ""
	if last := part.state.LastKey; len(last) == len(keys) {
		params := make([]string, len(keys))
		for i, key := range keys {
			args = append(args, last[i])
			params[i] = fmt.Sprintf("$%d::%s", len(args), key.Type)
		}
		after = fmt.Sprintf(" AND (%s) > (%s)", order, strings.Join(params, ", "))
	}
	query := fmt.Sprintf(`SELECT row_to_json(t)::text, json_build_array(%[1]s)::text FROM %[2]s t
		WHERE t.%[3]s = $1%[4]s ORDER BY %[1]s LIMIT %[5]d`, order, source.qualified(), source.tenantColumn, after, backupBatchRows)
	fetched := 0
	err := readTenantBatchTx(ctx, tenantId, func(ctx context.Context, tx gdb.TX) error {
		rows, err := tx.GetSqlTX().QueryContext(ctx, query, args...)
		if err != nil {
			return err
		}
		defer rows.Close()
		var line, key sql.RawBytes
		for rows.Next() {
			if err := rows.Scan(&line, &key); err != nil {
				return err
			}
			if err := part.writeRow(line); err != nil {
				return err
			}
			if part.state.LastKey, err = backupKeyValues(key); err != nil {
				return err
			}
			fetched++
		}
		return rows.Err()
	})
	return fetched, err
}

// backupKeyValues 把 json_build_array 写出的主键值转成文字，下一批按它往后取（数字保留原样，不经过浮点数）。
func backupKeyValues(raw []byte) ([]string, error) {
	var values []any
	if err := decodeRestoreJSON(raw, &values); err != nil {
		return nil, err
	}
	result := make([]string, len(values))
	for i, value := range values {
		if value == nil {
			return nil, errors.New("备份表的主键值为空")
		}
		result[i] = fmt.Sprint(value)
	}
	return result, nil
}

// assembleBackupArchive 把做完的片段原样拼成备份 zip（每个片段就是表文件的 Deflate 数据，CRC32 和长度已经算好），最后写 manifest。
func assembleBackupArchive(ctx context.Context, job tenantBackupExportJob, checkpoint backupCheckpoint, now time.Time) (int64, error) {
	return writeBackupArchiveFile(ctx, job.path, now, func(archive *backupArchiveWriter) error {
		manifest := backupManifest{Format: backupArchiveFormat, Version: backupArchiveVersion, TenantId: job.tenantId, CreatedAt: checkpoint.CreatedAt}
		for _, table := range checkpoint.Tables {
			if err := copyBackupPart(archive, table); err != nil {
				return err
			}
			manifest.Tables = append(manifest.Tables, backupManifestTable{
				Schema: table.Schema, Name: table.Name, File: backupTableFile(table.Schema, table.Name), Rows: table.Rows, SHA256: table.Digest,
			})
		}
		return archive.writeManifest(manifest)
	})
}

func copyBackupPart(archive *backupArchiveWriter, table backupTableCheckpoint) error {
	part, err := openBackupPartFile(table.Part)
	if err != nil {
		return err
	}
	defer part.Close()
	out, err := archive.zip.CreateRaw(&zip.FileHeader{
		Name: backupTableFile(table.Schema, table.Name), Method: zip.Deflate, Modified: archive.now,
		CRC32: table.CRC32, CompressedSize64: uint64(table.Compressed), UncompressedSize64: uint64(table.Size),
	})
	if err != nil {
		return err
	}
	_, err = io.CopyN(&dataExportWriteTracker{writer: out, heartbeat: archive.heartbeat}, part, table.Compressed)
	return err
}
