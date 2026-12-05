package flowcenter

// Transport schema; kept explicit for generated OpenAPI contracts.

// Config is a versioned, bounded approval form and ordered stage definition.
type Config struct {
	Fields []Field `json:"fields" v:"max-length:50#flow.fields_too_many"`
	Steps  []Step  `json:"steps" v:"max-length:50#flow.steps_too_many"`
}
type Field struct {
	Key      string   `json:"key" v:"max-length:80#flow.field_key_too_long"`
	Label    string   `json:"label" v:"max-length:80#flow.field_label_too_long"`
	Type     string   `json:"type" v:"max-length:16#flow.field_type_invalid"`
	Required bool     `json:"required"`
	Options  []string `json:"options,omitempty" v:"max-length:50|foreach|length:0,100#flow.options_too_many||flow.option_too_long"`
}
type Condition struct {
	Field    string `json:"field" v:"max-length:80#flow.condition_field_invalid"`
	Operator string `json:"operator" v:"max-length:16#flow.condition_operator_invalid"`
	Value    string `json:"value" v:"max-length:500#flow.condition_value_max"`
}
type Step struct {
	Key          string     `json:"key" v:"max-length:80#flow.step_key_too_long"`
	Name         string     `json:"name" v:"max-length:80#flow.step_name_too_long"`
	Kind         string     `json:"kind" v:"max-length:16#flow.step_kind_invalid"`
	Mode         string     `json:"mode" v:"max-length:16#flow.step_mode_invalid"`
	AssigneeType string     `json:"assigneeType" v:"max-length:16#flow.assignee_type_invalid"`
	UserIDs      []string   `json:"userIds" v:"max-length:100|foreach|length:0,20#flow.assignee_users_too_many||flow.assignee_user_id_invalid"`
	RoleIDs      []string   `json:"roleIds" v:"max-length:100|foreach|length:0,20#flow.assignee_roles_too_many||flow.role_id_invalid"`
	DueHours     int        `json:"dueHours"`
	Condition    *Condition `json:"condition,omitempty"`
}
type DefinitionInput struct {
	ID          int64    `json:"id"`
	Revision    int      `json:"revision"`
	Code        string   `json:"code" v:"max-length:80#flow.code_too_long"`
	Name        string   `json:"name" v:"max-length:128#flow.name_too_long"`
	Category    string   `json:"category" v:"max-length:80#flow.category_too_long"`
	Description string   `json:"description" v:"max-length:1000#flow.description_too_long"`
	Enabled     bool     `json:"enabled"`
	Config      Config   `json:"config"`
	RoleIDs     []string `json:"roleIds" v:"max-length:100|foreach|length:0,20#flow.start_roles_too_many||flow.role_id_invalid"`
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
	Page         int    `json:"page" d:"1" v:"min:1#common.page_invalid"`
	PageSize     int    `json:"pageSize" d:"20" v:"min:1|max:100#common.page_size_too_small|common.page_size_max_100"`
	Keyword      string `json:"keyword" v:"max-length:100#common.keyword_too_long"`
	Category     string `json:"category" v:"max-length:80#flow.category_too_long"`
	Status       string `json:"status" v:"max-length:16#flow.status_filter_invalid"`
	Priority     string `json:"priority" v:"max-length:16#flow.priority_filter_invalid"`
	View         string `json:"view" v:"max-length:32#flow.view_invalid"`
	DefinitionID int64  `json:"definitionId"`
	InitiatorID  int64  `json:"initiatorId"`
	DeptID       int64  `json:"deptId"`
	CreatedFrom  string `json:"createdFrom" v:"max-length:40#common.created_from_invalid"`
	CreatedTo    string `json:"createdTo" v:"max-length:40#common.created_to_invalid"`
	Overdue      bool   `json:"overdue"`
}
type StartInput struct {
	DefinitionID int64          `json:"definitionId"`
	Title        string         `json:"title" v:"max-length:128#flow.title_too_long"`
	BusinessKey  string         `json:"businessKey" v:"max-length:128#flow.business_key_too_long"`
	RequestKey   string         `json:"requestKey" v:"max-length:80#flow.request_key_too_long"`
	Priority     string         `json:"priority" v:"max-length:16#flow.priority_invalid"`
	FormData     map[string]any `json:"formData" v:"max-length:50#flow.fields_too_many"`
}
type ActionInput struct {
	ID           int64          `json:"id"`
	TaskID       int64          `json:"taskId"`
	Revision     int            `json:"revision"`
	Action       string         `json:"action" v:"max-length:16#flow.action_invalid"`
	Comment      string         `json:"comment" v:"max-length:2000#flow.comment_max"`
	TargetUserID int64          `json:"targetUserId"`
	RequestKey   string         `json:"requestKey" v:"max-length:80#flow.request_key_too_long"`
	FormData     map[string]any `json:"formData" v:"max-length:50#flow.fields_too_many"`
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
	TaskPage  int `json:"taskPage" d:"1" v:"between:1,1000000#flow.page_out_of_range"`
	EventPage int `json:"eventPage" d:"1" v:"between:1,1000000#flow.page_out_of_range"`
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
type Delegation struct {
	DelegateID int64  `json:"delegateId,string"`
	StartsAt   string `json:"startsAt" v:"max-length:40#flow.delegation_start_invalid"`
	EndsAt     string `json:"endsAt" v:"max-length:40#flow.delegation_end_invalid"`
	Enabled    bool   `json:"enabled"`
	Revision   int    `json:"revision"`
}
type Issue struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Kind    string `json:"kind"`
	Message string `json:"message"`
}
