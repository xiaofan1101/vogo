package jobcenter

import (
	"encoding/json"
	"math"
	"strconv"
	"strings"
	"unicode/utf8"

	"vogo-agent-scriptspec"

	"vogo/internal/library/i18n"
	jobmodel "vogo/internal/model/jobcenter"
)

// supportedHandlers 是任务类型：http 由 Agent 替 Server 发请求；python、go 只能启动编进 Agent 程序的内置脚本。
var supportedHandlers = map[string]struct{}{
	handlerTypeHTTP: {}, scriptspec.TypePython: {}, scriptspec.TypeGo: {},
}

const (
	maxHandlerParamsBytes        = 256 * 1024
	maxTriggerParamsBytes        = 256 * 1024
	maxCompletionOutputBytes     = 1024 * 1024
	maxCompletionErrorBytes      = 64 * 1024
	maxPublicAgentLogChunkBytes  = 64 * 1024
	maxCompletionSerializedBytes = maxCompletionOutputBytes + maxCompletionErrorBytes + 32
	maxHTTPBodyBytes             = 128 * 1024
	maxHTTPHeaders               = 128
	maxHTTPHeaderNameBytes       = 128
	maxHTTPHeaderValueBytes      = 8192
	maxAgentLabels               = 64
	maxAgentCapabilities         = 32
	maxAgentSlots                = 1000
	maxAgentRunningAttempts      = maxAgentSlots
	maxAgentLeaseRenewals        = maxAgentSlots
	maxAgentCommandMessageBytes  = 1024
	// maxAgentScripts 是一个 Agent 注册时最多报的内置脚本数。脚本编进 Agent 程序、靠代码评审增加，256 个足够。
	maxAgentScripts = 256
	// maxAgentLabelKeyBytes、maxAgentLabelValueBytes 是 Agent 注册标签的键值上限。任务的 Agent 标签选择器沿用同一上限：
	// 能注册的标签都能被选中，更长的键值不可能匹配任何 Agent。
	maxAgentLabelKeyBytes   = 128
	maxAgentLabelValueBytes = 512
)

// 任务定义的文本与集合上限。任务定义会复制进每次执行的快照，任何字段都不能不限长度。
const (
	// 编码、名称、Cron 表达式和时区与 job_definition 的列宽一致，超长时返回明确的校验错误而不是数据库错误。
	maxJobCodeRunes           = 64
	maxJobNameRunes           = 128
	maxJobCronExpressionRunes = 128
	maxJobTimezoneRunes       = 64
	// maxJobDescriptionRunes 是任务描述的字符上限。描述只在任务详情中展示，不进入执行快照；2000 字足够写清用途和注意事项。
	maxJobDescriptionRunes = 2000
	// maxJobAgentSelectorPairs 是 Agent 标签选择器的键值对上限。选择器要求标签全部匹配，并复制进每次执行的快照；
	// Agent 最多注册 64 个标签，实际筛选通常只用环境、区域、机型等几项，20 对足够。
	maxJobAgentSelectorPairs = 20
	// maxJobDependencies 是单个任务的父任务依赖上限。保存时每条依赖都要锁定父任务并做一次递归成环检查，
	// 依赖数直接决定保存事务的大小；超过 20 个父任务的编排应拆分为中间任务。
	maxJobDependencies = 20
	// maxJobChildDependencies 是单个任务作为父任务时的子任务上限，与父任务上限对称。父任务每结束一次，
	// 都要对每个子任务做一整套触发前检查（锁行、读配置、路由、配额），子任务数直接决定结算事务的大小。
	maxJobChildDependencies = 20
	// dependencyCascadeTriggerBudget 是一次结算引发的依赖级联（含被跳过的子执行当场结算后继续向下触发）最多尝试触发的
	// 子任务数，沿用调度器每租户每轮最多新建 200 个执行的预算（schedulerTenantExecutionBudget）。
	dependencyCascadeTriggerBudget = 200
	// maxHTTPURLBytes 是 HTTP 任务 URL 的字节上限，与常见 Web 服务器和代理接受的请求行长度（8 KiB）一致。
	maxHTTPURLBytes = 8192
	// maxTriggerRequestIdRunes 是后台手动触发和开放接口触发的幂等键字符上限。幂等键拼进 trigger_key（varchar 128）：
	// 触发类型最长 14 个字符、任务 ID 最长 19 位，加两个分隔符后留给幂等键的不到 93 个字符，取 64。
	maxTriggerRequestIdRunes = 64
	// maxExecutionActionReasonRunes 是取消、重试原因的字符上限。原因会写进执行本身和它全部未结束的分片、尝试，
	// 重试时还进入新执行的触发参数；500 字足够说明原因，1000 个分片的执行取消一次最多写入约 3 MB。
	maxExecutionActionReasonRunes = 500
)

