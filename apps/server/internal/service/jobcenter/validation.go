package jobcenter

import (
	"encoding/json"
	"math"
	"path/filepath"
	"strings"
	"unicode/utf8"

	jobmodel "vogo/internal/model/jobcenter"
)

var supportedHandlers = map[string]struct{}{
	"http": {}, "command": {}, "shell": {}, "python": {},
	"nodejs": {}, "php": {}, "powershell": {},
}

const (
	maxHandlerParamsBytes        = 256 * 1024
	maxTriggerParamsBytes        = 256 * 1024
	maxCompletionOutputBytes     = 1024 * 1024
	maxCompletionErrorBytes      = 64 * 1024
	maxPublicAgentLogChunkBytes  = 64 * 1024
	maxCompletionSerializedBytes = maxCompletionOutputBytes + maxCompletionErrorBytes + 32
	maxScriptBytes               = 128 * 1024
	maxHTTPBodyBytes             = 128 * 1024
	maxProcessArgs               = 256
	maxProcessEnv                = 256
	maxHTTPHeaders               = 128
	maxAgentLabels               = 64
	maxAgentCapabilities         = 32
	maxAgentSlots                = 1000
	maxAgentRunningAttempts      = maxAgentSlots
	maxAgentLeaseRenewals        = maxAgentSlots
	maxAgentCommandMessageBytes  = 1024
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
	// maxCommandBytes 是命令任务 command 的字节上限。command 是可执行文件名或路径，与工作目录同按 Linux PATH_MAX（4096）限制。
	maxCommandBytes = 4096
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

func requiresTrustedExecution(handlerType string) bool {
	switch strings.TrimSpace(handlerType) {
	case "command", "shell", "python", "nodejs", "php", "powershell":
		return true
	default:
		return false
	}
}

func trustedExecutionHandlerTypes() []string {
	return []string{"command", "shell", "python", "nodejs", "php", "powershell"}
}

func validateTrustedJobExecution(handlerType string, trustedExecution, hasScriptPermission, requireScriptPermission bool) error {
	if !requiresTrustedExecution(handlerType) {
		return nil
	}
	if !trustedExecution {
		return businessErrorWrap(errRuntimeEnvironmentUnavailable, "脚本或命令任务只能使用已启用受信执行的运行环境")
	}
	if requireScriptPermission && !hasScriptPermission {
		return permissionError("无脚本任务权限")
	}
	return nil
}

func validateScriptJobPermission(handlerType string, hasScriptPermission bool) error {
	if requiresTrustedExecution(handlerType) && !hasScriptPermission {
		return permissionError("无脚本任务权限")
	}
	return nil
}

func validateJobSave(input jobmodel.JobSaveInput) error {
	if input.EnvironmentId <= 0 || strings.TrimSpace(input.Code) == "" || strings.TrimSpace(input.Name) == "" {
		return inputError("运行环境、任务编码和任务名称不能为空")
	}
	if err := validateJobDefinitionText(input); err != nil {
		return err
	}
	if err := validateJobAgentSelector(input.AgentSelector); err != nil {
		return err
	}
	if len(input.Dependencies) > maxJobDependencies {
		return inputErrorf("父任务依赖不能超过 %d 个", maxJobDependencies)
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
		return inputError("处理器类型不受 Agent 支持")
	}
	if err := validateHandlerParams(input.HandlerType, input.HandlerParams); err != nil {
		return err
	}
	if input.TimeoutSeconds < 0 || input.RetryCount < 0 || input.RetryIntervalSeconds < 0 || input.ShardCount < 1 || input.MaxConcurrency < 1 {
		return inputError("任务执行参数超出允许范围")
	}
	if input.ShardCount > maxJobShardCount {
		return inputErrorf("分片数不能超过 %d", maxJobShardCount)
	}
	switch input.MisfirePolicy {
	case "ignore", "fire_once", "catch_up":
	default:
		return inputError("调度过期策略不合法")
	}
	if input.Timezone == "" {
		input.Timezone = "Asia/Shanghai"
	}
	seenDependencies := make(map[int64]struct{}, len(input.Dependencies))
	for _, dependency := range input.Dependencies {
		if dependency.JobId <= 0 {
			return inputError("依赖任务 ID 无效")
		}
		if _, exists := seenDependencies[dependency.JobId]; exists {
			return inputError("依赖任务不能重复")
		}
		seenDependencies[dependency.JobId] = struct{}{}
	}
	return nil
}

// validateJobDefinitionText 按字符数校验任务定义的文本字段，与 api 层 length/max-length 规则一致；服务内部调用方也经过这里。
func validateJobDefinitionText(input jobmodel.JobSaveInput) error {
	for _, field := range []struct {
		label    string
		value    string
		maxRunes int
	}{
		{"任务编码", input.Code, maxJobCodeRunes},
		{"任务名称", input.Name, maxJobNameRunes},
		{"任务描述", input.Description, maxJobDescriptionRunes},
		{"Cron 表达式", input.CronExpression, maxJobCronExpressionRunes},
		{"时区", input.Timezone, maxJobTimezoneRunes},
	} {
		if utf8.RuneCountInString(field.value) > field.maxRunes {
			return inputErrorf("%s不能超过 %d 个字符", field.label, field.maxRunes)
		}
	}
	return nil
}

// validateJobAgentSelector 限制选择器的键值对数量和键值长度；键值长度与 Agent 注册标签相同。
func validateJobAgentSelector(selector map[string]string) error {
	if len(selector) > maxJobAgentSelectorPairs {
		return inputErrorf("Agent 标签选择器不能超过 %d 个键值对", maxJobAgentSelectorPairs)
	}
	for key, value := range selector {
		if strings.TrimSpace(key) == "" || len(key) > maxAgentLabelKeyBytes || len(value) > maxAgentLabelValueBytes {
			return inputErrorf("Agent 标签选择器的键不能为空且不超过 %d 字节，值不超过 %d 字节", maxAgentLabelKeyBytes, maxAgentLabelValueBytes)
		}
	}
	return nil
}

// validateExecutionActionReason 校验取消、重试原因。原因会写进执行的全部未结束分片和尝试，后台接口和内部调用方都经过这里。
func validateExecutionActionReason(reason string) error {
	if utf8.RuneCountInString(reason) > maxExecutionActionReasonRunes {
		return inputErrorf("操作原因不能超过 %d 个字符", maxExecutionActionReasonRunes)
	}
	if strings.ContainsRune(reason, '\x00') {
		return inputError("操作原因包含不支持的空字符")
	}
	return nil
}

// validateTriggerRequestId 校验后台手动触发和开放接口触发的幂等键长度，避免拼出的 trigger_key 超过列宽。
func validateTriggerRequestId(requestId string) error {
	if utf8.RuneCountInString(requestId) > maxTriggerRequestIdRunes {
		return inputErrorf("请求幂等键不能超过 %d 个字符", maxTriggerRequestIdRunes)
	}
	return nil
}

func validateHandlerParams(handlerType string, params map[string]any) error {
	if params == nil {
		params = map[string]any{}
	}
	raw, err := json.Marshal(params)
	if err != nil || len(raw) > maxHandlerParamsBytes {
		return inputError("处理器参数无法序列化或超过大小限制")
	}
	switch strings.TrimSpace(handlerType) {
	case "http":
		var payload struct {
			URL     string            `json:"url"`
			Method  string            `json:"method"`
			Headers map[string]string `json:"headers"`
			Body    string            `json:"body"`
		}
		if err = decodeHandlerParams(raw, &payload); err != nil {
			return err
		}
		if strings.TrimSpace(payload.URL) == "" {
			return inputError("HTTP 任务 URL 不能为空")
		}
		if len(payload.URL) > maxHTTPURLBytes {
			return inputErrorf("HTTP 任务 URL 不能超过 %d 字节", maxHTTPURLBytes)
		}
		method := strings.ToUpper(strings.TrimSpace(payload.Method))
		if method == "" {
			method = "GET"
		}
		allowedMethods := map[string]struct{}{"GET": {}, "POST": {}, "PUT": {}, "PATCH": {}, "DELETE": {}, "HEAD": {}}
		if _, ok := allowedMethods[method]; !ok {
			return inputError("HTTP 请求方法不受支持")
		}
		if len(payload.Headers) > maxHTTPHeaders || len([]byte(payload.Body)) > maxHTTPBodyBytes {
			return inputError("HTTP headers 或 body 超过大小限制")
		}
		for key, value := range payload.Headers {
			lower := strings.ToLower(strings.TrimSpace(key))
			if lower == "host" || lower == "connection" || lower == "proxy-authorization" ||
				lower == "x-vogo-shard-index" || lower == "x-vogo-shard-total" {
				return inputErrorf("HTTP header %q 不允许设置", key)
			}
			if key == "" || len(key) > 128 || len(value) > 8192 || strings.ContainsAny(key+value, "\r\n") {
				return inputError("HTTP header 格式或大小无效")
			}
		}
		return nil
	case "command":
		var payload struct {
			Command string            `json:"command"`
			Args    []string          `json:"args"`
			Env     map[string]string `json:"env"`
			Dir     string            `json:"dir"`
		}
		if err = decodeHandlerParams(raw, &payload); err != nil {
			return err
		}
		if strings.TrimSpace(payload.Command) == "" {
			return inputError("命令任务 command 不能为空")
		}
		if len(payload.Command) > maxCommandBytes {
			return inputErrorf("命令任务 command 不能超过 %d 字节", maxCommandBytes)
		}
		return validateProcessFields(payload.Args, payload.Env, payload.Dir)
	case "shell", "python", "nodejs", "php", "powershell":
		var payload struct {
			Script string            `json:"script"`
			Args   []string          `json:"args"`
			Env    map[string]string `json:"env"`
			Dir    string            `json:"dir"`
		}
		if err = decodeHandlerParams(raw, &payload); err != nil {
			return err
		}
		if payload.Script == "" || len([]byte(payload.Script)) > maxScriptBytes {
			return inputError("脚本内容不能为空且不能超过大小限制")
		}
		return validateProcessFields(payload.Args, payload.Env, payload.Dir)
	default:
		return nil
	}
}

func validateTriggerParams(params map[string]any) error {
	raw, err := json.Marshal(normalizedJSONObject(params))
	if err != nil || len(raw) > maxTriggerParamsBytes {
		return inputError("触发参数无法序列化或超过大小限制")
	}
	return nil
}

func validateAgentCompletionPayload(output, errorMessage string) error {
	if strings.ContainsRune(output, '\x00') || strings.ContainsRune(errorMessage, '\x00') {
		return inputError("任务完成结果包含不支持的空字符")
	}
	if len([]byte(output)) > maxCompletionOutputBytes {
		return inputError("任务输出超过大小限制")
	}
	if len([]byte(errorMessage)) > maxCompletionErrorBytes {
		return inputError("任务错误信息超过大小限制")
	}
	raw, err := json.Marshal([]string{output, errorMessage})
	if err != nil || len(raw) > maxCompletionSerializedBytes {
		return inputError("任务完成结果无法序列化或超过大小限制")
	}
	return nil
}

func validateAgentRegisterPayload(input jobmodel.AgentRegisterInput) ([]string, error) {
	if input.TotalSlots <= 0 || input.TotalSlots > maxAgentSlots {
		return nil, inputError("Agent 总槽位必须在 1 到 1000 之间")
	}
	if strings.TrimSpace(input.Hostname) == "" || len([]byte(input.Hostname)) > 255 {
		return nil, inputError("Agent 主机名无效或超过255字节")
	}
	if strings.TrimSpace(input.Version) == "" || len([]byte(input.Version)) > 32 ||
		len([]byte(input.Os)) > 32 || len([]byte(input.Arch)) > 32 {
		return nil, inputError("Agent 版本、操作系统或架构字段无效")
	}
	if len(input.Labels) > maxAgentLabels {
		return nil, inputError("Agent 标签不能超过64个")
	}
	for key, value := range input.Labels {
		if strings.TrimSpace(key) == "" || len(key) > maxAgentLabelKeyBytes || len(value) > maxAgentLabelValueBytes {
			return nil, inputError("Agent 标签键值无效或超过长度限制")
		}
	}
	return validateAgentCapabilities(input.Capabilities)
}

func validateAgentHeartbeatPayload(input jobmodel.AgentHeartbeatInput) error {
	if input.TotalSlots <= 0 || input.TotalSlots > maxAgentSlots || input.AvailableSlots < 0 || input.AvailableSlots > input.TotalSlots {
		return inputError("Agent 槽位信息无效")
	}
	if len(input.Running) > maxAgentRunningAttempts || len(input.Running) > input.TotalSlots {
		return inputError("Agent 运行中任务数量超出限制")
	}
	seen := make(map[int64]struct{}, len(input.Running))
	for _, running := range input.Running {
		if running.ExecutionId <= 0 || running.JobId <= 0 || running.ShardId < 0 || running.AttemptId <= 0 || running.LeaseToken <= 0 ||
			strings.TrimSpace(running.HandlerName) == "" || len([]byte(running.HandlerName)) > 128 ||
			len([]byte(running.StartedAt)) > 64 || running.LastLogSeq > uint64(math.MaxInt64) {
			return inputError("Agent 运行中任务字段无效或超过长度限制")
		}
		if _, err := protocolTime(running.StartedAt); err != nil {
			return inputError("Agent 运行中任务开始时间无效")
		}
		if _, exists := seen[running.AttemptId]; exists {
			return inputError("Agent 运行中任务不能重复")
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
		return inputError("Agent 可用槽位必须在 0 到 1000 之间")
	}
	return nil
}

func validateAgentRenewItems(items []jobmodel.AgentLeaseRef) error {
	if len(items) == 0 || len(items) > maxAgentLeaseRenewals {
		return inputError("Agent 续租数量无效")
	}
	for _, item := range items {
		if item.AttemptId <= 0 || item.LeaseToken <= 0 {
			return inputError("Agent 续租标识无效")
		}
	}
	return nil
}

func validateAgentCapabilities(items []string) ([]string, error) {
	if len(items) == 0 || len(items) > maxAgentCapabilities {
		return nil, inputError("Agent 执行能力数量无效")
	}
	for _, item := range items {
		capability := strings.ToLower(strings.TrimSpace(item))
		if _, supported := supportedHandlers[capability]; !supported {
			return nil, inputErrorf("Agent 执行能力 %q 不受支持", item)
		}
	}
	return normalizeCapabilities(items), nil
}

func validateAgentCommandAckPayload(input jobmodel.AgentCommandAckInput) error {
	if strings.TrimSpace(input.CommandId) == "" || len([]byte(input.CommandId)) > 128 || len([]byte(input.Message)) > maxAgentCommandMessageBytes {
		return inputError("Agent 命令回执字段无效或超过长度限制")
	}
	if input.Status != "accepted" && input.Status != "completed" && input.Status != "failed" {
		return inputError("命令回执状态无效")
	}
	return nil
}

func validateAgentLogChunks(chunks []jobmodel.AgentLogChunk, maxContentBytes int) error {
	if len(chunks) == 0 || len(chunks) > 200 {
		return inputError("Agent 日志块数量无效")
	}
	for _, chunk := range chunks {
		if chunk.ExecutionId <= 0 || chunk.JobId <= 0 || chunk.ShardId < 0 || chunk.AttemptId <= 0 || chunk.LeaseToken <= 0 ||
			chunk.Seq == 0 || chunk.Seq > uint64(math.MaxInt64) {
			return inputError("Agent 日志标识或序号无效")
		}
		if len([]byte(chunk.Content)) == 0 || len([]byte(chunk.Content)) > maxContentBytes {
			return inputError("单个日志分片超过服务端限制")
		}
		if strings.ContainsRune(chunk.Content, '\x00') {
			return inputError("日志分片包含不支持的空字符")
		}
		if chunk.Stream != "stdout" && chunk.Stream != "stderr" {
			return inputError("日志流类型无效")
		}
		if len([]byte(chunk.CreatedAt)) > 64 {
			return inputError("日志时间无效")
		}
		if _, err := protocolTime(chunk.CreatedAt); err != nil {
			return inputError("日志时间无效")
		}
	}
	return nil
}

func decodeHandlerParams(raw []byte, target any) error {
	decoder := json.NewDecoder(strings.NewReader(string(raw)))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(target); err != nil {
		return inputError("处理器参数结构无效")
	}
	return nil
}

func validateProcessFields(args []string, env map[string]string, dir string) error {
	if len(args) > maxProcessArgs || len(env) > maxProcessEnv || len(dir) > 4096 {
		return inputError("进程参数、环境变量或工作目录超过限制")
	}
	dir = strings.TrimSpace(dir)
	if dir != "" {
		clean := filepath.Clean(dir)
		if filepath.IsAbs(clean) || clean == ".." || strings.HasPrefix(clean, ".."+string(filepath.Separator)) {
			return inputError("工作目录必须是 Agent 工作区内的相对路径")
		}
	}
	for _, arg := range args {
		if len(arg) > 8192 {
			return inputError("单个命令参数超过长度限制")
		}
	}
	for key, value := range env {
		if key == "" || len(key) > 256 || len(value) > 8192 || strings.ContainsAny(key, "=\x00") || strings.ContainsRune(value, '\x00') {
			return inputErrorf("环境变量 %q 格式或大小无效", key)
		}
		upper := strings.ToUpper(key)
		if strings.HasPrefix(upper, "VOGO_AGENT_") || strings.HasPrefix(upper, "VOGO_TASK_") {
			return inputErrorf("环境变量 %q 为 Agent 保留变量", key)
		}
	}
	return nil
}

func normalizeStatus(enabled bool) string {
	if enabled {
		return jobmodel.StatusEnabled
	}
	return jobmodel.StatusDisabled
}
