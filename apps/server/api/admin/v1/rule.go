package v1

import "github.com/gogf/gf/v2/frame/g"

type RuleDataSourceListReq struct {
	g.Meta     `path:"/data-source/list" method:"get" tags:"规则引擎" summary:"获取规则数据输入列表"`
	Page       int    `json:"page" d:"1" v:"min:1"`
	PageSize   int    `json:"pageSize" d:"10" v:"min:1|max:100"`
	Keyword    string `json:"keyword"`
	SourceType string `json:"sourceType"`
	Status     int    `json:"status" d:"-1"`
}

type RuleDataSourceListRes struct {
	Items []RuleDataSourceItem `json:"items"`
	Total int                  `json:"total"`
}

type RuleDataSourceItem struct {
	Id         int64          `json:"id,string"`
	TenantId   string         `json:"tenantId"`
	Name       string         `json:"name"`
	Code       string         `json:"code"`
	SourceType string         `json:"sourceType"`
	Config     map[string]any `json:"config"`
	Status     int            `json:"status"`
	Remark     string         `json:"remark"`
	CreatedAt  string         `json:"createdAt"`
}

type RuleDataSourceEditReq struct {
	g.Meta     `path:"/data-source/edit" method:"post" tags:"规则引擎" summary:"创建或更新规则数据输入"`
	Id         int64          `json:"id"`
	Name       string         `json:"name" v:"required#数据输入名称不能为空"`
	Code       string         `json:"code" v:"required#数据输入编码不能为空"`
	SourceType string         `json:"sourceType" v:"required#数据输入类型不能为空"`
	Config     map[string]any `json:"config"`
	Status     int            `json:"status" d:"1"`
	Remark     string         `json:"remark"`
}

type RuleDataSourceEditRes struct {
	Id int64 `json:"id,string"`
}

type RuleDataSourceDeleteReq struct {
	g.Meta `path:"/data-source/delete" method:"post" tags:"规则引擎" summary:"删除规则数据输入"`
	Ids    []int64 `json:"ids" v:"required#请选择要删除的数据输入"`
}

type RuleDataSourceDeleteRes struct{}

type RuleDataSourceStatusReq struct {
	g.Meta `path:"/data-source/status" method:"post" tags:"规则引擎" summary:"启停规则数据输入"`
	Id     int64 `json:"id" v:"required#数据输入ID不能为空"`
	Status int   `json:"status" v:"required|in:0,1#状态不能为空|状态值无效"`
}

type RuleDataSourceStatusRes struct{}

type RuleDataSourceTestReq struct {
	g.Meta     `path:"/data-source/test" method:"post" tags:"规则引擎" summary:"测试规则数据输入配置"`
	SourceType string         `json:"sourceType" v:"required#数据输入类型不能为空"`
	Config     map[string]any `json:"config"`
}

type RuleDataSourceTestRes struct {
	Success bool   `json:"success"`
	Message string `json:"message"`
}

type RuleIngestTaskListReq struct {
	g.Meta     `path:"/data-clean/list" method:"get" tags:"规则引擎" summary:"获取规则数据清洗任务列表"`
	Page       int    `json:"page" d:"1" v:"min:1"`
	PageSize   int    `json:"pageSize" d:"10" v:"min:1|max:100"`
	Keyword    string `json:"keyword"`
	SourceId   int64  `json:"sourceId"`
	SourceType string `json:"sourceType"`
	Topic      string `json:"topic"`
	GroupId    string `json:"groupId"`
	Broker     string `json:"broker"`
	Username   string `json:"username"`
	Bucket     string `json:"bucket"`
	Prefix     string `json:"prefix"`
	Path       string `json:"path"`
	Status     int    `json:"status" d:"-1"`
}

type RuleIngestTaskListRes struct {
	Items []RuleIngestTaskItem `json:"items"`
	Total int                  `json:"total"`
}

type RuleIngestTaskItem struct {
	Id               int64          `json:"id,string"`
	TenantId         string         `json:"tenantId"`
	SourceId         int64          `json:"sourceId,string"`
	SourceCode       string         `json:"sourceCode"`
	SourceType       string         `json:"sourceType"`
	Name             string         `json:"name"`
	Code             string         `json:"code"`
	EventType        string         `json:"eventType"`
	Config           map[string]any `json:"config"`
	CleanEnabled     bool           `json:"cleanEnabled"`
	CleanConfig      map[string]any `json:"cleanConfig"`
	CleanErrorPolicy string         `json:"cleanErrorPolicy"`
	DispatchConfig   map[string]any `json:"dispatchConfig"`
	Status           int            `json:"status"`
	Remark           string         `json:"remark"`
	CreatedAt        string         `json:"createdAt"`
}

