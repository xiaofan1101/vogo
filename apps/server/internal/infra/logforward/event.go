// Package logforward 把日志推送到外部系统：Kafka、Elasticsearch/OpenSearch、Splunk（HEC）和通用 HTTP（NDJSON）。
// 这里只管「怎么发」：日志事件的格式、各类目标的连接和请求；读哪些日志、发到哪些目标、进度怎么记在 service/logforward。
package logforward

import (
	"encoding/json"
	"maps"
	"slices"
	"time"
)

// LogType 是日志种类。
type LogType string

const (
	Operation   LogType = "operation"
	AdminLogin  LogType = "admin_login"
	MemberLogin LogType = "member_login"
	Cron        LogType = "cron"
	SMS         LogType = "sms"
	Job         LogType = "job"
	Runtime     LogType = "runtime"
)

// DatabaseLogTypes 是存在数据库里、按进度补发的日志种类，顺序即页面上的顺序。
var DatabaseLogTypes = []LogType{Operation, AdminLogin, MemberLogin, Cron, SMS, Job}

// AllLogTypes 是全部日志种类；运行日志只能由平台目标外发。
var AllLogTypes = append(append([]LogType{}, DatabaseLogTypes...), Runtime)

// Valid 判断是不是已知的日志种类。
func (t LogType) Valid() bool {
	return slices.Contains(AllLogTypes, t)
}

// Event 是外发的一条日志。ID 在同一种日志里唯一，重发时不变：ES 用它作文档编号，其他目标的接收方可以按它去重。
type Event struct {
	ID       string
	Type     LogType
	TenantID string
	Time     time.Time
	// Fields 是日志本身的字段（不含 id、type、tenantId、@timestamp，这四个由 Document 补上）。
	Fields map[string]any
}

// Document 返回发给目标的 JSON 对象。
func (e Event) Document() map[string]any {
	doc := make(map[string]any, len(e.Fields)+4)
	maps.Copy(doc, e.Fields)
	doc["@timestamp"] = e.Time.Format(time.RFC3339Nano)
	doc["id"] = e.ID
	doc["type"] = string(e.Type)
	doc["tenantId"] = e.TenantID
	return doc
}

// JSON 返回一行 JSON（不含换行）。
func (e Event) JSON() ([]byte, error) {
	return json.Marshal(e.Document())
}
