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

	CurrentStep         string   `json:"currentStep" dc:"停在的节点名，已结束为空"`
	CurrentHandlers     []string `json:"currentHandlers" dc:"当前处理人姓名，最多 3 个；已退回时是发起人"`
	CurrentHandlerTotal int      `json:"currentHandlerTotal" dc:"当前处理人总数"`
	DueAt               string   `json:"dueAt" dc:"未办审批待办最早的截止时间，待办视图里是本人那条的"`
	ResubmitBy          string   `json:"resubmitBy" dc:"退回后最晚重新提交的时间，没有期限时为空"`
}

type Progress struct {
	Name        string           `json:"name"`
	Kind        string           `json:"kind"`
	Mode        string           `json:"mode"`
	Status      string           `json:"status" dc:"done 已完成、skipped 已跳过、current 办理中、blocked 停在异常、rejected 已拒绝、returned 已退回、stopped 在这里被撤回或终止、waiting 还没走到"`
	People      []ProgressPerson `json:"people" dc:"处理人，最多 10 个"`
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

	Progress []Progress `json:"progress" dc:"每个节点的进度，按节点顺序"`
}
