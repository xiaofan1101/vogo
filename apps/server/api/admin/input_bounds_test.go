package admin_test

import (
	"strings"
	"testing"
)

// TestRequestFieldsDeclareInputBounds 要求 api/admin/** 和 api/api/** 下每个请求结构体（以 Req 结尾）
// 及其引用的 api 结构体，每个导出的字符串、切片、映射、任意值字段都声明输入上限。
// 不限大小的请求字段曾被写成 8MB，再复制进上千个分片、被列表整页读出，耗尽服务器内存和磁盘。
//
// 判定规则（实现见 input_bounds_checker_test.go，GoFrame 实际行为见 input_bounds_gvalid_test.go）：
//   - string、*string：v 标签有 max-length:N、length:min,max 或 size:N；in、enums、date、datetime、
//     date-format、integer、ip、ipv4、ipv6、mac 本身限定了格式，也算有界。email、url、regex、json、phone
//     等格式规则不算，必须另写 max-length。
//   - []T：用 max-length 声明条数（GoFrame 对切片按元素个数计）；元素是字符串时，还要用 foreach 约束
//     每个元素，如 max-length:100|foreach|max-length:64；元素是结构体时递归检查结构体字段。
//   - *gjson.Json 可用 genfield 注册的 json-bytes:102400 检查序列化字节数，否则和任意值一样需登记豁免。
//   - 映射、any、interface{}、g.Map、json.RawMessage、[]byte：标签无法限制键值长度或字节数，
//     必须列入 inputBoundExemptions，写明服务层由哪个函数校验。
//   - 数值、布尔、时间、上传文件 ghttp.UploadFile 指针（文件大小由上传服务限制）、g.Meta 不需要声明上限。
//
// GoFrame 的提示语按规则名登记：同一字段写两条 max-length 时，后一条提示会覆盖前一条。需要分别提示时，
// 元素改用 length（如 max-length:100|foreach|length:0,64#最多选择100项||每项不能超过64个字符）。
//
// 失败信息以「包路径.结构体.字段 (类型)」开头，可按包过滤：
// go test ./api/admin/ -run TestRequestFieldsDeclareInputBounds -count=1 2>&1 | grep 'api/admin/system'
func TestRequestFieldsDeclareInputBounds(t *testing.T) {
	index, err := loadAPITypeIndex()
	if err != nil {
		t.Fatal(err)
	}
	violations, checked := newInputBoundsChecker(index, inputBoundExemptions).run()
	if checked == 0 {
		t.Fatal("no request structs found under api/admin or api/api")
	}
	for _, violation := range violations {
		t.Error(violation)
	}
	if len(violations) > 0 {
		t.Logf("%d request fields lack input bounds; see the rules in the comment of %s", len(violations), t.Name())
	}
}

