package flowcenter

// Config is a versioned, bounded approval form and ordered stage definition.
type Config struct {
	Fields []Field `json:"fields"`
	Steps  []Step  `json:"steps"`
}
type Field struct {
	Key      string   `json:"key"`
	Label    string   `json:"label"`
	Type     string   `json:"type"`
	Required bool     `json:"required"`
	Options  []string `json:"options,omitempty"`
}
type Condition struct {
	Field    string `json:"field"`
	Operator string `json:"operator"`
	Value    string `json:"value"`
}
type Step struct {
	Key          string     `json:"key"`
	Name         string     `json:"name"`
	Kind         string     `json:"kind"`
	Mode         string     `json:"mode"`
	AssigneeType string     `json:"assigneeType"`
	UserIDs      []string   `json:"userIds"`
	RoleIDs      []string   `json:"roleIds"`
	DueHours     int        `json:"dueHours"`
	Condition    *Condition `json:"condition,omitempty"`
}
type DefinitionCreateInput struct {
	Revision    int      `json:"revision"`
	Code        string   `json:"code"`
	Name        string   `json:"name"`
	Category    string   `json:"category"`
	Description string   `json:"description"`
	Enabled     bool     `json:"enabled"`
	Config      Config   `json:"config"`
	RoleIDs     []string `json:"roleIds"`
}

type DefinitionUpdateInput struct {
	ID int64 `json:"id"`
	DefinitionCreateInput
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
	UnpublishedChanges bool     `json:"unpublishedChanges"`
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
	Page         int    `json:"page"`
	PageSize     int    `json:"pageSize"`
	Keyword      string `json:"keyword"`
	Category     string `json:"category"`
	Status       string `json:"status"`
	Priority     string `json:"priority"`
	View         string `json:"view"`
	DefinitionID int64  `json:"definitionId"`
	InitiatorID  int64  `json:"initiatorId"`
	DeptID       int64  `json:"deptId"`
	CreatedFrom  string `json:"createdFrom"`
	CreatedTo    string `json:"createdTo"`
	Overdue      bool   `json:"overdue"`
}
type StartInput struct {
	DefinitionID int64          `json:"definitionId"`
	Title        string         `json:"title"`
	BusinessKey  string         `json:"businessKey"`
	RequestKey   string         `json:"requestKey"`
	Priority     string         `json:"priority"`
	FormData     map[string]any `json:"formData"`
}
type ActionInput struct {
	ID           int64          `json:"id"`
	TaskID       int64          `json:"taskId"`
	Revision     int            `json:"revision"`
	Action       string         `json:"action"`
	Comment      string         `json:"comment"`
	TargetUserID int64          `json:"targetUserId"`
	RequestKey   string         `json:"requestKey"`
	FormData     map[string]any `json:"formData"`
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
	// CurrentStep 是停在的节点名，已结束为空。
	CurrentStep string `json:"currentStep"`
	// CurrentHandlers 是当前处理人的姓名，只列前几个，总人数是 CurrentHandlerTotal；已退回时是发起人。
	CurrentHandlers     []string `json:"currentHandlers"`
	CurrentHandlerTotal int      `json:"currentHandlerTotal"`
	// DueAt 是未办的审批待办最早的截止时间，待办视图里是本人那条的。
	DueAt string `json:"dueAt"`
	// ResubmitBy 是退回后最晚重新提交的时间，没有期限时为空。
	ResubmitBy string `json:"resubmitBy"`
}

// Progress 是一个节点的进度，Status 的取值见 flowcenter.stepStatus。
type Progress struct {
	Name        string           `json:"name"`
	Kind        string           `json:"kind"`
	Mode        string           `json:"mode"`
	Status      string           `json:"status"`
	People      []ProgressPerson `json:"people"`
	PeopleTotal int              `json:"peopleTotal"`
}
type ProgressPerson struct {
	ID     int64  `json:"id,string"`
	Name   string `json:"name"`
	Status string `json:"status"`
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
	TaskPage      int `json:"taskPage" d:"1" v:"between:1,1000000#flow.page_out_of_range"`
	TaskPageSize  int `json:"taskPageSize" d:"10" v:"min:1|max:100#common.page_size_too_small|common.page_size_max_100"`
	EventPage     int `json:"eventPage" d:"1" v:"between:1,1000000#flow.page_out_of_range"`
	EventPageSize int `json:"eventPageSize" d:"10" v:"min:1|max:100#common.page_size_too_small|common.page_size_max_100"`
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
	// BlockedReason 是流程停在异常状态的原因，其他状态为空。
	BlockedReason string `json:"blockedReason"`
	// UnavailableTasks 是处理人已经办不了的审批待办（账号失效或没有办理权限），只给能管理这个实例的人看，用来改派。
	UnavailableTasks []Task `json:"unavailableTasks"`
	// Progress 是每个节点的进度，按节点顺序。
	Progress []Progress `json:"progress"`
}
type OptionQuery struct {
	Kind    string
	Purpose string
	Keyword string
	IDs     []string
}
type Option struct {
	ID       int64  `json:"id,string"`
	Name     string `json:"name"`
	Inactive bool   `json:"inactive"`
}
type Runtime struct {
	Enabled         bool `json:"enabled"`
	MaxActive       int  `json:"maxActive"`
	DefaultDueHours int  `json:"defaultDueHours"`
	ReminderMinutes int  `json:"reminderMinutes"`
	HistoryDays     int  `json:"historyDays"`
	TimeoutEnabled  bool `json:"timeoutEnabled"`
	// ReturnedDays 是退回后几天内要重新提交，逾期自动终止；0 表示不限。
	ReturnedDays int `json:"returnedDays"`
}
type Delegation struct {
	DelegateID int64  `json:"delegateId,string"`
	StartsAt   string `json:"startsAt"`
	EndsAt     string `json:"endsAt"`
	Enabled    bool   `json:"enabled"`
	Revision   int    `json:"revision"`
}
type Issue struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Kind    string `json:"kind"`
	Message string `json:"message"`
}

// SystemEventKey 是流程引擎和备份恢复写入流程事件时用的请求键。flow_event 的请求键在实例内唯一，用户提交的请求键
// 只能含字母、数字、下划线和短横线；系统键以 "sys:" 开头并用冒号分隔，用户无法预先占用，避免系统事件写入时撞键失败。
func SystemEventKey(parts ...string) string {
	key := "sys"
	for _, part := range parts {
		key += ":" + part
	}
	return key
}
