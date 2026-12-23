// Package model contains internal service inputs and outputs.
package model

import "github.com/gogf/gf/v2/os/gtime"

// LoginAlertInput 仅用于已完成且触发提醒的登录，后台和会员使用各自的账号数据范围。
type LoginAlertInput struct {
	Page, PageSize                                int
	Username, Ip, AlertReason, BeginTime, EndTime string
}

type LoginAlertItem struct {
	Id, AccountId                                               int64
	Username, AlertReason, Ip, Location, Browser, Os, UserAgent string
	LoginTime                                                   *gtime.Time
}

type LoginAlertOutput struct {
	Items                                                      []LoginAlertItem
	Total, AccountCount, DeviceCount, LocationCount, BothCount int
}

type LoginLogListInput struct {
	AlertReason string
	Page        int
	PageSize    int
	Username    string
	Ip          string
	Status      int
	BeginTime   string
	EndTime     string
}

type LoginLogItem struct {
	AlertReason string
	Id          int64
	Username    string
	Ip          string
	Location    string
	Browser     string
	Os          string
	Status      int
	Msg         string
	LoginTime   *gtime.Time
}

type LoginLogListOutput struct {
	Items       []LoginLogItem
	Total       int
	TotalCapped bool
}

type OperLogListInput struct {
	Page     int
	PageSize int
	Module   string
	// Target 是操作对象编号，按变更涉及的对象精确匹配。
	Target    string
	Username  string
	Status    int
	BeginTime string
	EndTime   string
}

// OperationLogModuleOption 是操作日志模块下拉框的一项：模块编码和按查看人语言显示的名称。
type OperationLogModuleOption struct {
	Value string
	Label string
}

type OperLogItem struct {
	Id    int64
	Title string
	// TextParams 是标题参数列的原始 JSON，只用于渲染标题，不返回给接口。
	TextParams   string
	Method       string
	Url          string
	Ip           string
	UserAgent    string
	RequestBody  string
	ResponseBody string
	// ChangeDetail 是请求成功时业务交来的变更列表（JSON），没有时为空。
	ChangeDetail string
	// TargetType 是操作对象类型，TargetIds 是变更涉及的对象编号；TraceId 是请求的链路编号。
	TargetType string
	TargetIds  []string
	TraceId    string
	Status     int
	Duration   int
	UserId     int64
	Username   string
	CreatedAt  *gtime.Time
}

type OperLogListOutput struct {
	Items       []OperLogItem
	Total       int
	TotalCapped bool
}

type DeptItem struct {
	CanReorder       bool
	IdentitySourceId int64
	AuditInfo
	Id   int64
	Pid  int64
	Name string
	// LeaderUserId 为 0 表示未指定负责人；LeaderUserName 取负责人姓名，没有姓名时取用户名。
	LeaderUserId   int64
	LeaderUserName string
	Status         int
	Sort           int
	Remark         string
	// HasChildren 表示操作人能看到这个部门的下级，页面据此显示展开箭头。
	HasChildren bool
	// TreePath 是操作人能看到的各级上级（从顶层到直接上级），只在搜索和按编号查询时返回。
	TreePath []DeptPathNode
}

type DeptPathNode struct {
	Id   int64
	Name string
}

// DeptListInput 部门按上级分批查询的条件。Ids 不为空时按编号回显；Keyword、Status、Filters 有值时
// 在可见部门里平铺搜索；否则取 Pid 的直接下级（0 表示顶层）。Within 大于 0 时只查这个部门和它的下级。
type DeptListInput struct {
	Pid      int64
	Ids      []int64
	Keyword  string
	Status   int
	Filters  string
	Within   int64
	Page     int
	PageSize int
}

type DeptListOutput struct {
	Items []DeptItem
	Total int
}

type DeptCreateInput struct {
	Pid  int64
	Name string
	// LeaderUserId 为 0 表示不指定负责人。
	LeaderUserId int64
	Status       int
	Remark       string
}

