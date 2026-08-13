package jobcenter

import (
	"encoding/json"
	"math"
	"path/filepath"
	"regexp"
	"strings"
	"unicode/utf8"

	jobmodel "vogo/internal/model/jobcenter"
)

var supportedHandlers = map[string]struct{}{
	"http": {}, "command": {}, "shell": {}, "python": {},
	"nodejs": {}, "php": {}, "powershell": {},
}

var agentIdentifierPattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._:-]{0,127}$`)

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
		return businessErrorWrap(errExecutorGroupUnavailable, "脚本或命令任务只能使用受信执行器组")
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
	if input.GroupId <= 0 || strings.TrimSpace(input.Code) == "" || strings.TrimSpace(input.Name) == "" {
		return inputError("执行器组、任务编码和任务名称不能为空")
	}
	if err := ValidateSchedule(ScheduleSpec{
		Type: input.ScheduleType, CronExpression: input.CronExpression,
		IntervalSeconds: int64(input.IntervalSeconds), Timezone: input.Timezone,
	}); err != nil {
		return err
	}
	if _, ok := supportedHandlers[strings.TrimSpace(input.HandlerType)]; !ok {
		return inputError("处理器类型不受 Agent 支持")
	}
	if strings.TrimSpace(input.HandlerName) == "" {
		return inputError("处理器名称不能为空")
	}
	if err := validateHandlerParams(input.HandlerType, input.HandlerParams); err != nil {
		return err
	}
	if input.TimeoutSeconds < 0 || input.RetryCount < 0 || input.RetryIntervalSeconds < 0 || input.ShardCount < 1 || input.MaxConcurrency < 1 {
		return inputError("任务执行参数超出允许范围")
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
		if strings.TrimSpace(key) == "" || len([]byte(key)) > 128 || len([]byte(value)) > 512 {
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

func validateAgentCredentialInput(input jobmodel.AgentCredentialInput) error {
	if input.Id > 0 {
		return nil
	}
	agentId := strings.TrimSpace(input.AgentId)
	if input.GroupId <= 0 || agentId == "" {
		return inputError("签发新 Agent 凭证时必须指定执行器组和 Agent 标识")
	}
	if !agentIdentifierPattern.MatchString(agentId) {
		return inputError("Agent 标识只能包含 ASCII 字母、数字、点、下划线、冒号或连字符，且不能超过128字节")
	}
	if utf8.RuneCountInString(input.Name) > 128 {
		return inputError("Agent 标识或名称超过128个字符")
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
