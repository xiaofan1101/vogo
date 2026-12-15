package main

import (
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"vogo/internal/test/sqlrecord"
)

// skipReason 说明一种语句为什么不拿到大库上测；空串表示要测。
func skipReason(s *sqlrecord.Shape) string {
	upper := strings.ToUpper(strings.TrimSpace(s.Key))
	switch {
	case s.AppCount == 0:
		return "只由测试夹具发出"
	case strings.HasPrefix(upper, "SET ") || strings.HasPrefix(upper, "SHOW ") || strings.Contains(upper, "SET_CONFIG("):
		return "会话设置"
	case strings.Contains(upper, "PG_CATALOG.") || strings.Contains(upper, "INFORMATION_SCHEMA.") || strings.Contains(upper, " PG_CLASS") ||
		strings.Contains(upper, "PG_ATTRIBUTE"):
		return "读数据库目录"
	case ddlPrefix.MatchString(upper):
		return "改结构或权限"
	case strings.Contains(upper, "PG_ADVISORY") || strings.HasPrefix(upper, "LOCK "):
		return "加锁"
	case strings.Contains(upper, "PUBLIC.VOGO_") || strings.HasPrefix(upper, "CALL "):
		return "分区函数（第三层单独测）"
	case strings.HasPrefix(upper, "SELECT ") && !strings.Contains(upper, " FROM "):
		return "不读表"
	}
	return ""
}

var ddlPrefix = regexp.MustCompile(`^(CREATE|ALTER|DROP|TRUNCATE|COMMENT|GRANT|REVOKE|VACUUM|ANALYZE|REINDEX|DO |CLUSTER)\b`)

// loadShapes 读 record 目录里的全部采集文件，按形状合并。
func loadShapes(dir string) ([]*sqlrecord.Shape, error) {
	files, err := filepath.Glob(filepath.Join(dir, "*.json"))
	if err != nil {
		return nil, err
	}
	merged := map[string]*sqlrecord.Shape{}
	for _, file := range files {
		var list []*sqlrecord.Shape
		if err = readJSON(file, &list); err != nil {
			return nil, err
		}
		for _, s := range list {
			if have := merged[s.Key]; have != nil {
				have.Merge(s)
			} else {
				merged[s.Key] = s
			}
		}
	}
	out := make([]*sqlrecord.Shape, 0, len(merged))
	for _, s := range merged {
		out = append(out, s)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Key < out[j].Key })
	return out, nil
}

func recordFilesExist(dir string) bool {
	entries, err := os.ReadDir(dir)
	return err == nil && len(entries) > 0
}

// backgroundPattern 认出后台任务发出的语句（定时任务、队列、清理、导出、备份恢复、同步），合格线按 1 秒算。
var backgroundPattern = regexp.MustCompile(`(?i)(cron|worker|maintenance|cleanup|purge|retention|export|backup|restore|sync|archive|scheduler|dispatch|queue|reconcile|sweep|reap|batch)`)

func isBackground(s *sqlrecord.Shape) bool {
	for _, names := range []map[string]int{s.Entries, s.Callers} {
		for name := range names {
			if backgroundPattern.MatchString(name) {
				return true
			}
		}
	}
	return false
}

func topName(m map[string]int) string {
	best, count := "", -1
	for _, name := range sortedKeys(m) {
		if m[name] > count {
			best, count = name, m[name]
		}
	}
	return strings.TrimPrefix(best, "vogo/internal/")
}

func statementKind(sql string) string {
	upper := strings.ToUpper(strings.TrimSpace(sql))
	for _, kind := range []string{"SELECT", "INSERT", "UPDATE", "DELETE", "WITH"} {
		if strings.HasPrefix(upper, kind) {
			if kind == "WITH" {
				for _, dml := range []string{"INSERT", "UPDATE", "DELETE"} {
					if strings.Contains(upper, ") "+dml+" ") {
						return dml
					}
				}
				return "SELECT"
			}
			return kind
		}
	}
	return "OTHER"
}

// tablesIn 列出语句里出现的表和别名（别名 → 表名，表名也映射到自己）。
func tablesIn(sql string) map[string]string {
	aliases := map[string]string{}
	for _, m := range tableRef.FindAllStringSubmatch(sql, -1) {
		name := unquote(m[2])
		if i := strings.LastIndex(name, "."); i >= 0 {
			name = name[i+1:]
		}
		if name == "" || strings.HasPrefix(name, "(") {
			continue
		}
		aliases[name] = name
		if alias := unquote(m[3]); alias != "" && !sqlKeywords[strings.ToUpper(alias)] {
			aliases[alias] = name
		}
	}
	return aliases
}

var (
	tableRef    = regexp.MustCompile(`(?i)\b(FROM|JOIN|UPDATE|INTO)\s+((?:"?[A-Za-z_]\w*"?\.)?"?[A-Za-z_]\w*"?)(?:\s+(?:AS\s+)?("?[A-Za-z_]\w*"?))?`)
	sqlKeywords = map[string]bool{"WHERE": true, "ON": true, "LEFT": true, "RIGHT": true, "INNER": true, "JOIN": true, "SET": true, "VALUES": true,
		"ORDER": true, "GROUP": true, "LIMIT": true, "OFFSET": true, "USING": true, "RETURNING": true, "FULL": true, "CROSS": true, "AS": true,
		"SELECT": true, "UNION": true, "FOR": true, "HAVING": true, "WINDOW": true, "LATERAL": true, "DEFAULT": true, "NATURAL": true, "OUTER": true}
)

func unquote(s string) string { return strings.ReplaceAll(s, `"`, "") }