func effectiveAgentLogChunkBytes(configured int) int {
	return min(configured, maxPublicAgentLogChunkBytes)
}

// isScriptHandler 判断任务类型是不是内置脚本（python、go）。管理这类任务要有脚本任务权限。
func isScriptHandler(handlerType string) bool {
	switch strings.TrimSpace(handlerType) {
	case scriptspec.TypePython, scriptspec.TypeGo:
		return true
	default:
		return false
	}
}

// scriptHandlerTypes 是内置脚本的任务类型，用于按类型筛选的查询。
func scriptHandlerTypes() []string {
	return []string{scriptspec.TypePython, scriptspec.TypeGo}
}

func validateScriptJobPermission(handlerType string, hasScriptPermission bool) error {
	if isScriptHandler(handlerType) && !hasScriptPermission {
		return permissionError("job.script_permission_required")
	}
	return nil
}

func validateJobInput(input jobmodel.JobCreateInput) error {
	if input.EnvironmentId <= 0 || strings.TrimSpace(input.Code) == "" || strings.TrimSpace(input.Name) == "" {
		return inputError("job.job_basic_fields_required")
	}
	if err := validateJobDefinitionText(input); err != nil {
		return err
	}
	if err := validateJobAgentSelector(input.AgentSelector); err != nil {
		return err
	}
	if len(input.Dependencies) > maxJobDependencies {
		return inputError("job.dependencies_too_many")
	}
	if err := ValidateSchedule(ScheduleSpec{
		Type: input.ScheduleType, CronExpression: input.CronExpression,
		IntervalSeconds: int64(input.IntervalSeconds), Timezone: input.Timezone,
	}); err != nil {
		return err
	}
	if err := validateScheduleMinInterval(ScheduleSpec{
		Type: input.ScheduleType, CronExpression: input.CronExpression, IntervalSeconds: int64(input.IntervalSeconds),
	}); err != nil {
		return err
	}
	if _, ok := supportedHandlers[strings.TrimSpace(input.HandlerType)]; !ok {
		return inputError("job.handler_type_unsupported")
	}
	if err := validateHandlerParams(input.HandlerType, input.HandlerParams, secretParamNames(input.SecretParams)); err != nil {
		return err
	}
	if input.TimeoutSeconds < 0 || input.RetryCount < 0 || input.RetryIntervalSeconds < 0 || input.ShardCount < 1 || input.MaxConcurrency < 1 {
		return inputError("job.execution_params_out_of_range")
	}
	if input.ShardCount > maxJobShardCount {
		return inputError("job.shard_count_too_large")
	}
	switch input.MisfirePolicy {
	case "ignore", "fire_once", "catch_up":
	default:
		return inputError("job.misfire_policy_invalid")
	}
	if input.Timezone == "" {
		input.Timezone = "Asia/Shanghai"
	}
	seenDependencies := make(map[int64]struct{}, len(input.Dependencies))
	for _, dependency := range input.Dependencies {
		if dependency.JobId <= 0 {
			return inputError("job.dependency_job_id_invalid")
		}
		if _, exists := seenDependencies[dependency.JobId]; exists {
			return inputError("job.dependency_duplicate")
		}
		seenDependencies[dependency.JobId] = struct{}{}
	}
	return nil
}

// validateJobDefinitionText 按字符数校验任务定义的文本字段，与 api 层 length/max-length 规则一致；服务内部调用方也经过这里。
func validateJobDefinitionText(input jobmodel.JobCreateInput) error {
	// 提示编码与 api 层校验标签共用，文案里的上限与这里的常量一致。
	for _, field := range []struct {
		key      string
		value    string
		maxRunes int
	}{
		{"job.code_too_long", input.Code, maxJobCodeRunes},
		{"job.name_too_long", input.Name, maxJobNameRunes},
		{"job.description_too_long", input.Description, maxJobDescriptionRunes},
		{"job.cron_expression_too_long", input.CronExpression, maxJobCronExpressionRunes},
		{"job.timezone_too_long", input.Timezone, maxJobTimezoneRunes},
	} {
		if utf8.RuneCountInString(field.value) > field.maxRunes {
			return inputError(field.key)
		}
	}
	return nil
}

