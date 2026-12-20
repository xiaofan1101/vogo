package model

import "github.com/gogf/gf/v2/os/gtime"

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

type RoleCreateInput struct {
	Version          string
	CatalogVersion   string
	Name             string
	Code             string
	DataScope        int
	DeptIds          []int64
	FieldPermissions []string
	APIPermissions   []string
	ValidFrom        *gtime.Time
	ValidUntil       *gtime.Time
	Status           int
	Sort             *int
	Remark           string
	MenuIds          []int64
}

type RoleUpdateInput struct {
	Id int64
	RoleCreateInput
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
	CanReorder bool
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

type MenuCreateInput struct {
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
	Remark    string
}

type MenuUpdateInput struct {
	Id int64
	MenuCreateInput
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
	Remark             string
}

type UserListOutput struct {
	SearchableFields []string
	Items            []UserItem
	Total            int
}

type UserCreateInput struct {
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
	Remark             string
}

type UserUpdateInput struct {
	Id int64
	UserCreateInput
}

type OnlineItem struct {
	UserId    int64
	Username  string
	RealName  string
	Ip        string
	Location  string
	Browser   string
	Os        string
	LoginTime string
}

type OnlineListOutput struct {
	Items []OnlineItem
	Total int
}