// inputBoundExemptions 列出无法用 v 标签完整声明上限的字段。
// 键为「包路径.结构体.字段」，值写明它在服务层哪个函数里受限及限制方式；空泛理由（如“无需限制”）不接受，
// 字段删除或已改为标签声明后，条目也要删除，否则测试失败。
// 按包分段追加，段内按键排序，避免多人同时修改时冲突。
var inputBoundExemptions = mergeInputBoundExemptions(
	// ---- api/admin/agentmanager ----
	map[string]string{},
	// ---- api/admin/commerce ----
	map[string]string{},
	// ---- api/admin/common ----
	map[string]string{
		"api/admin/common/tableexport/v1.FileReq.Rows": "标签 max-length:5001 限制行数；服务层 tablefile.Validate（utility/tablefile/tablefile.go，控制器 TableExport.File 调用）" +
			"要求有表头，限制每行最多 200 列、每格最多 32767 个字符",
	},
	// ---- api/admin/configcenter ----
	map[string]string{
		"api/admin/configcenter/release/v1.GrayRule.Labels": "服务层 normalizeGrayRule（service/configcenter/release.go，发布时调用）拒绝空标签名，" +
			"去空白、去重后要求整个灰度规则 JSON 不超过 4 KiB（configGrayRuleMaxBytes），条数和键值长度都受这个字节上限约束",
	},
	// ---- api/admin/content ----
	map[string]string{
		"api/admin/content/site/v1.SectionReq.Extra": "标签 max-length:20 限制顶层键数；服务层 NormalizeSiteSection（service/content/site_sections.go）按板块白名单只读取已知键、" +
			"丢弃未知键，并限制每个列表的条数（如功能项不超过 12 个）和每个字符串的字符数（标题 80、链接 512），保存的 extra 因此有界",
	},
	// ---- api/admin/dashboard ----
	map[string]string{},
	// ---- api/admin/devtool ----
	map[string]string{},
	// ---- api/admin/flowcenter ----
	map[string]string{
		"api/admin/flowcenter/instances/v1.ActionInput.FormData": "标签 max-length:50 限制键数；服务层 Act（service/flowcenter/actions.go）先用 formDataTooLarge 要求 JSON 序列化后" +
			"不超过 128 KiB（maxFormDataBytes），resubmit 时 validateForm 再要求键都是已定义字段、文本值不超过 4000 个字符",
		"api/admin/flowcenter/instances/v1.StartInput.FormData": "标签 max-length:50 限制键数；服务层 StartInstance（service/flowcenter/engine.go）调用 validateForm，要求 JSON 序列化后" +
			"不超过 128 KiB（maxFormDataBytes），键都是流程版本已定义的字段，文本值不超过 4000 个字符",
	},
	// ---- api/admin/jobcenter ----
	map[string]string{
		"api/admin/jobcenter/job/v1.MatchAgentsReq.AgentSelector": "预览和保存共用 validateJobAgentSelector（service/jobcenter/validation.go），最多 20 对、键非空且不超过 128 字节、值不超过 512 字节",
		"api/admin/jobcenter/job/v1.Fields.AgentSelector": "标签 max-length:20 限制键值对条数；服务层 validateJobAgentSelector（service/jobcenter/validation.go）" +
			"再限制最多 20 对（maxJobAgentSelectorPairs）、键非空且不超过 128 字节、值不超过 512 字节",
		"api/admin/jobcenter/job/v1.Fields.HandlerParams": "服务层 validateHandlerParams（service/jobcenter/validation.go）要求 JSON 序列化后不超过 256 KiB（maxHandlerParamsBytes），" +
			"并按处理器类型限制 URL、命令、脚本、请求头、参数和环境变量",
		"api/admin/jobcenter/job/v1.TriggerReq.Params": "服务层 Trigger 调用 validateTriggerParams（service/jobcenter/validation.go），" +
			"要求 JSON 序列化后不超过 256 KiB（maxTriggerParamsBytes）",
		"api/admin/jobcenter/agentconfigurations/v1.UpdateReq.Settings": "服务层 validateTaskAgentConfiguration（service/jobcenter/admin_configuration.go）只接受 5 个顶层键、" +
			"JSON 序列化后不超过 64 KiB，validateTaskAgentHotSettings 再逐项校验子键和取值",
	},
	// ---- api/admin/member ----
	map[string]string{},
	// ---- api/admin/monitor ----
	map[string]string{},
	// ---- api/admin/platform ----
	map[string]string{},
	// ---- api/admin/sms ----
	map[string]string{
		"api/admin/sms/sms/v1.PreviewReq.Variables": "标签 max-length:20 限制键数；服务层 Preview（service/sms/sms.go）调用 RenderSmsTemplate，要求键都是模板里出现的变量编码" +
			"（smsTemplateTokenRegex 限定不超过 64 个字符）、值不超过 512 字节、渲染结果不超过 1000 个字符",
		"api/admin/sms/sms/v1.SendReq.Variables": "标签 max-length:20 限制键数；服务层 SendForNotification（service/sms/sms.go）写发送日志前调用 RenderSmsTemplate，" +
			"要求键都是模板变量编码（不超过 64 个字符）、值不超过 512 字节、渲染结果不超过 1000 个字符",
	},
	// ---- api/admin/system ----
	map[string]string{
		"api/admin/system/config/v1.SecurityUpdateReq.Values": "标签 max-length:100 限制条数。SavePage 只允许当前分组定义的键，UpdateSettings 通过 Definition.Validate 校验类型和长度，IP 名单最多 25600 字符",
		"api/admin/system/config/v1.UpdateReq.Values": "标签 max-length:100 限制条数；服务层 UpdateSettings（service/system/config/settings.go）经 writableDefinition 只接受已定义的配置键，" +
			"Definition.Validate 按类型限制值：字符串 255、多行文本 2000、Markdown 30000、图片地址 512 个字符，布尔、数字、选项、颜色只接受固定格式",
		"api/admin/system/exporttask/v1.PreviewReq.Query": "标签 max-length:256 限制键数。Preview 调用 normalizeExportTaskQuery，按导出类型校验字段和参数。生成列表每项文本最长 8192 字节，多选最多 100 项，选中 ID 最多 1000 项",
		"api/admin/system/exporttask/v1.CreateReq.Query":  "标签 max-length:256 限制键数。Create 调用 normalizeExportTaskQuery，使用与预览相同的按类型白名单和单项限制，只保存规范化结果",
		"api/admin/system/identitysource/v1.ConnectionConfig.DepartmentValues": "标签 max-length:2000 限制条数；服务层 Save（service/system/identity/identity_source.go）调用 directory.Config.Validate" +
			"（security/directory/directory.go），要求最多 2000 条、键非空且不超过 450 字节、部门 ID 非空且不超过 512 字节",
		"api/admin/system/notice/v1.DeliverySettingsInput.SMSVariables": "标签 max-length:20 限制条数；服务层 Edit（service/notification/notice.go）调用 normalizeNoticeSMSSettings，" +
			"未选短信渠道时丢弃，选了短信时最多 20 个变量、变量名不超过 64 个字符、变量值不超过 512 个字符",
		"api/admin/system/templates/v1.PreviewReq.Variables": "标签 max-length:30 限制条数；服务层 PreviewTemplate（service/notification/notification_message_templates.go）调用 " +
			"renderNotificationTemplate，要求键与模板里的 ${变量名} 一一对应（变量名不超过 64 个字符、最多 30 个），值不超过 2000 个字符",
		"api/admin/system/preferences/v1.UpdateReq.Preferences": "服务层 UpdatePreferences（service/system/user/user_preferences.go）把整份偏好设置序列化成 JSON 后" +
			"要求不超过 UserPreferencesMaxBytes（16 KiB），条数、键和值的长度都受这个字节上限约束",
	},
	// ---- api/admin/tenant ----
	map[string]string{},
	// ---- api/api/** ----
	map[string]string{
		"api/api/job/v1.TriggerReq.Params": "服务层 TriggerAPI（service/jobcenter/agent.go）在开启事务前调用 validateTriggerParams，" +
			"要求 JSON 序列化后不超过 256 KiB（maxTriggerParamsBytes）",
	},
)

// mergeInputBoundExemptions 合并各包的分段；同一个键出现两次说明分段写错了包，直接 panic。
func mergeInputBoundExemptions(sections ...map[string]string) map[string]string {
	merged := map[string]string{}
	for _, section := range sections {
		for key, reason := range section {
			if _, duplicated := merged[key]; duplicated {
				panic("duplicated input bound exemption: " + key)
			}
			merged[key] = strings.TrimSpace(reason)
		}
	}
	return merged
}