// validateJobAgentSelector 限制选择器的键值对数量和键值长度；键值长度与 Agent 注册标签相同。
func validateJobAgentSelector(selector map[string]string) error {
	if len(selector) > maxJobAgentSelectorPairs {
		return inputError("job.agent_selector_too_many")
	}
	for key, value := range selector {
		if strings.TrimSpace(key) == "" || len(key) > maxAgentLabelKeyBytes || len(value) > maxAgentLabelValueBytes {
			return inputError("job.agent_selector_entry_invalid", i18n.Params{"keyMax": maxAgentLabelKeyBytes, "valueMax": maxAgentLabelValueBytes})
		}
	}
	return nil
}

// validateExecutionActionReason 校验取消、重试原因。原因会写进执行的全部未结束分片和尝试，后台接口和内部调用方都经过这里。
func validateExecutionActionReason(reason string) error {
	if utf8.RuneCountInString(reason) > maxExecutionActionReasonRunes {
		return inputError("job.action_reason_too_long", i18n.Params{"max": maxExecutionActionReasonRunes})
	}
	if strings.ContainsRune(reason, '\x00') {
		return inputError("job.action_reason_null_char")
	}
	return nil
}

// validateTriggerRequestId 校验后台手动触发和开放接口触发的幂等键长度，避免拼出的 trigger_key 超过列宽。
func validateTriggerRequestId(requestId string) error {
	if utf8.RuneCountInString(requestId) > maxTriggerRequestIdRunes {
		return inputError("job.request_id_too_long")
	}
	return nil
}

func validateTriggerParams(params map[string]any) error {
	raw, err := json.Marshal(normalizedJSONObject(params))
	if err != nil || len(raw) > maxTriggerParamsBytes {
		return inputError("job.trigger_params_too_large")
	}
	return nil
}

func validateAgentCompletionPayload(output, errorMessage string) error {
	if strings.ContainsRune(output, '\x00') || strings.ContainsRune(errorMessage, '\x00') {
		return inputError("job.completion_null_char")
	}
	if len([]byte(output)) > maxCompletionOutputBytes {
		return inputError("job.completion_output_too_large")
	}
	if len([]byte(errorMessage)) > maxCompletionErrorBytes {
		return inputError("job.completion_error_too_large")
	}
	raw, err := json.Marshal([]string{output, errorMessage})
	if err != nil || len(raw) > maxCompletionSerializedBytes {
		return inputError("job.completion_too_large")
	}
	return nil
}

func validateAgentRegisterPayload(input jobmodel.AgentRegisterInput) ([]string, error) {
	if input.TotalSlots <= 0 || input.TotalSlots > maxAgentSlots {
		return nil, inputError("job.agent_total_slots_out_of_range")
	}
	if strings.TrimSpace(input.Hostname) == "" || len([]byte(input.Hostname)) > 255 {
		return nil, inputError("job.agent_hostname_invalid")
	}
	if strings.TrimSpace(input.Version) == "" || len([]byte(input.Version)) > 32 ||
		len([]byte(input.Os)) > 32 || len([]byte(input.Arch)) > 32 {
		return nil, inputError("job.agent_platform_invalid")
	}
	if len(input.Labels) > maxAgentLabels {
		return nil, inputError("job.agent_labels_too_many")
	}
	for key, value := range input.Labels {
		if strings.TrimSpace(key) == "" || len(key) > maxAgentLabelKeyBytes || len(value) > maxAgentLabelValueBytes {
			return nil, inputError("job.agent_label_invalid")
		}
	}
	if err := validateAgentScripts(input.Scripts); err != nil {
		return nil, err
	}
	return validateAgentCapabilities(input.Capabilities)
}

// validateAgentScripts 校验 Agent 报上来的内置脚本说明：个数有上限，每份说明都要合规，同一类型里不能重名。
func validateAgentScripts(items []scriptspec.Spec) error {
	if len(items) > maxAgentScripts {
		return inputError("job.agent_scripts_too_many")
	}
	seen := make(map[string]struct{}, len(items))
	for _, item := range items {
		if err := scriptspec.ValidateSpec(item); err != nil {
			return inputError("job.agent_script_invalid")
		}
		key := item.Type + "/" + item.Name
		if _, exists := seen[key]; exists {
			return inputError("job.agent_script_invalid")
		}
		seen[key] = struct{}{}
	}
	return nil
}

