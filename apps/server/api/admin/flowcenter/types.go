package flowcenter

// Transport schema; kept explicit for generated OpenAPI contracts.

// Config is a versioned, bounded approval form and ordered stage definition.
type Config struct {
	Fields []Field `json:"fields" v:"max-length:50#表单字段不能超过50个"`
	Steps  []Step  `json:"steps" v:"max-length:50#流程节点不能超过50个"`
}
type Field struct {
	Key      string   `json:"key" v:"max-length:80#字段标识不能超过80个字符"`
	Label    string   `json:"label" v:"max-length:80#字段名称不能超过80个字符"`
	Type     string   `json:"type" v:"max-length:16#字段类型无效"`
	Required bool     `json:"required"`
	Options  []string `json:"options,omitempty" v:"max-length:50|foreach|length:0,100#选项不能超过50个||选项不能超过100个字符"`
}
type Condition struct {
	Field    string `json:"field" v:"max-length:80#条件字段无效"`
	Operator string `json:"operator" v:"max-length:16#条件运算符无效"`
	Value    string `json:"value" v:"max-length:500#条件值不能超过500个字符"`
}
type Step struct {
	Key          string     `json:"key" v:"max-length:80#节点标识不能超过80个字符"`
	Name         string     `json:"name" v:"max-length:80#节点名称不能超过80个字符"`
	Kind         string     `json:"kind" v:"max-length:16#节点类型无效"`
	Mode         string     `json:"mode" v:"max-length:16#审批方式无效"`
	AssigneeType string     `json:"assigneeType" v:"max-length:16#处理人类型无效"`
	UserIDs      []string   `json:"userIds" v:"max-length:100|foreach|length:0,20#处理人最多选择100个||处理人标识无效"`
	RoleIDs      []string   `json:"roleIds" v:"max-length:100|foreach|length:0,20#处理角色最多选择100个||角色标识无效"`
	DueHours     int        `json:"dueHours"`
	Condition    *Condition `json:"condition,omitempty"`
}
type DefinitionInput struct {
	ID          int64    `json:"id"`
	Revision    int      `json:"revision"`
	Code        string   `json:"code" v:"max-length:80#流程编码不能超过80个字符"`
	Name        string   `json:"name" v:"max-length:128#流程名称不能超过128个字符"`
	Category    string   `json:"category" v:"max-length:80#流程分类不能超过80个字符"`
	Description string   `json:"description" v:"max-length:1000#流程说明不能超过1000个字符"`
	Enabled     bool     `json:"enabled"`
	Config      Config   `json:"config"`
	RoleIDs     []string `json:"roleIds" v:"max-length:100|foreach|length:0,20#发起角色最多选择100个||角色标识无效"`
}
type Definition struct {
	ID                 int64    `json:"id,string"`
	Code               string   `json:"code"`
	Name               string   `json:"name"`
	Category           string   `json:"category"`
	Description        string   `json:"description"`
	Enabled            bool     `json:"enabled"`
	Revision           int      `json:"revision"`
	PublishedVersionID int64    `json:"publishedVersionId,string"`
	UpdatedAt          string   `json:"updatedAt"`
	Config             Config   `json:"config"`
	RoleIDs            []string `json:"roleIds"`
}
type Version struct {
	ID        int64  `json:"id,string"`
	Version   int    `json:"version"`
	Name      string `json:"name"`
	Config    Config `json:"config"`
	CreatedAt string `json:"createdAt"`
}
type Query struct {
	Page         int    `json:"page" d:"1" v:"min:1"`
	PageSize     int    `json:"pageSize" d:"20" v:"between:1,100"`
	Keyword      string `json:"keyword" v:"max-length:100#关键字不能超过100个字符"`
	Category     string `json:"category" v:"max-length:80#流程分类不能超过80个字符"`
	Status       string `json:"status" v:"max-length:16#状态筛选值无效"`
	Priority     string `json:"priority" v:"max-length:16#紧急程度筛选值无效"`
	View         string `json:"view" v:"max-length:32#视图无效"`
	DefinitionID int64  `json:"definitionId"`
	InitiatorID  int64  `json:"initiatorId"`
	DeptID       int64  `json:"deptId"`
	CreatedFrom  string `json:"createdFrom" v:"max-length:40#开始时间格式无效"`
	CreatedTo    string `json:"createdTo" v:"max-length:40#结束时间格式无效"`
	Overdue      bool   `json:"overdue"`
}
type StartInput struct {
	DefinitionID int64          `json:"definitionId"`
	Title        string         `json:"title" v:"max-length:128#申请标题不能超过128个字符"`
	BusinessKey  string         `json:"businessKey" v:"max-length:128#业务编号不能超过128个字符"`
	RequestKey   string         `json:"requestKey" v:"max-length:80#请求标识不能超过80个字符"`
	Priority     string         `json:"priority" v:"max-length:16#紧急程度无效"`
	FormData     map[string]any `json:"formData" v:"max-length:50#表单字段不能超过50个"`
}
type ActionInput struct {
	ID           int64          `json:"id"`
	TaskID       int64          `json:"taskId"`
	Revision     int            `json:"revision"`
	Action       string         `json:"action" v:"max-length:16#操作类型无效"`
	Comment      string         `json:"comment" v:"max-length:2000#审批意见不能超过2000个字符"`
	TargetUserID int64          `json:"targetUserId"`
	RequestKey   string         `json:"requestKey" v:"max-length:80#请求标识不能超过80个字符"`
	FormData     map[string]any `json:"formData" v:"max-length:50#表单字段不能超过50个"`
}
type Instance struct {
	ID            int64  `json:"id,string"`
	DefinitionID  int64  `json:"definitionId,string"`
	Version       int    `json:"version"`
	FlowName      string `json:"flowName"`
	Number        string `json:"number"`
	Title         string `json:"title"`
	InitiatorID   int64  `json:"initiatorId,string"`
	InitiatorName string `json:"initiatorName"`
	DeptID        int64  `json:"deptId,string"`
	BusinessKey   string `json:"businessKey"`
	Priority      string `json:"priority"`
	Status        string `json:"status"`
	StepIndex     int    `json:"stepIndex"`
	Round         int    `json:"round"`
	Revision      int    `json:"revision"`
	CreatedAt     string `json:"createdAt"`
	EndedAt       string `json:"endedAt"`
	Overdue       bool   `json:"overdue"`
}
type Task struct {
	ID             int64  `json:"id,string"`
	StepIndex      int    `json:"stepIndex"`
	StepName       string `json:"stepName"`
	Round          int    `json:"round"`
	AssigneeID     int64  `json:"assigneeId,string"`
	AssigneeName   string `json:"assigneeName"`
	OriginalUserID int64  `json:"originalUserId,string"`
	Kind           string `json:"kind"`
	Status         string `json:"status"`
	DueAt          string `json:"dueAt"`
	CompletedAt    string `json:"completedAt"`
}
type Event struct {
	ID        int64  `json:"id,string"`
	ActorName string `json:"actorName"`
	Action    string `json:"action"`
	Comment   string `json:"comment"`
	CreatedAt string `json:"createdAt"`
}
type DetailPages struct {
	TaskPage  int `json:"taskPage" d:"1" v:"between:1,1000000"`
	EventPage int `json:"eventPage" d:"1" v:"between:1,1000000"`
}
type Detail struct {
	PendingTasks []Task         `json:"pendingTasks"`
	TaskTotal    int            `json:"taskTotal"`
	EventTotal   int            `json:"eventTotal"`
	Instance     Instance       `json:"instance"`
	Config       Config         `json:"config"`
	FormData     map[string]any `json:"formData"`
	Tasks        []Task         `json:"tasks"`
	Events       []Event        `json:"events"`
	CanManage    bool           `json:"canManage"`
}
type Option struct {
	ID   int64  `json:"id,string"`
	Name string `json:"name"`
}
type Runtime struct {
	Enabled         bool `json:"enabled"`
	MaxActive       int  `json:"maxActive"`
	DefaultDueHours int  `json:"defaultDueHours"`
	ReminderMinutes int  `json:"reminderMinutes"`
	HistoryDays     int  `json:"historyDays"`
	TimeoutEnabled  bool `json:"timeoutEnabled"`
	Revision        int  `json:"revision"`
}
type Delegation struct {
	DelegateID int64  `json:"delegateId,string"`
	StartsAt   string `json:"startsAt" v:"max-length:40#委托开始时间格式无效"`
	EndsAt     string `json:"endsAt" v:"max-length:40#委托结束时间格式无效"`
	Enabled    bool   `json:"enabled"`
	Revision   int    `json:"revision"`
}
type Issue struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Kind    string `json:"kind"`
	Message string `json:"message"`
}
