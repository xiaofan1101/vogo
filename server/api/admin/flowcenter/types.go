package flowcenter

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