func validateAgentHeartbeatPayload(input jobmodel.AgentHeartbeatInput) error {
	if input.TotalSlots <= 0 || input.TotalSlots > maxAgentSlots || input.AvailableSlots < 0 || input.AvailableSlots > input.TotalSlots {
		return inputError("job.agent_slots_invalid")
	}
	if len(input.Running) > maxAgentRunningAttempts || len(input.Running) > input.TotalSlots {
		return inputError("job.agent_running_too_many")
	}
	seen := make(map[int64]struct{}, len(input.Running))
	for _, running := range input.Running {
		if running.ExecutionId <= 0 || running.JobId <= 0 || running.ShardId < 0 || running.AttemptId <= 0 || running.LeaseToken <= 0 ||
			strings.TrimSpace(running.HandlerName) == "" || len([]byte(running.HandlerName)) > 128 ||
			len([]byte(running.StartedAt)) > 64 || running.LastLogSeq > uint64(math.MaxInt64) {
			return inputError("job.agent_running_invalid")
		}
		if _, err := protocolTime(running.StartedAt); err != nil {
			return inputError("job.agent_running_start_invalid")
		}
		if _, exists := seen[running.AttemptId]; exists {
			return inputError("job.agent_running_duplicate")
		}
		seen[running.AttemptId] = struct{}{}
	}
	return nil
}

func validateAgentPollCapabilities(items []string) ([]string, error) {
	return validateAgentCapabilities(items)
}

func validateAgentPollSlots(availableSlots int) error {
	if availableSlots < 0 || availableSlots > maxAgentSlots {
		return inputError("job.agent_available_slots_out_of_range")
	}
	return nil
}

func validateAgentRenewItems(items []jobmodel.AgentLeaseRef) error {
	if len(items) == 0 || len(items) > maxAgentLeaseRenewals {
		return inputError("job.agent_renew_count_invalid")
	}
	for _, item := range items {
		if item.AttemptId <= 0 || item.LeaseToken <= 0 {
			return inputError("job.agent_renew_ref_invalid")
		}
	}
	return nil
}

func validateAgentCapabilities(items []string) ([]string, error) {
	if len(items) == 0 || len(items) > maxAgentCapabilities {
		return nil, inputError("job.agent_capabilities_count_invalid")
	}
	for _, item := range items {
		capability := strings.ToLower(strings.TrimSpace(item))
		if _, supported := supportedHandlers[capability]; !supported {
			return nil, inputError("job.agent_capability_unsupported", i18n.Params{"capability": strconv.Quote(item)})
		}
	}
	return normalizeCapabilities(items), nil
}

func validateAgentCommandAckPayload(input jobmodel.AgentCommandAckInput) error {
	if strings.TrimSpace(input.CommandId) == "" || len([]byte(input.CommandId)) > 128 || len([]byte(input.Message)) > maxAgentCommandMessageBytes {
		return inputError("job.agent_command_ack_invalid")
	}
	if input.Status != "accepted" && input.Status != "completed" && input.Status != "failed" {
		return inputError("job.command_ack_status_invalid")
	}
	return nil
}

func validateAgentLogChunks(chunks []jobmodel.AgentLogChunk, maxContentBytes int) error {
	if len(chunks) == 0 || len(chunks) > 200 {
		return inputError("job.agent_log_chunk_count_invalid")
	}
	for _, chunk := range chunks {
		if chunk.ExecutionId <= 0 || chunk.JobId <= 0 || chunk.ShardId < 0 || chunk.AttemptId <= 0 || chunk.LeaseToken <= 0 ||
			chunk.Seq == 0 || chunk.Seq > uint64(math.MaxInt64) {
			return inputError("job.agent_log_ref_invalid")
		}
		if len([]byte(chunk.Content)) == 0 || len([]byte(chunk.Content)) > maxContentBytes {
			return inputError("job.log_chunk_too_large")
		}
		if strings.ContainsRune(chunk.Content, '\x00') {
			return inputError("job.log_chunk_null_char")
		}
		if chunk.Stream != "stdout" && chunk.Stream != "stderr" {
			return inputError("job.log_stream_type_invalid")
		}
		if len([]byte(chunk.CreatedAt)) > 64 {
			return inputError("job.log_time_invalid")
		}
		if _, err := protocolTime(chunk.CreatedAt); err != nil {
			return inputError("job.log_time_invalid")
		}
	}
	return nil
}

func decodeHandlerParams(raw []byte, target any) error {
	decoder := json.NewDecoder(strings.NewReader(string(raw)))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(target); err != nil {
		return inputError("job.handler_params_invalid")
	}
	return nil
}

func normalizeStatus(enabled bool) string {
	if enabled {
		return jobmodel.StatusEnabled
	}
	return jobmodel.StatusDisabled
}