type RuleIngestTaskEditReq struct {
	g.Meta           `path:"/data-clean/edit" method:"post" tags:"规则引擎" summary:"创建或更新规则数据清洗任务"`
	Id               int64          `json:"id"`
	SourceId         int64          `json:"sourceId" v:"required#请选择数据输入"`
	Name             string         `json:"name" v:"required#数据清洗名称不能为空"`
	Code             string         `json:"code" v:"required#数据清洗编码不能为空"`
	EventType        string         `json:"eventType"`
	Config           map[string]any `json:"config"`
	CleanEnabled     bool           `json:"cleanEnabled"`
	CleanConfig      map[string]any `json:"cleanConfig"`
	CleanErrorPolicy string         `json:"cleanErrorPolicy"`
	DispatchConfig   map[string]any `json:"dispatchConfig"`
	Status           int            `json:"status" d:"1"`
	Remark           string         `json:"remark"`
}

type RuleIngestTaskEditRes struct {
	Id int64 `json:"id,string"`
}

type RuleIngestTaskDeleteReq struct {
	g.Meta       `path:"/data-clean/delete" method:"post" tags:"规则引擎" summary:"删除规则数据清洗任务"`
	Ids          []int64 `json:"ids"`
	All          bool    `json:"all"`
	Keyword      string  `json:"keyword"`
	SourceId     int64   `json:"sourceId"`
	SourceType   string  `json:"sourceType"`
	Topic        string  `json:"topic"`
	GroupId      string  `json:"groupId"`
	Broker       string  `json:"broker"`
	Username     string  `json:"username"`
	Bucket       string  `json:"bucket"`
	Prefix       string  `json:"prefix"`
	Path         string  `json:"path"`
	FilterStatus int     `json:"filterStatus" d:"-1"`
}

type RuleIngestTaskDeleteRes struct{}

type RuleIngestTaskStatusReq struct {
	g.Meta       `path:"/data-clean/status" method:"post" tags:"规则引擎" summary:"启停规则数据清洗任务"`
	Id           int64   `json:"id"`
	Ids          []int64 `json:"ids"`
	All          bool    `json:"all"`
	Keyword      string  `json:"keyword"`
	SourceId     int64   `json:"sourceId"`
	SourceType   string  `json:"sourceType"`
	Topic        string  `json:"topic"`
	GroupId      string  `json:"groupId"`
	Broker       string  `json:"broker"`
	Username     string  `json:"username"`
	Bucket       string  `json:"bucket"`
	Prefix       string  `json:"prefix"`
	Path         string  `json:"path"`
	FilterStatus int     `json:"filterStatus" d:"-1"`
	Status       int     `json:"status" v:"in:0,1#状态值无效"`
}

type RuleIngestTaskStatusRes struct{}

type RuleIngestTaskTestReq struct {
	g.Meta   `path:"/data-clean/test" method:"post" tags:"规则引擎" summary:"测试规则数据清洗任务配置"`
	SourceId int64          `json:"sourceId" v:"required#请选择数据输入"`
	Config   map[string]any `json:"config"`
}

type RuleIngestTaskTestRes struct {
	Success bool   `json:"success"`
	Message string `json:"message"`
}

type RuleOutputSinkListReq struct {
	g.Meta   `path:"/output-source/list" method:"get" tags:"规则引擎" summary:"获取规则数据输出列表"`
	Page     int    `json:"page" d:"1" v:"min:1"`
	PageSize int    `json:"pageSize" d:"10" v:"min:1|max:100"`
	Keyword  string `json:"keyword"`
	SinkType string `json:"sinkType"`
	Status   int    `json:"status" d:"-1"`
}

type RuleOutputSinkListRes struct {
	Items []RuleOutputSinkItem `json:"items"`
	Total int                  `json:"total"`
}