type DeptUpdateInput struct {
	Id int64
	DeptCreateInput
}

type PostListInput struct {
	Filters     string
	Code        string
	CreatedFrom string
	CreatedTo   string
	Page        int
	PageSize    int
	Name        string
	Status      int
}

type PostItem struct {
	AuditInfo
	Id     int64
	Name   string
	Code   string
	Status int
	Sort   int
	Remark string
}

type PostListOutput struct {
	Items []PostItem
	Total int
}

type PostCreateInput struct {
	Name   string
	Code   string
	Status int
	Sort   *int
	Remark string
}

type PostUpdateInput struct {
	Id int64
	PostCreateInput
}

type DictDataListInput struct {
	Filters     string
	Value       string
	CreatedFrom string
	CreatedTo   string
	Page        int
	PageSize    int
	DictType    string
	Label       string
	Status      int
}

type DictDataItem struct {
	AuditInfo
	Id        int64
	DictType  string
	Label     string
	Value     string
	CssClass  string
	ListClass string
	IsDefault bool
	Status    int
	Sort      int
	Remark    string
}

// DictOption 是页面下拉框和标签使用的字典项。
type DictOption struct {
	Label     string
	Value     string
	ListClass string
	CssClass  string
	IsDefault bool
}

type DictDataListOutput struct {
	Items []DictDataItem
	Total int
	// Builtin 表示所属字典是内置字典，只能改显示；Inherited 表示字典项来自平台，只读。
	Builtin   bool
	Inherited bool
}

type DictDataCreateInput struct {
	DictType  string
	Label     string
	Value     string
	CssClass  string
	ListClass string
	IsDefault bool
	Status    int
	Sort      *int
	Remark    string
}

type DictDataUpdateInput struct {
	Id int64
	DictDataCreateInput
}

type DictTypeListInput struct {
	Filters     string
	CreatedFrom string
	CreatedTo   string
	Page        int
	PageSize    int
	Name        string
	Type        string
	Status      int
}

type DictTypeItem struct {
	AuditInfo
	Id        int64
	Name      string
	Type      string
	Status    int
	Remark    string
	IsBuiltin bool
	// Inherited 表示租户未建立同编码字典、继承的平台字典，只读。
	Inherited bool
}

type DictTypeListOutput struct {
	Items []DictTypeItem
	Total int
}

type DictTypeCreateInput struct {
	Name   string
	Type   string
	Status int
	Remark string
}

type DictTypeUpdateInput struct {
	Id int64
	DictTypeCreateInput
}

// 配置值来源：租户自己设置、继承平台、使用默认值。
const (
	ConfigSourceCustom   = "custom"
	ConfigSourcePlatform = "platform"
	ConfigSourceDefault  = "default"
)

// ConfigSetting 是系统配置页的一项配置及其当前生效值。
type ConfigSetting struct {
	Key   string
	Group string
	// Name、Remark 是按请求语言翻译好的名称和说明。
	Name         string
	Remark       string
	Kind         string
	Value        string
	DefaultValue string
	Min, Max     int64
	Options      []ConfigOption
	Inherit      bool
	Source       string
	// Limit 是平台对租户值的约束（max/min/subset），没有实际约束时为空；PlatformValue 是约束依据的平台值。
	Limit         string
	PlatformValue string
	// Locked 表示配置由生产安全策略或套餐锁定，Value 是生效值。
	Locked bool
	// SecretSet 表示密文配置已经设置；密文配置的 Value 总是空，不返回内容。
	SecretSet bool
}

// ConfigOption 是下拉、多选配置的一个选项：取值和按请求语言翻译好的名称。
type ConfigOption struct {
	Value string
	Label string
}

// ConfigGroup 是系统配置页的一个分组：分组标识和按请求语言翻译好的标题。
type ConfigGroup struct {
	Key   string
	Title string
}

