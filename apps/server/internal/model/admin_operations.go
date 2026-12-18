// Package model contains internal service inputs and outputs.
package model

import "github.com/gogf/gf/v2/os/gtime"

type LoginLogListInput struct {
	Page      int
	PageSize  int
	Username  string
	Ip        string
	Status    int
	BeginTime string
	EndTime   string
}

type LoginLogItem struct {
	Id        int64
	Username  string
	Ip        string
	Location  string
	Browser   string
	Os        string
	Status    int
	Msg       string
	LoginTime *gtime.Time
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
	Children       []DeptItem
}

type DeptListOutput []DeptItem

type DeptEditInput struct {
	Id   int64
	Pid  int64
	Name string
	// LeaderUserId 为 0 表示不指定负责人。
	LeaderUserId int64
	Status       int
	Sort         int
	Remark       string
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

type PostEditInput struct {
	Id     int64
	Name   string
	Code   string
	Status int
	Sort   int
	Remark string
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

type DictDataEditInput struct {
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
	Sort      int
	Remark    string
	IsBuiltin bool
	// Inherited 表示租户未建立同编码字典、继承的平台字典，只读。
	Inherited bool
}

type DictTypeListOutput struct {
	Items []DictTypeItem
	Total int
}

type DictTypeEditInput struct {
	Id     int64
	Name   string
	Type   string
	Status int
	Sort   int
	Remark string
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
	// Locked 表示当前套餐不允许租户修改这一项（品牌设置），显示的是平台的值。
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

// ConfigSaveInput 一次保存整页配置；Reset 中的配置删除租户自己的值，恢复继承或默认值。
type ConfigSaveInput struct {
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
	Sort           int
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

type CronEditInput struct {
	Id             int64
	Name           string
	GroupName      string
	InvokeTarget   string
	CronExpression string
	MisfirePolicy  int
	Concurrent     bool
	Status         int
	Sort           int
	Remark         string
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
	TargetIds  []string
	Status     int
	Sort       int
	Remark     string
}

type NoticeListOutput struct {
	Items []NoticeItem
	Total int
}

type NoticeEditInput struct {
	DeliverySettings *NoticeDeliverySettings
	Id               int64
	Title            string
	Content          string
	Type             int
	TargetType       string
	TargetIds        []int64
	Status           int
	Sort             int
	Remark           string
}

type RoleListInput struct {
	Filters     string
	Code        string
	DataScope   int
	CreatedFrom string
	CreatedTo   string
	Page        int
	PageSize    int
	Name        string
	Status      int
}

type RoleItem struct {
	AuditInfo
	Id               int64
	Name             string
	Code             string
	IsBuiltin        bool
	DataScope        int
	DeptIds          []string
	FieldPermissions []string
	APIPermissions   []string
	ValidFrom        *gtime.Time
	ValidUntil       *gtime.Time
	Status           int
	Sort             int
	Remark           string
}

type RoleListOutput struct {
	Items []RoleItem
	Total int
}

type RoleEditInput struct {
	Version          string
	CatalogVersion   string
	Id               int64
	Name             string
	Code             string
	DataScope        int
	DeptIds          []int64
	FieldPermissions []string
	APIPermissions   []string
	ValidFrom        *gtime.Time
	ValidUntil       *gtime.Time
	Status           int
	Sort             int
	Remark           string
	MenuIds          []int64
}

type MenuItem struct {
	Id        int64
	Pid       int64
	Name      string
	Path      string
	Component string
	Redirect  string
	Meta      MenuMeta
	Children  []MenuItem
}

type MenuTreeOutput []MenuItem

type MenuMeta struct {
	Title      string
	Icon       string
	HideInMenu bool
	AffixTab   bool
	KeepAlive  bool
	Link       string
	IframeSrc  string
	AuthCode   string
	Order      int
}

type MenuListItem struct {
	AuditInfo
	Id         int64
	Pid        int64
	Name       string
	Title      string
	Path       string
	Component  string
	Icon       string
	Type       int
	AuthCode   string
	Redirect   string
	HideInMenu bool
	AffixTab   bool
	KeepAlive  bool
	Link       string
	IframeSrc  string
	Status     int
	Sort       int
	Remark     string
	// PlatformOnly 表示该菜单只属于平台租户，不能放进租户套餐。
	PlatformOnly bool
	// TenantBaseline 表示该菜单是所有租户都有的基础菜单（我的套餐），不由套餐勾选决定。
	TenantBaseline bool
	Children       []MenuListItem
}

type MenuListOutput []MenuListItem

type MenuEditInput struct {
	Id         int64
	Pid        int64
	Name       string
	Title      string
	Path       string
	Component  string
	Icon       string
	Type       int
	AuthCode   string
	Redirect   string
	HideInMenu bool
	AffixTab   bool
	// KeepAlive 缓存页面状态；Link 在新窗口打开外部地址；IframeSrc 在系统内嵌入外部页面。
	KeepAlive bool
	Link      string
	IframeSrc string
	Status    int
	Sort      int
	Remark    string
}

type UserInfoOutput struct {
	UserId   int64
	TenantId string
	Username string
	RealName string
	// Avatar 是头像的签名访问地址，AvatarExpiresAt 是它的过期时间（Unix 秒）；没有头像时都为空。
	Avatar                         string
	AvatarExpiresAt                int64
	Roles                          []string
	HomePath                       string
	Desc                           string
	SessionPasswordChangeRequested bool // 本次登录受管理员的改密要求限制（令牌里的要求编号与账号当前的一致）
	MustChangePassword             bool
	// PasswordExpired 表示本地密码超过了有效天数；此时 MustChangePassword 也为 true。
	PasswordExpired bool
	// MfaSetupRequired 表示租户要求开启二次验证而账号尚未绑定。
	MfaSetupRequired bool
	// LocalPassword 表示账号有本地登录密码，用于本人确认联系方式或关闭验证器。
	LocalPassword bool
	// TenantMaintenance 是维护范围（维护中只能看、不能改）：tenant 平台给这个租户设的维护，platform 平台整体维护，不在维护中时为空；
	// TenantMaintenanceStartedAt 是进入维护的时间。
	TenantMaintenance          string
	TenantMaintenanceStartedAt *gtime.Time
}

type UserListInput struct {
	Filters     string
	Phone       string
	Email       string
	RoleId      int64
	LockedState string
	CreatedFrom string
	CreatedTo   string
	Page        int
	PageSize    int
	Username    string
	RealName    string
	DeptId      int64
	Status      int
}

type UserItem struct {
	AuditInfo
	IdentitySourceId int64
	Id               int64
	Username         string
	RealName         string
	// Avatar 是头像的签名访问地址；AvatarAttachmentId 是头像附件，编辑时原样提交表示不换头像。
	Avatar             string
	AvatarAttachmentId int64
	Email              string
	Phone              string
	Gender             int
	DeptId             int64
	DeptName           string
	PostIds            string
	RoleIds            []string
	// RoleNames 是生效的角色（含身份源授予）名称；PostNames 是岗位名称，受岗位字段权限控制。
	RoleNames []string
	PostNames []string
	// LastLoginAt 是最近一次登录成功的时间，从未登录时为空。
	LastLoginAt              *gtime.Time
	IsPlatformSuperAdmin     bool
	IsLastPlatformSuperAdmin bool
	DeptScopeIds             []string
	ValidFrom                *gtime.Time
	ValidUntil               *gtime.Time
	LockedUntil              *gtime.Time
	IsLocked                 bool
	PasswordChangeRequested  bool
	MfaEnabled               bool
	// RestoreRenamedFrom 是恢复备份时账号名撞上、被自动改名前的账号名，RestoreRenamedAt 是改名时间；没有待处理的自动改名时为空。
	RestoreRenamedFrom string
	RestoreRenamedAt   *gtime.Time
	Status             int
	Sort               int
	Remark             string
}

type UserListOutput struct {
	SearchableFields []string
	Items            []UserItem
	Total            int
}

type UserEditInput struct {
	Id       int64
	Username string
	Password string
	RealName string
	// AvatarAttachmentId 是头像附件：0 表示没有头像；换头像时是操作人刚上传的图片。
	AvatarAttachmentId int64
	Email              string
	Phone              string
	Gender             int
	DeptId             int64
	PostIds            string
	RoleIds            []int64
	DeptScopeIds       []int64
	ValidFrom          *gtime.Time
	ValidUntil         *gtime.Time
	Status             int
	Sort               int
	Remark             string
}

type OnlineItem struct {
	UserId    int64
	Username  string
	RealName  string
	Ip        string
	UserAgent string
	LoginTime string
}

type OnlineListOutput struct {
	Items []OnlineItem
	Total int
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