type RuleOutputSinkItem struct {
	Id        int64          `json:"id,string"`
	TenantId  string         `json:"tenantId"`
	Name      string         `json:"name"`
	Code      string         `json:"code"`
	SinkType  string         `json:"sinkType"`
	Config    map[string]any `json:"config"`
	Status    int            `json:"status"`
	Remark    string         `json:"remark"`
	CreatedAt string         `json:"createdAt"`
}

type RuleOutputSinkEditReq struct {
	g.Meta   `path:"/output-source/edit" method:"post" tags:"规则引擎" summary:"创建或更新规则数据输出"`
	Id       int64          `json:"id"`
	Name     string         `json:"name" v:"required#数据输出名称不能为空"`
	Code     string         `json:"code" v:"required#数据输出编码不能为空"`
	SinkType string         `json:"sinkType" v:"required#数据输出类型不能为空"`
	Config   map[string]any `json:"config"`
	Status   int            `json:"status" d:"1"`
	Remark   string         `json:"remark"`
}

type RuleOutputSinkEditRes struct {
	Id int64 `json:"id,string"`
}

type RuleOutputSinkDeleteReq struct {
	g.Meta `path:"/output-source/delete" method:"post" tags:"规则引擎" summary:"删除规则数据输出"`
	Ids    []int64 `json:"ids" v:"required#请选择要删除的数据输出"`
}

type RuleOutputSinkDeleteRes struct{}

type RuleOutputSinkStatusReq struct {
	g.Meta `path:"/output-source/status" method:"post" tags:"规则引擎" summary:"启停规则数据输出"`
	Id     int64 `json:"id" v:"required#数据输出ID不能为空"`
	Status int   `json:"status" v:"required|in:0,1#状态不能为空|状态值无效"`
}

type RuleOutputSinkStatusRes struct{}

type RuleOutputSinkTestReq struct {
	g.Meta   `path:"/output-source/test" method:"post" tags:"规则引擎" summary:"测试规则数据输出"`
	SinkType string         `json:"sinkType" v:"required#数据输出类型不能为空"`
	Config   map[string]any `json:"config"`
	Message  string         `json:"message"`
}

type RuleOutputSinkTestRes struct {
	Success bool   `json:"success"`
	Message string `json:"message"`
}

type RuleOutputRouteListReq struct {
	g.Meta   `path:"/output-route/list" method:"get" tags:"规则引擎" summary:"获取规则输出任务列表"`
	Page     int    `json:"page" d:"1" v:"min:1"`
	PageSize int    `json:"pageSize" d:"10" v:"min:1|max:100"`
	Keyword  string `json:"keyword"`
	SinkType string `json:"sinkType"`
	Status   int    `json:"status" d:"-1"`
}

type RuleOutputRouteListRes struct {
	Items []RuleOutputRouteItem `json:"items"`
	Total int                   `json:"total"`
}

type RuleOutputRouteItem struct {
	Id        int64          `json:"id,string"`
	TenantId  string         `json:"tenantId"`
	SinkId    int64          `json:"sinkId,string"`
	SinkCode  string         `json:"sinkCode"`
	SinkType  string         `json:"sinkType"`
	Name      string         `json:"name"`
	Code      string         `json:"code"`
	EventType string         `json:"eventType"`
	Config    map[string]any `json:"config"`
	Status    int            `json:"status"`
	Remark    string         `json:"remark"`
	CreatedAt string         `json:"createdAt"`
}

type RuleOutputRouteEditReq struct {
	g.Meta    `path:"/output-route/edit" method:"post" tags:"规则引擎" summary:"创建或更新规则输出任务"`
	Id        int64          `json:"id"`
	SinkId    int64          `json:"sinkId" v:"required#请选择数据输出"`
	Name      string         `json:"name" v:"required#输出任务名称不能为空"`
	Code      string         `json:"code" v:"required#输出任务编码不能为空"`
	EventType string         `json:"eventType"`
	Config    map[string]any `json:"config"`
	Status    int            `json:"status" d:"1"`
	Remark    string         `json:"remark"`
}

type RuleOutputRouteEditRes struct {
	Id int64 `json:"id,string"`
}

type RuleOutputRouteDeleteReq struct {
	g.Meta `path:"/output-route/delete" method:"post" tags:"规则引擎" summary:"删除规则输出任务"`
	Ids    []int64 `json:"ids" v:"required#请选择要删除的输出任务"`
}

type RuleOutputRouteDeleteRes struct{}