// ConfigUpdateInput 一次保存整页配置；Reset 中的配置删除租户自己的值，恢复继承或默认值。
type ConfigUpdateInput struct {
	Values map[string]string
	Reset  []string
	// ResolveClientIPWithProxies 按给定的可信代理重新识别这次保存请求的客户端 IP，改可信代理时用来防止保存人把自己锁在
	// 后台外面；controller 按 HTTP 请求提供，没有 HTTP 请求的调用方留空，留空时不做这项检查。
	ResolveClientIPWithProxies func(cidrs []string) (string, error)
}

// ConfigChangeListInput 查询系统配置变更记录；Key 为空时查看全部配置。
type ConfigChangeListInput struct {
	Key      string
	Page     int
	PageSize int
}

// ConfigChangeItem 一次配置变更；OldValue 为 nil 表示修改前使用默认值或平台值，NewValue 为 nil 表示恢复默认。
type ConfigChangeItem struct {
	AuditInfo
	Id       int64
	Key      string
	Name     string
	OldValue *string
	NewValue *string
	// Secret 表示这是密文配置：OldValue、NewValue 为空串表示「已设置」，不记内容。
	Secret bool
}

type ConfigChangeListOutput struct {
	Items []ConfigChangeItem
	Total int
}

type CronListInput struct {
	Filters      string
	InvokeTarget string
	CreatedFrom  string
	CreatedTo    string
	Page         int
	PageSize     int
	Name         string
	GroupName    string
	Status       int
}

type CronItem struct {
	AuditInfo
	Id             int64
	Name           string
	GroupName      string
	InvokeTarget   string
	CronExpression string
	MisfirePolicy  int
	Concurrent     bool
	Status         int
	Remark         string
	// NextTriggerAt 是下一次计划执行时间，停用或没有计划时为空。
	NextTriggerAt *gtime.Time
	// LastRunStatus 是最近一次执行（含手动执行和重试）的状态，从未执行时为 nil；
	// LastRunAt 取结束、开始或排队时间中最晚记录的一个。
	LastRunStatus *int
	LastRunAt     *gtime.Time
	LastRunError  string
}

type CronListOutput struct {
	Items []CronItem
	Total int
}

type CronCreateInput struct {
	Name           string
	GroupName      string
	InvokeTarget   string
	CronExpression string
	MisfirePolicy  int
	Concurrent     bool
	Status         int
	Remark         string
}

type CronUpdateInput struct {
	Id int64
	CronCreateInput
}

type NoticeListInput struct {
	Filters     string
	TargetType  string
	CreatedFrom string
	CreatedTo   string
	Page        int
	PageSize    int
	Title       string
	Type        int
	Status      int
}

type NoticeItem struct {
	SourceKind       string
	DeliverySettings NoticeDeliverySettings
	AuditInfo
	Id         int64
	Title      string
	Content    string
	Type       int
	TargetType string
	TargetIds  []int64
	Status     int
	Remark     string
	// PublishedAt 是首次发布时间，草稿为空。以下统计只有发布过的公告才有。
	PublishedAt    *gtime.Time
	RecipientCount int
	ReadCount      int
	// DeliveryCounts 是外部渠道各投递状态的条数；操作人看不了投递记录时为 nil。
	DeliveryCounts map[string]int
}

type NoticeListOutput struct {
	Items []NoticeItem
	Total int
}

type NoticeCreateInput struct {
	DeliverySettings *NoticeDeliverySettings
	Title            string
	Content          string
	Type             int
	TargetType       string
	TargetIds        []int64
	Status           int
	Remark           string
}

type NoticeUpdateInput struct {
	Id int64
	NoticeCreateInput
}

// NoticePublishPreviewInput 是发布前预览的条件：Id 大于 0 时没填的项取已保存的公告。
type NoticePublishPreviewInput struct {
	Id               int64
	TargetType       string
	TargetIds        []int64
	DeliverySettings *NoticeDeliverySettings
}

// NoticeSendPreview 是发布或补发会产生的发送量。
type NoticeSendPreview struct {
	RecipientCount int
	Channels       []NoticeChannelSendPreview
}

