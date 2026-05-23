package v1

import "github.com/gogf/gf/v2/frame/g"

type DataIntegrationSourceListReq struct {
	g.Meta     `path:"/source/list" method:"get" tags:"数据集成" summary:"获取数据输入列表"`
	Page       int    `json:"page" d:"1" v:"min:1"`
	PageSize   int    `json:"pageSize" d:"10" v:"min:1|max:100"`
	Keyword    string `json:"keyword"`
	SourceType string `json:"sourceType"`
	Status     int    `json:"status" d:"-1"`
}

type DataIntegrationSourceListRes struct {
	Items []DataIntegrationSourceItem `json:"items"`
	Total int                         `json:"total"`
}

type DataIntegrationSourceItem struct {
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

type DataIntegrationSourceEditReq struct {
	g.Meta     `path:"/source/edit" method:"post" tags:"数据集成" summary:"创建或更新数据输入"`
	Id         int64          `json:"id"`
	Name       string         `json:"name" v:"required#数据输入名称不能为空"`
	Code       string         `json:"code" v:"required#数据输入编码不能为空"`
	SourceType string         `json:"sourceType" v:"required#数据输入类型不能为空"`
	Config     map[string]any `json:"config"`
	Status     int            `json:"status" d:"1"`
	Remark     string         `json:"remark"`
}

type DataIntegrationSourceEditRes struct {
	Id int64 `json:"id,string"`
}

type DataIntegrationSourceDeleteReq struct {
	g.Meta `path:"/source/delete" method:"post" tags:"数据集成" summary:"删除数据输入"`
	Ids    []int64 `json:"ids" v:"required#请选择要删除的数据输入"`
}

type DataIntegrationSourceDeleteRes struct{}

type DataIntegrationSourceStatusReq struct {
	g.Meta `path:"/source/status" method:"post" tags:"数据集成" summary:"启停数据输入"`
	Id     int64 `json:"id" v:"required#数据输入ID不能为空"`
	Status int   `json:"status" v:"required|in:0,1#状态不能为空|状态值无效"`
}

type DataIntegrationSourceStatusRes struct{}

type DataIntegrationSourceTestReq struct {
	g.Meta     `path:"/source/test" method:"post" tags:"数据集成" summary:"测试数据输入配置"`
	SourceType string         `json:"sourceType" v:"required#数据输入类型不能为空"`
	Config     map[string]any `json:"config"`
}

type DataIntegrationSourceTestRes struct {
	Success bool   `json:"success"`
	Message string `json:"message"`
}

type DataIntegrationCleanTaskListReq struct {
	g.Meta     `path:"/clean/list" method:"get" tags:"数据集成" summary:"获取数据清洗任务列表"`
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

type DataIntegrationCleanTaskListRes struct {
	Items []DataIntegrationCleanTaskItem `json:"items"`
	Total int                            `json:"total"`
}

type DataIntegrationCleanTaskItem struct {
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

type DataIntegrationCleanTaskEditReq struct {
	g.Meta           `path:"/clean/edit" method:"post" tags:"数据集成" summary:"创建或更新数据清洗任务"`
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

type DataIntegrationCleanTaskEditRes struct {
	Id int64 `json:"id,string"`
}

type DataIntegrationCleanTaskDeleteReq struct {
	g.Meta       `path:"/clean/delete" method:"post" tags:"数据集成" summary:"删除数据清洗任务"`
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

type DataIntegrationCleanTaskDeleteRes struct{}

type DataIntegrationCleanTaskStatusReq struct {
	g.Meta       `path:"/clean/status" method:"post" tags:"数据集成" summary:"启停数据清洗任务"`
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

type DataIntegrationCleanTaskStatusRes struct{}

type DataIntegrationCleanTaskTestReq struct {
	g.Meta   `path:"/clean/test" method:"post" tags:"数据集成" summary:"测试数据清洗任务配置"`
	SourceId int64          `json:"sourceId" v:"required#请选择数据输入"`
	Config   map[string]any `json:"config"`
}

type DataIntegrationCleanTaskTestRes struct {
	Success bool   `json:"success"`
	Message string `json:"message"`
}

type DataIntegrationCleanTaskSampleReq struct {
	g.Meta         `path:"/clean/sample" method:"post" tags:"数据集成" summary:"采样数据清洗字段"`
	Id             int64          `json:"id"`
	SourceId       int64          `json:"sourceId" v:"required#请选择数据输入"`
	Config         map[string]any `json:"config"`
	CleanConfig    map[string]any `json:"cleanConfig"`
	Limit          int            `json:"limit" d:"50" v:"min:1|max:500"`
	TimeoutSeconds int            `json:"timeoutSeconds" d:"10" v:"min:1|max:60"`
}

type DataIntegrationCleanTaskSampleRes struct {
	Items []DataIntegrationAgentFieldItem `json:"items"`
	Total int                             `json:"total"`
}

type DataIntegrationSinkListReq struct {
	g.Meta   `path:"/sink/list" method:"get" tags:"数据集成" summary:"获取输出目标列表"`
	Page     int    `json:"page" d:"1" v:"min:1"`
	PageSize int    `json:"pageSize" d:"10" v:"min:1|max:100"`
	Keyword  string `json:"keyword"`
	SinkType string `json:"sinkType"`
	Status   int    `json:"status" d:"-1"`
}

type DataIntegrationSinkListRes struct {
	Items []DataIntegrationSinkItem `json:"items"`
	Total int                       `json:"total"`
}

type DataIntegrationSinkItem struct {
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

type DataIntegrationSinkEditReq struct {
	g.Meta   `path:"/sink/edit" method:"post" tags:"数据集成" summary:"创建或更新输出目标"`
	Id       int64          `json:"id"`
	Name     string         `json:"name" v:"required#输出目标名称不能为空"`
	Code     string         `json:"code" v:"required#输出目标编码不能为空"`
	SinkType string         `json:"sinkType" v:"required#输出目标类型不能为空"`
	Config   map[string]any `json:"config"`
	Status   int            `json:"status" d:"1"`
	Remark   string         `json:"remark"`
}

type DataIntegrationSinkEditRes struct {
	Id int64 `json:"id,string"`
}

type DataIntegrationSinkDeleteReq struct {
	g.Meta `path:"/sink/delete" method:"post" tags:"数据集成" summary:"删除输出目标"`
	Ids    []int64 `json:"ids" v:"required#请选择要删除的输出目标"`
}

type DataIntegrationSinkDeleteRes struct{}

type DataIntegrationSinkStatusReq struct {
	g.Meta `path:"/sink/status" method:"post" tags:"数据集成" summary:"启停输出目标"`
	Id     int64 `json:"id" v:"required#输出目标ID不能为空"`
	Status int   `json:"status" v:"required|in:0,1#状态不能为空|状态值无效"`
}

type DataIntegrationSinkStatusRes struct{}

type DataIntegrationSinkTestReq struct {
	g.Meta   `path:"/sink/test" method:"post" tags:"数据集成" summary:"测试输出目标"`
	SinkType string         `json:"sinkType" v:"required#输出目标类型不能为空"`
	Config   map[string]any `json:"config"`
	Message  string         `json:"message"`
}

type DataIntegrationSinkTestRes struct {
	Success bool   `json:"success"`
	Message string `json:"message"`
}

type DataIntegrationIngestReq struct {
	g.Meta     `path:"/ingest" method:"post" tags:"数据集成" summary:"HTTP 数据输入事件"`
	TenantId   string         `json:"tenantId"`
	SourceCode string         `json:"sourceCode" v:"required#数据输入编码不能为空"`
	EventType  string         `json:"eventType"`
	Token      string         `json:"token"`
	Payload    map[string]any `json:"payload"`
}

type DataIntegrationIngestRes struct {
	Decision string   `json:"decision"`
	Reason   string   `json:"reason"`
	EventId  int64    `json:"eventId,string"`
	RuleIds  []string `json:"ruleIds"`
}

type DataIntegrationAgentEnrollReq struct {
	g.Meta       `path:"/agent/enroll" method:"post" tags:"数据集成" summary:"执行节点注册"`
	AgentId      string   `json:"agentId" v:"required#Agent ID不能为空"`
	Hostname     string   `json:"hostname"`
	Capabilities []string `json:"capabilities"`
	EnrollToken  string   `json:"enrollToken" v:"required#注册令牌不能为空"`
	CsrPem       string   `json:"csrPem" v:"required#CSR不能为空"`
}

type DataIntegrationAgentEnrollRes struct {
	AgentId          string `json:"agentId"`
	CertificatePem   string `json:"certificatePem"`
	CaCertificatePem string `json:"caCertificatePem"`
	Fingerprint      string `json:"fingerprint"`
	DispatchAllowed  bool   `json:"dispatchAllowed"`
}

type StrategySetListReq struct {
	g.Meta   `path:"/set/list" method:"get" tags:"策略引擎" summary:"获取策略集列表"`
	Page     int    `json:"page" d:"1" v:"min:1"`
	PageSize int    `json:"pageSize" d:"20" v:"min:1|max:100"`
	Keyword  string `json:"keyword"`
	Scene    string `json:"scene"`
	Status   int    `json:"status" d:"-1"`
}

type StrategySetListRes struct {
	Items []StrategySetItem `json:"items"`
	Total int               `json:"total"`
}

type StrategySetItem struct {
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

type StrategySetEditReq struct {
	g.Meta `path:"/set/edit" method:"post" tags:"策略引擎" summary:"创建或更新策略集"`
	Id     int64  `json:"id"`
	Scope  string `json:"scope" d:"tenant"`
	Name   string `json:"name" v:"required#策略集名称不能为空"`
	Code   string `json:"code" v:"required#策略集编码不能为空"`
	Scene  string `json:"scene" d:"risk"`
	Status int    `json:"status" d:"1"`
	Sort   int    `json:"sort"`
	Remark string `json:"remark"`
}

type StrategySetEditRes struct {
	Id int64 `json:"id,string"`
}

type StrategySetDeleteReq struct {
	g.Meta `path:"/set/delete" method:"post" tags:"策略引擎" summary:"删除策略集"`
	Ids    []int64 `json:"ids" v:"required#请选择要删除的策略集"`
}

type StrategySetDeleteRes struct{}

type StrategySetStatusReq struct {
	g.Meta `path:"/set/status" method:"post" tags:"策略引擎" summary:"启停策略集"`
	Id     int64 `json:"id" v:"required#策略集ID不能为空"`
	Status int   `json:"status" v:"required|in:0,1#状态不能为空|状态值无效"`
}

type StrategySetStatusRes struct{}

type StrategyListReq struct {
	g.Meta    `path:"/list" method:"get" tags:"策略引擎" summary:"获取策略列表"`
	Page      int    `json:"page" d:"1" v:"min:1"`
	PageSize  int    `json:"pageSize" d:"10" v:"min:1|max:100"`
	SetId     int64  `json:"setId"`
	Keyword   string `json:"keyword"`
	EventType string `json:"eventType"`
	Status    int    `json:"status" d:"-1"`
}

type StrategyListRes struct {
	Items []StrategyItem `json:"items"`
	Total int            `json:"total"`
}

type StrategyItem struct {
	Id                  int64                `json:"id,string"`
	TenantId            string               `json:"tenantId"`
	SetId               int64                `json:"setId,string"`
	Scope               string               `json:"scope"`
	Name                string               `json:"name"`
	Code                string               `json:"code"`
	EventType           string               `json:"eventType"`
	DecisionType        string               `json:"decisionType"`
	Decision            string               `json:"decision"`
	ConditionExpression string               `json:"conditionExpression"`
	ConditionJson       map[string]any       `json:"conditionJson"`
	Priority            int                  `json:"priority"`
	StopOnMatch         bool                 `json:"stopOnMatch"`
	Status              int                  `json:"status"`
	Remark              string               `json:"remark"`
	CreatedAt           string               `json:"createdAt"`
	Actions             []StrategyActionItem `json:"actions"`
}

type StrategyActionItem struct {
	Id           int64          `json:"id,string"`
	RuleId       int64          `json:"ruleId,string"`
	ActionType   string         `json:"actionType"`
	ActionParams map[string]any `json:"actionParams"`
	Sort         int            `json:"sort"`
	Status       int            `json:"status"`
}

type StrategyEditReq struct {
	g.Meta              `path:"/edit" method:"post" tags:"策略引擎" summary:"创建或更新策略"`
	Id                  int64                 `json:"id"`
	SetId               int64                 `json:"setId"`
	Scope               string                `json:"scope" d:"tenant"`
	Name                string                `json:"name" v:"required#策略名称不能为空"`
	Code                string                `json:"code"`
	EventType           string                `json:"eventType" v:"required#事件模型不能为空"`
	DecisionType        string                `json:"decisionType" d:"event"`
	Decision            string                `json:"decision" d:"allow"`
	ConditionExpression string                `json:"conditionExpression" d:"true"`
	ConditionJson       map[string]any        `json:"conditionJson"`
	Priority            int                   `json:"priority"`
	StopOnMatch         bool                  `json:"stopOnMatch"`
	Status              int                   `json:"status" d:"1"`
	Remark              string                `json:"remark"`
	Actions             []StrategyActionInput `json:"actions"`
}

type StrategyActionInput struct {
	ActionType   string         `json:"actionType" v:"required#动作类型不能为空"`
	ActionParams map[string]any `json:"actionParams"`
	Sort         int            `json:"sort"`
	Status       int            `json:"status" d:"1"`
}

type StrategyEditRes struct {
	Id int64 `json:"id,string"`
}

type StrategyDeleteReq struct {
	g.Meta `path:"/delete" method:"post" tags:"策略引擎" summary:"删除策略"`
	Ids    []int64 `json:"ids" v:"required#请选择要删除的策略"`
}

type StrategyDeleteRes struct{}

type StrategyStatusReq struct {
	g.Meta `path:"/status" method:"post" tags:"策略引擎" summary:"启停策略"`
	Id     int64 `json:"id" v:"required#策略ID不能为空"`
	Status int   `json:"status" v:"required|in:0,1#状态不能为空|状态值无效"`
}

type StrategyStatusRes struct{}

type StrategyTestReq struct {
	g.Meta              `path:"/test" method:"post" tags:"策略引擎" summary:"测试策略"`
	EventType           string                `json:"eventType"`
	ConditionExpression string                `json:"conditionExpression" v:"required#CEL 表达式不能为空"`
	Context             map[string]any        `json:"context"`
	Actions             []StrategyActionInput `json:"actions"`
}

type StrategyTestRes struct {
	Matched bool   `json:"matched"`
	Error   string `json:"error"`
}

type DataIntegrationFieldTemplateListReq struct {
	g.Meta    `path:"/field-template/list" method:"get" tags:"数据集成" summary:"获取字段模板"`
	EventType string `json:"eventType"`
	Keyword   string `json:"keyword"`
	Status    int    `json:"status" d:"-1"`
}

type DataIntegrationFieldTemplateListRes []DataIntegrationFieldTemplateItem

type DataIntegrationFieldTemplateItem struct {
	Id        int64                      `json:"id,string"`
	TenantId  string                     `json:"tenantId"`
	Scope     string                     `json:"scope"`
	EventType string                     `json:"eventType"`
	Title     string                     `json:"title"`
	Fields    []DataIntegrationFieldItem `json:"fields"`
	Examples  []map[string]any           `json:"examples"`
	Status    int                        `json:"status"`
	Remark    string                     `json:"remark"`
	CreatedAt string                     `json:"createdAt"`
}

type DataIntegrationFieldItem struct {
	Name        string   `json:"name"`
	Type        string   `json:"type"`
	Title       string   `json:"title"`
	Required    bool     `json:"required"`
	Default     any      `json:"default"`
	Enums       []string `json:"enums"`
	JsonPath    string   `json:"jsonPath"`
	Description string   `json:"description"`
}

type DataIntegrationFieldTemplateEditReq struct {
	g.Meta    `path:"/field-template/edit" method:"post" tags:"数据集成" summary:"创建或更新字段模板"`
	Id        int64                      `json:"id"`
	Scope     string                     `json:"scope" d:"tenant"`
	EventType string                     `json:"eventType" v:"required#事件模型不能为空"`
	Title     string                     `json:"title" v:"required#事件名称不能为空"`
	Fields    []DataIntegrationFieldItem `json:"fields" v:"required#字段模型不能为空"`
	Examples  []map[string]any           `json:"examples"`
	Status    int                        `json:"status" d:"1"`
	Remark    string                     `json:"remark"`
}

type DataIntegrationFieldTemplateEditRes struct {
	Id int64 `json:"id,string"`
}

type DataIntegrationFieldTemplateDeleteReq struct {
	g.Meta `path:"/field-template/delete" method:"post" tags:"数据集成" summary:"删除字段模板"`
	Ids    []int64 `json:"ids" v:"required#请选择要删除的事件模型"`
}

type DataIntegrationFieldTemplateDeleteRes struct{}

type DataIntegrationFieldTemplateStatusReq struct {
	g.Meta `path:"/field-template/status" method:"post" tags:"数据集成" summary:"启停字段模板"`
	Id     int64 `json:"id" v:"required#事件模型ID不能为空"`
	Status int   `json:"status" v:"required|in:0,1#状态不能为空|状态值无效"`
}

type DataIntegrationFieldTemplateStatusRes struct{}

type StrategyEventSchemaListReq struct {
	g.Meta    `path:"/event-schema/list" method:"get" tags:"策略引擎" summary:"获取事件模型"`
	EventType string `json:"eventType"`
	Keyword   string `json:"keyword"`
	Status    int    `json:"status" d:"-1"`
}

type StrategyEventSchemaListRes = DataIntegrationFieldTemplateListRes
type StrategyEventSchemaItem = DataIntegrationFieldTemplateItem

type StrategyEventSchemaEditReq struct {
	g.Meta    `path:"/event-schema/edit" method:"post" tags:"策略引擎" summary:"创建或更新事件模型"`
	Id        int64                      `json:"id"`
	Scope     string                     `json:"scope" d:"tenant"`
	EventType string                     `json:"eventType" v:"required#事件模型不能为空"`
	Title     string                     `json:"title" v:"required#事件名称不能为空"`
	Fields    []DataIntegrationFieldItem `json:"fields" v:"required#字段模型不能为空"`
	Examples  []map[string]any           `json:"examples"`
	Status    int                        `json:"status" d:"1"`
	Remark    string                     `json:"remark"`
}

type StrategyEventSchemaEditRes = DataIntegrationFieldTemplateEditRes

type StrategyEventSchemaDeleteReq struct {
	g.Meta `path:"/event-schema/delete" method:"post" tags:"策略引擎" summary:"删除事件模型"`
	Ids    []int64 `json:"ids" v:"required#请选择要删除的事件模型"`
}

type StrategyEventSchemaDeleteRes struct{}

type StrategyEventSchemaStatusReq struct {
	g.Meta `path:"/event-schema/status" method:"post" tags:"策略引擎" summary:"启停事件模型"`
	Id     int64 `json:"id" v:"required#事件模型ID不能为空"`
	Status int   `json:"status" v:"required|in:0,1#状态不能为空|状态值无效"`
}

type StrategyEventSchemaStatusRes struct{}

type StrategyActionListReq struct {
	g.Meta  `path:"/action/list" method:"get" tags:"策略引擎" summary:"获取动作定义"`
	Keyword string `json:"keyword"`
	Group   string `json:"group"`
	Status  int    `json:"status" d:"-1"`
}

type StrategyActionListRes []StrategyActionDefinition

type StrategyActionDefinition struct {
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

type StrategyActionEditReq struct {
	g.Meta       `path:"/action/edit" method:"post" tags:"策略引擎" summary:"创建或更新动作定义"`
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

type StrategyActionEditRes struct {
	Id int64 `json:"id,string"`
}

type StrategyActionDeleteReq struct {
	g.Meta `path:"/action/delete" method:"post" tags:"策略引擎" summary:"删除动作定义"`
	Ids    []int64 `json:"ids" v:"required#请选择要删除的动作定义"`
}

type StrategyActionDeleteRes struct{}

type StrategyActionStatusReq struct {
	g.Meta `path:"/action/status" method:"post" tags:"策略引擎" summary:"启停动作定义"`
	Id     int64 `json:"id" v:"required#动作定义ID不能为空"`
	Status int   `json:"status" v:"required|in:0,1#状态不能为空|状态值无效"`
}

type StrategyActionStatusRes struct{}

type StrategyLogListReq struct {
	g.Meta    `path:"/log/list" method:"get" tags:"策略引擎" summary:"获取策略执行日志"`
	Page      int    `json:"page" d:"1" v:"min:1"`
	PageSize  int    `json:"pageSize" d:"10" v:"min:1|max:100"`
	RuleId    int64  `json:"ruleId"`
	EventType string `json:"eventType"`
	Matched   string `json:"matched"`
}

type StrategyLogListRes struct {
	Items []StrategyLogItem `json:"items"`
	Total int               `json:"total"`
}

type StrategyLogItem struct {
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

type StrategyIngestLogListReq struct {
	g.Meta     `path:"/ingest-log/list" method:"get" tags:"策略引擎" summary:"获取策略接入日志"`
	Page       int    `json:"page" d:"1" v:"min:1"`
	PageSize   int    `json:"pageSize" d:"10" v:"min:1|max:100"`
	SourceCode string `json:"sourceCode"`
	EventType  string `json:"eventType"`
	Status     string `json:"status"`
}

type StrategyIngestLogListRes struct {
	Items []StrategyIngestLogItem `json:"items"`
	Total int                     `json:"total"`
}

type StrategyIngestLogItem struct {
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

type StrategyOutputLogListReq struct {
	g.Meta   `path:"/output-log/list" method:"get" tags:"策略引擎" summary:"获取策略输出日志"`
	Page     int    `json:"page" d:"1" v:"min:1"`
	PageSize int    `json:"pageSize" d:"10" v:"min:1|max:100"`
	SinkCode string `json:"sinkCode"`
	SinkType string `json:"sinkType"`
	Status   string `json:"status"`
}

type StrategyOutputLogListRes struct {
	Items []StrategyOutputLogItem `json:"items"`
	Total int                     `json:"total"`
}

type StrategyOutputLogItem struct {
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

type StrategyEventQueueListReq struct {
	g.Meta    `path:"/event-queue/list" method:"get" tags:"策略引擎" summary:"获取策略事件队列"`
	Page      int    `json:"page" d:"1" v:"min:1"`
	PageSize  int    `json:"pageSize" d:"10" v:"min:1|max:100"`
	EventType string `json:"eventType"`
	Status    string `json:"status"`
}

type StrategyEventQueueListRes struct {
	Items []StrategyEventQueueItem `json:"items"`
	Total int                      `json:"total"`
}

type StrategyEventQueueItem struct {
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

type StrategyEventQueueRetryReq struct {
	g.Meta `path:"/event-queue/retry" method:"post" tags:"策略引擎" summary:"重试策略事件队列"`
	Ids    []int64 `json:"ids" v:"required#请选择要重试的事件"`
}

type StrategyEventQueueRetryRes struct{}

type StrategyRuntimeStatsReq struct {
	g.Meta `path:"/runtime/stats" method:"get" tags:"策略引擎" summary:"获取策略运行统计"`
}

type StrategyRuntimeStatsRes struct {
	PendingEvents int `json:"pendingEvents"`
	FailedEvents  int `json:"failedEvents"`
	TodayIngest   int `json:"todayIngest"`
	FailedOutputs int `json:"failedOutputs"`
}

type DataIntegrationAgentListReq struct {
	g.Meta `path:"/agent/list" method:"get" tags:"数据集成" summary:"获取执行节点列表"`
}

type DataIntegrationAgentListRes struct {
	Items []DataIntegrationAgentItem `json:"items"`
	Total int                        `json:"total"`
}

type DataIntegrationAgentItem struct {
	AgentId         string   `json:"agentId"`
	Hostname        string   `json:"hostname"`
	Version         string   `json:"version"`
	Capabilities    []string `json:"capabilities"`
	DispatchAllowed bool     `json:"dispatchAllowed"`
	Online          bool     `json:"online"`
	TotalSlots      int      `json:"totalSlots"`
	AvailableSlots  int      `json:"availableSlots"`
	LastSeenAt      string   `json:"lastSeenAt"`
}

type DataIntegrationAgentFieldListReq struct {
	g.Meta `path:"/agent-field/list" method:"get" tags:"数据集成" summary:"获取执行节点采集字段列表"`
	TaskId int64 `json:"taskId" v:"required#数据清洗任务ID不能为空"`
}

type DataIntegrationAgentFieldListRes struct {
	Items []DataIntegrationAgentFieldItem `json:"items"`
	Total int                             `json:"total"`
}

type DataIntegrationAgentFieldItem struct {
	TaskId       int64            `json:"taskId,string"`
	FieldPath    string           `json:"fieldPath"`
	FieldType    string           `json:"fieldType"`
	TypeStats    map[string]int64 `json:"typeStats"`
	SampleValues []string         `json:"sampleValues"`
	Count        int64            `json:"count"`
	NullCount    int64            `json:"nullCount"`
	AgentIds     []string         `json:"agentIds"`
	FirstSeenAt  string           `json:"firstSeenAt"`
	LastSeenAt   string           `json:"lastSeenAt"`
}

type DataIntegrationAgentTaskListReq struct {
	g.Meta  `path:"/agent-task/list" method:"get" tags:"数据集成" summary:"获取执行节点运行任务列表"`
	AgentId string `json:"agentId"`
	TaskId  int64  `json:"taskId"`
}

type DataIntegrationAgentTaskListRes struct {
	Items []DataIntegrationAgentTaskItem `json:"items"`
	Total int                            `json:"total"`
}

type DataIntegrationAgentTaskItem struct {
	TenantId      string  `json:"tenantId"`
	AgentId       string  `json:"agentId"`
	TaskId        int64   `json:"taskId,string"`
	TaskCode      string  `json:"taskCode"`
	SourceType    string  `json:"sourceType"`
	Status        string  `json:"status"`
	ShardCount    int     `json:"shardCount"`
	ConfigVersion int64   `json:"configVersion"`
	ReadTps       float64 `json:"readTps"`
	CleanTps      float64 `json:"cleanTps"`
	OutputTps     float64 `json:"outputTps"`
	LastSeenAt    string  `json:"lastSeenAt"`
}

type DataIntegrationAgentShardListReq struct {
	g.Meta  `path:"/agent-shard/list" method:"get" tags:"数据集成" summary:"获取执行节点执行分片列表"`
	AgentId string `json:"agentId"`
	TaskId  int64  `json:"taskId"`
}

type DataIntegrationAgentShardListRes struct {
	Items []DataIntegrationAgentShardItem `json:"items"`
	Total int                             `json:"total"`
}

type DataIntegrationAgentShardItem struct {
	TenantId      string `json:"tenantId"`
	AgentId       string `json:"agentId"`
	TaskId        int64  `json:"taskId,string"`
	ShardKey      string `json:"shardKey"`
	Status        string `json:"status"`
	ConfigVersion int64  `json:"configVersion"`
	Checkpoint    string `json:"checkpoint"`
	LastSeenAt    string `json:"lastSeenAt"`
}