type RuleOutputRouteStatusReq struct {
	g.Meta `path:"/output-route/status" method:"post" tags:"规则引擎" summary:"启停规则输出任务"`
	Id     int64 `json:"id" v:"required#输出任务ID不能为空"`
	Status int   `json:"status" v:"required|in:0,1#状态不能为空|状态值无效"`
}

type RuleOutputRouteStatusRes struct{}

type RuleIngestReq struct {
	g.Meta     `path:"/ingest" method:"post" tags:"规则引擎" summary:"HTTP 数据输入事件"`
	TenantId   string         `json:"tenantId"`
	SourceCode string         `json:"sourceCode" v:"required#数据输入编码不能为空"`
	EventType  string         `json:"eventType"`
	Token      string         `json:"token"`
	Payload    map[string]any `json:"payload"`
}

type RuleIngestRes struct {
	Decision string   `json:"decision"`
	Reason   string   `json:"reason"`
	EventId  int64    `json:"eventId,string"`
	RuleIds  []string `json:"ruleIds"`
}

type RuleSetListReq struct {
	g.Meta   `path:"/set/list" method:"get" tags:"规则引擎" summary:"获取规则集列表"`
	Page     int    `json:"page" d:"1" v:"min:1"`
	PageSize int    `json:"pageSize" d:"20" v:"min:1|max:100"`
	Keyword  string `json:"keyword"`
	Scene    string `json:"scene"`
	Status   int    `json:"status" d:"-1"`
}

type RuleSetListRes struct {
	Items []RuleSetItem `json:"items"`
	Total int           `json:"total"`
}

type RuleSetItem struct {
	Id        int64  `json:"id,string"`
	TenantId  string `json:"tenantId"`
	Scope     string `json:"scope"`
	Name      string `json:"name"`
	Code      string `json:"code"`
	Scene     string `json:"scene"`
	Status    int    `json:"status"`
	Sort      int    `json:"sort"`
	Remark    string `json:"remark"`
	CreatedAt string `json:"createdAt"`
}

type RuleSetEditReq struct {
	g.Meta `path:"/set/edit" method:"post" tags:"规则引擎" summary:"创建或更新规则集"`
	Id     int64  `json:"id"`
	Scope  string `json:"scope" d:"tenant"`
	Name   string `json:"name" v:"required#规则集名称不能为空"`
	Code   string `json:"code" v:"required#规则集编码不能为空"`
	Scene  string `json:"scene" d:"risk"`
	Status int    `json:"status" d:"1"`
	Sort   int    `json:"sort"`
	Remark string `json:"remark"`
}

type RuleSetEditRes struct {
	Id int64 `json:"id,string"`
}

type RuleSetDeleteReq struct {
	g.Meta `path:"/set/delete" method:"post" tags:"规则引擎" summary:"删除规则集"`
	Ids    []int64 `json:"ids" v:"required#请选择要删除的规则集"`
}

type RuleSetDeleteRes struct{}

type RuleSetStatusReq struct {
	g.Meta `path:"/set/status" method:"post" tags:"规则引擎" summary:"启停规则集"`
	Id     int64 `json:"id" v:"required#规则集ID不能为空"`
	Status int   `json:"status" v:"required|in:0,1#状态不能为空|状态值无效"`
}

type RuleSetStatusRes struct{}

type RuleListReq struct {
	g.Meta    `path:"/list" method:"get" tags:"规则引擎" summary:"获取规则列表"`
	Page      int    `json:"page" d:"1" v:"min:1"`
	PageSize  int    `json:"pageSize" d:"10" v:"min:1|max:100"`
	SetId     int64  `json:"setId"`
	Keyword   string `json:"keyword"`
	EventType string `json:"eventType"`
	Status    int    `json:"status" d:"-1"`
}

type RuleListRes struct {
	Items []RuleItem `json:"items"`
	Total int        `json:"total"`
}

type RuleItem struct {
	Id                  int64            `json:"id,string"`
	TenantId            string           `json:"tenantId"`
	SetId               int64            `json:"setId,string"`
	Scope               string           `json:"scope"`
	Name                string           `json:"name"`
	Code                string           `json:"code"`
	EventType           string           `json:"eventType"`
	DecisionType        string           `json:"decisionType"`
	Decision            string           `json:"decision"`
	ConditionExpression string           `json:"conditionExpression"`
	ConditionJson       map[string]any   `json:"conditionJson"`
	Priority            int              `json:"priority"`
	StopOnMatch         bool             `json:"stopOnMatch"`
	Status              int              `json:"status"`
	Remark              string           `json:"remark"`
	CreatedAt           string           `json:"createdAt"`
	Actions             []RuleActionItem `json:"actions"`
}

