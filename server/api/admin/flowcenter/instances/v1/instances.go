package v1

import (
	flowcenterapi "vogo/api/admin/flowcenter"
)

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
	TaskPage      int `json:"taskPage" d:"1" v:"between:1,1000000#flow.page_out_of_range"`
	TaskPageSize  int `json:"taskPageSize" d:"10" v:"min:1|max:100#common.page_size_too_small|common.page_size_max_100"`
	EventPage     int `json:"eventPage" d:"1" v:"between:1,1000000#flow.page_out_of_range"`
	EventPageSize int `json:"eventPageSize" d:"10" v:"min:1|max:100#common.page_size_too_small|common.page_size_max_100"`
}

type Detail struct {
	PendingTasks []Task               `json:"pendingTasks"`
	TaskTotal    int                  `json:"taskTotal"`
	EventTotal   int                  `json:"eventTotal"`
	Instance     Instance             `json:"instance"`
	Config       flowcenterapi.Config `json:"config"`
	FormData     map[string]any       `json:"formData"`
	Tasks        []Task               `json:"tasks"`
	Events       []Event              `json:"events"`
	CanManage    bool                 `json:"canManage"`

	BlockedReason string `json:"blockedReason" dc:"流程停在异常状态的原因，按界面语言翻译；其他状态为空"`

	UnavailableTasks []Task `json:"unavailableTasks" dc:"处理人已经办不了的审批待办（账号失效或没有办理权限），只给能管理这个实例的人返回，用来改派"`
}
