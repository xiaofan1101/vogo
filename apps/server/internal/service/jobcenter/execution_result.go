package jobcenter

import (
	"context"
	"encoding/json"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/encoding/gjson"

	"vogo/internal/dao"
	"vogo/internal/model/do"
)

const (
	// executionResultShardExcerptBytes 是执行汇总里每个分片输出摘要的字节上限。SQL 只截取这么多字符，
	// 再在内存里按 UTF-8 边界截到字节上限，单片读取量不超过 4 倍（UTF-8 最长 4 字节）。
	executionResultShardExcerptBytes = 4 * 1024
	// executionResultMaxBytes 是写回 job_execution.result 的汇总 JSON 总字节上限。
	// 超出后后续分片只保留索引、状态和退出码，并标记 summaryTruncated。
	executionResultMaxBytes = 1024 * 1024
)

// executionResultSummaryFields 只取汇总需要的字段，输出在数据库内截断，不把每片最多 1 MiB 的完整输出读进内存。
var executionResultSummaryFields = fmt.Sprintf(`shard_index,status,COALESCE(result->>'exitCode','') AS exit_code,
	(result->'output') IS NOT NULL AS has_output,
	LEFT(COALESCE(result->>'output',''),%d) AS output_excerpt,
	COALESCE(result->>'outputTruncated','')='true' AS output_truncated,
	char_length(COALESCE(result->>'output',''))>%d AS output_cut`,
	executionResultShardExcerptBytes, executionResultShardExcerptBytes)

type executionResultShardRow struct {
	ShardIndex      int    `json:"shard_index"`
	Status          string `json:"status"`
	ExitCode        string `json:"exit_code"`
	HasOutput       bool   `json:"has_output"`
	OutputExcerpt   string `json:"output_excerpt"`
	OutputTruncated bool   `json:"output_truncated"`
	OutputCut       bool   `json:"output_cut"`
}

type executionResultShard struct {
	Index           int
	Status          string
	ExitCode        *int64
	HasOutput       bool
	Output          string
	OutputTruncated bool
}

func loadExecutionResultShardsTx(ctx context.Context, tx gdb.TX, tenantID string, executionID int64) ([]executionResultShard, error) {
	var rows []executionResultShardRow
	if err := tx.Model(dao.JobExecutionShard.Table()).Ctx(ctx).Fields(executionResultSummaryFields).
		Where(do.JobExecutionShard{TenantId: tenantID, ExecutionId: executionID}).
		Order("shard_index ASC,id ASC").Scan(&rows); err != nil {
		return nil, err
	}
	shards := make([]executionResultShard, 0, len(rows))
	for _, row := range rows {
		shards = append(shards, newExecutionResultShard(row))
	}
	return shards, nil
}

func newExecutionResultShard(row executionResultShardRow) executionResultShard {
	output, cut := truncateUTF8Bytes(row.OutputExcerpt, executionResultShardExcerptBytes)
	shard := executionResultShard{
		Index: row.ShardIndex, Status: row.Status, HasOutput: row.HasOutput, Output: output,
		OutputTruncated: row.OutputTruncated || row.OutputCut || cut,
	}
	if exitCode, err := strconv.ParseInt(strings.TrimSpace(row.ExitCode), 10, 64); err == nil {
		shard.ExitCode = &exitCode
	}
	return shard
}

func truncateUTF8Bytes(value string, maxBytes int) (string, bool) {
	if len(value) <= maxBytes {
		return value, false
	}
	cut := maxBytes
	for cut > 0 && !utf8.RuneStart(value[cut]) {
		cut--
	}
	return value[:cut], true
}

func (s executionResultShard) payload() map[string]any {
	item := map[string]any{}
	if s.ExitCode != nil {
		item["exitCode"] = *s.ExitCode
	}
	if s.HasOutput {
		item["output"] = s.Output
		item["outputTruncated"] = s.OutputTruncated
	}
	return item
}

// buildExecutionResult 生成写回执行记录的结果汇总：单分片直接给出该分片的摘要，
// 多分片按索引排列每片的状态、退出码和输出摘要，整体不超过 executionResultMaxBytes。
func buildExecutionResult(shards []executionResultShard) *gjson.Json {
	if len(shards) == 0 {
		return gjson.New(map[string]any{})
	}
	ordered := append([]executionResultShard(nil), shards...)
	sort.SliceStable(ordered, func(left, right int) bool {
		return ordered[left].Index < ordered[right].Index
	})
	if len(ordered) == 1 {
		return gjson.New(ordered[0].payload())
	}
	// 先为每个分片预留只含索引、状态和退出码的条目，剩余字节再按分片顺序分给输出摘要，
	// 保证摘要被丢弃时每个分片仍有状态可查。
	const envelopeBytes = len(`{"omittedShards": 1000000, "shards": [], "summaryTruncated": true}`)
	minimal := make([]map[string]any, len(ordered))
	minimalSizes := make([]int, len(ordered))
	remaining := executionResultMaxBytes - envelopeBytes
	for index, shard := range ordered {
		item := shard.payload()
		item["index"], item["status"] = shard.Index, shard.Status
		if _, hasOutput := item["output"]; hasOutput {
			delete(item, "output")
			item["outputOmitted"] = true
		}
		minimal[index], minimalSizes[index] = item, storedJSONSize(item)
		remaining -= minimalSizes[index]
	}
	items := make([]map[string]any, 0, len(ordered))
	used, omitted, truncated := envelopeBytes, 0, false
	for index, shard := range ordered {
		if used+minimalSizes[index] > executionResultMaxBytes {
			omitted++
			truncated = true
			continue
		}
		item, size := minimal[index], minimalSizes[index]
		if shard.HasOutput {
			full := shard.payload()
			full["index"], full["status"] = shard.Index, shard.Status
			if extra := storedJSONSize(full) - size; extra <= remaining {
				item, size = full, size+extra
				remaining -= extra
			} else {
				truncated = true
			}
		}
		used += size
		items = append(items, item)
	}
	result := map[string]any{"shards": items}
	if truncated {
		result["summaryTruncated"] = true
	}
	if omitted > 0 {
		result["omittedShards"] = omitted
	}
	return gjson.New(result)
}

// storedJSONSize 估算条目在 jsonb 文本中的字节数：紧凑编码长度，加上 PostgreSQL 输出时
// 每个键值对后的空格和数组元素之间的“, ”分隔，结果是存储大小的上界。
func storedJSONSize(item map[string]any) int {
	raw, err := json.Marshal(item)
	if err != nil {
		return executionResultMaxBytes
	}
	return len(raw) + 2*len(item) + 2
}