type RuleActionItem struct {
	Id           int64          `json:"id,string"`
	RuleId       int64          `json:"ruleId,string"`
	ActionType   string         `json:"actionType"`
	ActionParams map[string]any `json:"actionParams"`
	Sort         int            `json:"sort"`
	Status       int            `json:"status"`
}

type RuleEditReq struct {
	g.Meta              `path:"/edit" method:"post" tags:"规则引擎" summary:"创建或更新规则"`
	Id                  int64             `json:"id"`
	SetId               int64             `json:"setId"`
	Scope               string            `json:"scope" d:"tenant"`
	Name                string            `json:"name" v:"required#规则名称不能为空"`
	Code                string            `json:"code"`
	EventType           string            `json:"eventType" v:"required#事件模型不能为空"`
	DecisionType        string            `json:"decisionType" d:"event"`
	Decision            string            `json:"decision" d:"allow"`
	ConditionExpression string            `json:"conditionExpression" d:"true"`
	ConditionJson       map[string]any    `json:"conditionJson"`
	Priority            int               `json:"priority"`
	StopOnMatch         bool              `json:"stopOnMatch"`
	Status              int               `json:"status" d:"1"`
	Remark              string            `json:"remark"`
	Actions             []RuleActionInput `json:"actions"`
}

type RuleActionInput struct {
	ActionType   string         `json:"actionType" v:"required#动作类型不能为空"`
	ActionParams map[string]any `json:"actionParams"`
	Sort         int            `json:"sort"`
	Status       int            `json:"status" d:"1"`
}

type RuleEditRes struct {
	Id int64 `json:"id,string"`
}

type RuleDeleteReq struct {
	g.Meta `path:"/delete" method:"post" tags:"规则引擎" summary:"删除规则"`
	Ids    []int64 `json:"ids" v:"required#请选择要删除的规则"`
}

type RuleDeleteRes struct{}

type RuleStatusReq struct {
	g.Meta `path:"/status" method:"post" tags:"规则引擎" summary:"启停规则"`
	Id     int64 `json:"id" v:"required#规则ID不能为空"`
	Status int   `json:"status" v:"required|in:0,1#状态不能为空|状态值无效"`
}

type RuleStatusRes struct{}

type RuleTestReq struct {
	g.Meta              `path:"/test" method:"post" tags:"规则引擎" summary:"测试规则"`
	EventType           string            `json:"eventType"`
	ConditionExpression string            `json:"conditionExpression" v:"required#CEL 表达式不能为空"`
	Context             map[string]any    `json:"context"`
	Actions             []RuleActionInput `json:"actions"`
}

type RuleTestRes struct {
	Matched bool   `json:"matched"`
	Error   string `json:"error"`
}

type RuleEventSchemaListReq struct {
	g.Meta    `path:"/event-schema/list" method:"get" tags:"规则引擎" summary:"获取事件字段字典"`
	EventType string `json:"eventType"`
	Keyword   string `json:"keyword"`
	Status    int    `json:"status" d:"-1"`
}

type RuleEventSchemaListRes []RuleEventSchemaItem

type RuleEventSchemaItem struct {
	Id        int64            `json:"id,string"`
	TenantId  string           `json:"tenantId"`
	Scope     string           `json:"scope"`
	EventType string           `json:"eventType"`
	Title     string           `json:"title"`
	Fields    []RuleFieldItem  `json:"fields"`
	Examples  []map[string]any `json:"examples"`
	Status    int              `json:"status"`
	Remark    string           `json:"remark"`
	CreatedAt string           `json:"createdAt"`
}

type RuleFieldItem struct {
	Name        string   `json:"name"`
	Type        string   `json:"type"`
	Title       string   `json:"title"`
	Required    bool     `json:"required"`
	Default     any      `json:"default"`
	Enums       []string `json:"enums"`
	JsonPath    string   `json:"jsonPath"`
	Description string   `json:"description"`
}

