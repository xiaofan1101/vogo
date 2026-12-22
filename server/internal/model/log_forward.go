package model

import "vogo/internal/library/logforward"

// LogForwardTarget 是一个外发目标的配置和状态，不含密钥。
type LogForwardTarget struct {
	Id      int64
	Name    string
	Kind    string
	Enabled bool
	// LogTypes 是外发的日志种类编码。
	LogTypes []string
	// TenantScope 是租户范围：own（租户目标）、platform、all、include、exclude（平台目标）。
	TenantScope    string
	ScopeTenantIds []string
	IncludeBodies  bool
	Settings       logforward.Settings
	// SecretSet 表示已保存密码、令牌或 API Key；密钥本身不返回。
	SecretSet bool
	Revision  int
	// EffectiveFrom 是没有发送进度时从哪个时间之后开始外发。
	EffectiveFrom string
	LastSuccessAt string
	// LastError 是最近一次发送失败的原因，已按查看人的语言渲染。
	LastError   string
	LastErrorAt string
	// RuntimeDropped 是各节点因无法补发而丢弃的服务运行日志行数（只打标准输出、不写日志文件时才会丢）。
	RuntimeDropped int64
	CreatedAt      string
	UpdatedAt      string
}

// LogForwardTargetCreateInput 是新建或修改外发目标的输入；Id 为 0 表示新建。
type LogForwardTargetCreateInput struct {
	Name           string
	Kind           string
	Enabled        bool
	LogTypes       []string
	TenantScope    string
	ScopeTenantIds []string
	IncludeBodies  bool
	Settings       logforward.Settings
	// Secret 为空且 KeepSecret 为 true 时沿用已保存的密钥。
	Secret     string
	KeepSecret bool
}

type LogForwardTargetUpdateInput struct {
	Id int64
	LogForwardTargetCreateInput
}

// LogForwardResendInput 是「从某个时间重新发送」的输入；LogTypes 为空表示这个目标的全部日志种类。
type LogForwardResendInput struct {
	Id       int64
	From     string
	LogTypes []string
}

// LogForwardNotice 是平台外发目标给租户管理员发过的一条通知。
type LogForwardNotice struct {
	TenantId string
	Username string
	Kind     string
	SentAt   string
}

// LogForwardBacklog 是一个外发目标在一个租户、一种日志上还没发出的条数；Capped 表示超过统计上限。
type LogForwardBacklog struct {
	TenantId string
	LogType  string
	Count    int
	Capped   bool
}