// NoticeChannelSendPreview 是一个外部渠道的发送量。
type NoticeChannelSendPreview struct {
	Channel          string
	SendCount        int      // 会发出的条数
	UnreachableCount int      // 没有可用邮箱或手机号、发不了的人数
	SkippedCount     int      // 只有补发有：已发送、发送中、排队中和结果待确认，不再发的条数
	Targets          []string // 会发到的群或 Webhook 名称
}

type DashboardStatsOutput struct {
	Overview      DashboardOverview
	RegisterTrend []DashboardTrend
	ActiveTrend   []DashboardTrend
}

type DashboardOverview struct {
	Scope           string
	TenantTotal     *int
	UserTotal       int
	OnlineCount     int
	TodayLoginCount int
}

type DashboardTrend struct {
	Date  string
	Count int
}

type ServerInfoOutput struct {
	Os           OsInfo
	Runtime      RuntimeInfo
	Memory       MemoryInfo
	Cpu          CpuInfo
	Disk         DiskInfo
	Network      NetworkInfo
	Host         HostInfo
	Process      ProcessInfo
	Database     DatabaseInfo
	Redis        RedisInfo
	SlowRequests SlowRequestInfo
}

type OsInfo struct {
	Hostname string
	Os       string
	Arch     string
}

type RuntimeInfo struct {
	Version      string
	Commit       string
	BuildTime    string
	GoVersion    string
	GoroutineNum int
	CpuNum       int
	Uptime       int64
}

type MemoryInfo struct {
	Alloc      uint64
	TotalAlloc uint64
	Sys        uint64
	NumGC      uint32
}

type CpuInfo struct {
	Available     bool
	UsagePercent  float64
	UserSeconds   float64
	SystemSeconds float64
}

type DiskInfo struct {
	Available bool
	Total     uint64
	Used      uint64
	Free      uint64
	Message   string
}

type NetworkInfo struct {
	Available     bool
	ReceivedBytes uint64
	SentBytes     uint64
	Message       string
}

type DatabaseInfo struct {
	Available       bool
	OpenConnections int
	InUse           int
	Idle            int
	WaitCount       int64
	WaitDurationMs  int64
	MaxOpen         int
	Message         string
}

type RedisInfo struct {
	Available bool
	LatencyMs int64
	Message   string
}

type SlowRequestInfo struct {
	Available   bool
	ThresholdMs int
	Count       int
	Items       []SlowRequestItem
	Message     string
}

type SlowRequestItem struct {
	Method    string
	Url       string
	Status    int
	Duration  int
	Username  string
	CreatedAt *gtime.Time
}

type CronLogListInput struct {
	TaskId       int64
	Page         int
	PageSize     int
	Status       int
	TaskName     string
	InvokeTarget string
}

type CronLogItem struct {
	TaskId       int64
	TriggerKind  string
	CreatedAt    *gtime.Time
	Id           int64
	TenantId     string
	TaskName     string
	InvokeTarget string
	Status       int
	Error        string
	Duration     int
	StartedAt    *gtime.Time
	FinishedAt   *gtime.Time
	RetryOf      int64
	// ConfirmedBy、ConfirmedAt、ConfirmRemark 记录结果未知的执行由谁、何时、为何人工确认。
	ConfirmedBy   int64
	ConfirmedAt   *gtime.Time
	ConfirmRemark string
}

// CronRunningItem 是一个正在执行的定时任务。
type CronRunningItem struct {
	Id          int64
	TaskName    string
	TriggerKind string
	StartedAt   *gtime.Time
}

type CronLogListOutput struct {
	Items       []CronLogItem
	Total       int
	TotalCapped bool
}

// TenantActivityItem 是租户详情「最近操作」里的一条：对这个租户做了什么、谁做的、什么时候。不带变更前后的数据。
type TenantActivityItem struct {
	Id         int64
	TargetType string
	Action     string
	Username   string
	CreatedAt  string
}