type RuleEventSchemaEditReq struct {
	g.Meta    `path:"/event-schema/edit" method:"post" tags:"规则引擎" summary:"创建或更新事件模型"`
	Id        int64            `json:"id"`
	Scope     string           `json:"scope" d:"tenant"`
	EventType string           `json:"eventType" v:"required#事件模型不能为空"`
	Title     string           `json:"title" v:"required#事件名称不能为空"`
	Fields    []RuleFieldItem  `json:"fields" v:"required#字段模型不能为空"`
	Examples  []map[string]any `json:"examples"`
	Status    int              `json:"status" d:"1"`
	Remark    string           `json:"remark"`
}

type RuleEventSchemaEditRes struct {
	Id int64 `json:"id,string"`
}

type RuleEventSchemaDeleteReq struct {
	g.Meta `path:"/event-schema/delete" method:"post" tags:"规则引擎" summary:"删除事件模型"`
	Ids    []int64 `json:"ids" v:"required#请选择要删除的事件模型"`
}

type RuleEventSchemaDeleteRes struct{}

type RuleEventSchemaStatusReq struct {
	g.Meta `path:"/event-schema/status" method:"post" tags:"规则引擎" summary:"启停事件模型"`
	Id     int64 `json:"id" v:"required#事件模型ID不能为空"`
	Status int   `json:"status" v:"required|in:0,1#状态不能为空|状态值无效"`
}

type RuleEventSchemaStatusRes struct{}

type RuleActionListReq struct {
	g.Meta  `path:"/action/list" method:"get" tags:"规则引擎" summary:"获取动作定义"`
	Keyword string `json:"keyword"`
	Group   string `json:"group"`
	Status  int    `json:"status" d:"-1"`
}

type RuleActionListRes []RuleActionDefinition

type RuleActionDefinition struct {
	Id           int64             `json:"id,string"`
	TenantId     string            `json:"tenantId"`
	Scope        string            `json:"scope"`
	ActionType   string            `json:"actionType"`
	ExecutorType string            `json:"executorType"`
	Group        string            `json:"group"`
	Title        string            `json:"title"`
	Description  string            `json:"description"`
	AsyncOnly    bool              `json:"asyncOnly"`
	ParamSchema  map[string]string `json:"paramSchema"`
	ConfigSchema map[string]any    `json:"configSchema"`
	Status       int               `json:"status"`
	Remark       string            `json:"remark"`
	CreatedAt    string            `json:"createdAt"`
}

type RuleActionEditReq struct {
	g.Meta       `path:"/action/edit" method:"post" tags:"规则引擎" summary:"创建或更新动作定义"`
	Id           int64             `json:"id"`
	Scope        string            `json:"scope" d:"tenant"`
	ActionType   string            `json:"actionType" v:"required#动作类型不能为空"`
	ExecutorType string            `json:"executorType" v:"required#执行器类型不能为空"`
	Group        string            `json:"group" v:"required#动作分组不能为空"`
	Title        string            `json:"title" v:"required#动作名称不能为空"`
	Description  string            `json:"description"`
	AsyncOnly    bool              `json:"asyncOnly"`
	ParamSchema  map[string]string `json:"paramSchema"`
	ConfigSchema map[string]any    `json:"configSchema"`
	Status       int               `json:"status" d:"1"`
	Remark       string            `json:"remark"`
}

type RuleActionEditRes struct {
	Id int64 `json:"id,string"`
}

type RuleActionDeleteReq struct {
	g.Meta `path:"/action/delete" method:"post" tags:"规则引擎" summary:"删除动作定义"`
	Ids    []int64 `json:"ids" v:"required#请选择要删除的动作定义"`
}

type RuleActionDeleteRes struct{}

type RuleActionStatusReq struct {
	g.Meta `path:"/action/status" method:"post" tags:"规则引擎" summary:"启停动作定义"`
	Id     int64 `json:"id" v:"required#动作定义ID不能为空"`
	Status int   `json:"status" v:"required|in:0,1#状态不能为空|状态值无效"`
}

type RuleActionStatusRes struct{}

type RuleLogListReq struct {
	g.Meta    `path:"/log/list" method:"get" tags:"规则引擎" summary:"获取规则执行日志"`
	Page      int    `json:"page" d:"1" v:"min:1"`
	PageSize  int    `json:"pageSize" d:"10" v:"min:1|max:100"`
	RuleId    int64  `json:"ruleId"`
	EventType string `json:"eventType"`
	Matched   string `json:"matched"`
}

type RuleLogListRes struct {
	Items []RuleLogItem `json:"items"`
	Total int           `json:"total"`
}

type RuleLogItem struct {
	Id           int64  `json:"id,string"`
	RuleId       int64  `json:"ruleId,string"`
	EventType    string `json:"eventType"`
	Decision     string `json:"decision"`
	Matched      bool   `json:"matched"`
	Input        string `json:"input"`
	Output       string `json:"output"`
	ActionResult string `json:"actionResult"`
	Error        string `json:"error"`
	Duration     int    `json:"duration"`
	CreatedAt    string `json:"createdAt"`
}

type RuleIngestLogListReq struct {
	g.Meta     `path:"/ingest-log/list" method:"get" tags:"规则引擎" summary:"获取规则接入日志"`
	Page       int    `json:"page" d:"1" v:"min:1"`
	PageSize   int    `json:"pageSize" d:"10" v:"min:1|max:100"`
	SourceCode string `json:"sourceCode"`
	EventType  string `json:"eventType"`
	Status     string `json:"status"`
}

type RuleIngestLogListRes struct {
	Items []RuleIngestLogItem `json:"items"`
	Total int                 `json:"total"`
}

type RuleIngestLogItem struct {
	Id             int64  `json:"id,string"`
	SourceId       int64  `json:"sourceId,string"`
	SourceCode     string `json:"sourceCode"`
	EventType      string `json:"eventType"`
	Payload        string `json:"payload"`
	Decision       string `json:"decision"`
	MatchedRuleIds string `json:"matchedRuleIds"`
	Status         string `json:"status"`
	Error          string `json:"error"`
	CreatedAt      string `json:"createdAt"`
}

type RuleOutputLogListReq struct {
	g.Meta   `path:"/output-log/list" method:"get" tags:"规则引擎" summary:"获取规则输出日志"`
	Page     int    `json:"page" d:"1" v:"min:1"`
	PageSize int    `json:"pageSize" d:"10" v:"min:1|max:100"`
	SinkCode string `json:"sinkCode"`
	SinkType string `json:"sinkType"`
	Status   string `json:"status"`
}

type RuleOutputLogListRes struct {
	Items []RuleOutputLogItem `json:"items"`
	Total int                 `json:"total"`
}

type RuleOutputLogItem struct {
	Id        int64  `json:"id,string"`
	SinkId    int64  `json:"sinkId,string"`
	SinkCode  string `json:"sinkCode"`
	SinkType  string `json:"sinkType"`
	EventType string `json:"eventType"`
	Payload   string `json:"payload"`
	Status    string `json:"status"`
	Error     string `json:"error"`
	CreatedAt string `json:"createdAt"`
}

type RuleEventQueueListReq struct {
	g.Meta    `path:"/event-queue/list" method:"get" tags:"规则引擎" summary:"获取规则事件队列"`
	Page      int    `json:"page" d:"1" v:"min:1"`
	PageSize  int    `json:"pageSize" d:"10" v:"min:1|max:100"`
	EventType string `json:"eventType"`
	Status    string `json:"status"`
}

type RuleEventQueueListRes struct {
	Items []RuleEventQueueItem `json:"items"`
	Total int                  `json:"total"`
}

type RuleEventQueueItem struct {
	Id          int64  `json:"id,string"`
	EventType   string `json:"eventType"`
	Payload     string `json:"payload"`
	Status      string `json:"status"`
	RetryCount  int    `json:"retryCount"`
	Error       string `json:"error"`
	ScheduledAt string `json:"scheduledAt"`
	ProcessedAt string `json:"processedAt"`
	CreatedAt   string `json:"createdAt"`
}

type RuleEventQueueRetryReq struct {
	g.Meta `path:"/event-queue/retry" method:"post" tags:"规则引擎" summary:"重试规则事件队列"`
	Ids    []int64 `json:"ids" v:"required#请选择要重试的事件"`
}

type RuleEventQueueRetryRes struct{}

type RuleRuntimeStatsReq struct {
	g.Meta `path:"/runtime/stats" method:"get" tags:"规则引擎" summary:"获取规则运行统计"`
}

type RuleRuntimeStatsRes struct {
	PendingEvents int `json:"pendingEvents"`
	FailedEvents  int `json:"failedEvents"`
	TodayIngest   int `json:"todayIngest"`
	FailedOutputs int `json:"failedOutputs"`
}
