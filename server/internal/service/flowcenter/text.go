package flowcenter

import (
	"context"

	"github.com/gogf/gf/v2/encoding/gjson"

	"vogo/internal/library/i18n"
	"vogo/internal/model/entity"
	fm "vogo/internal/model/flowcenter"
	notificationinbox "vogo/internal/service/notification/inbox"
	"vogo/utility/viewtime"
)

// 流程写进表里的系统文字（站内信标题和正文、阻塞原因）存 flow 领域的编码，读出时按查看人的语言渲染；
// 实例标题、节点名、审批意见是数据，作为参数原样代入。

// systemCommentActions 是意见由系统写入的操作：意见列存编码，参数在 text_params。其余操作的意见是审批人填写的原文。
// restore_cancelled 由备份恢复写入，编码在 backup 领域。
var systemCommentActions = map[string]bool{"blocked": true, "cc_skipped": true, "resubmit_reminded": true, "return_expired": true, "restore_cancelled": true}

// flowResultKeys 是流程结束时通知发起人的处理结果，按实例的结束状态取。
var flowResultKeys = map[string]string{
	"approved":  "flow.result_approved",
	"rejected":  "flow.result_rejected",
	"cancelled": "flow.result_cancelled",
}

// taskNotice 是指向某个节点的待办、抄送、转交、催办站内信，正文是「实例标题 · 节点名」。
func taskNotice(titleKey string, i entity.FlowInstance, stepName string) notificationinbox.SystemText {
	return notificationinbox.SystemText{TitleKey: titleKey, ContentKey: "flow.inbox_task_content", Params: i18n.Params{"title": i.Title, "step": stepName}}
}

// blockedNotice 通知发起人流程转为阻塞，正文带阻塞原因。
func blockedNotice(i entity.FlowInstance, reason i18n.Message) notificationinbox.SystemText {
	return notificationinbox.SystemText{TitleKey: "flow.inbox_blocked_title", ContentKey: "flow.inbox_blocked_content", Params: i18n.Params{"title": i.Title, "reason": reason}}
}

// manageNotice 通知管理员有流程停住了要处理，正文带原因。
func manageNotice(i entity.FlowInstance, reason i18n.Message) notificationinbox.SystemText {
	return notificationinbox.SystemText{TitleKey: "flow.inbox_manage_title", ContentKey: "flow.inbox_blocked_content", Params: i18n.Params{"title": i.Title, "reason": reason}}
}

// resultNotice 通知发起人流程的处理结果（已通过、已拒绝、已终止），有原因时一并写上。
func resultNotice(i entity.FlowInstance, status string, reason any) notificationinbox.SystemText {
	text := notificationinbox.SystemText{TitleKey: "flow.inbox_result_title", ContentKey: "flow.inbox_result_content", Params: i18n.Params{"title": i.Title, "result": i18n.M(flowResultKeys[status])}}
	if reason != nil {
		text.ContentKey, text.Params["reason"] = "flow.inbox_result_reason_content", reason
	}
	return text
}

// returnedNotice 通知发起人流程被退回，正文带审批人填写的退回意见；有重新提交期限时写明天数。
func returnedNotice(i entity.FlowInstance, comment string, days int) notificationinbox.SystemText {
	text := notificationinbox.SystemText{TitleKey: "flow.inbox_returned_title", ContentKey: "flow.inbox_returned_content", Params: i18n.Params{"title": i.Title, "comment": comment}}
	if days > 0 {
		text.ContentKey, text.Params["days"] = "flow.inbox_returned_deadline_content", days
	}
	return text
}

// resubmitNotice 提醒发起人重新提交期限快到了。
func resubmitNotice(i entity.FlowInstance) notificationinbox.SystemText {
	return notificationinbox.SystemText{TitleKey: "flow.inbox_resubmit_title", ContentKey: "flow.inbox_resubmit_content", Params: i18n.Params{"title": i.Title}}
}

// eventOutput 把操作记录转成接口输出：系统操作（actor_id=0）的操作人按查看人的语言显示为「系统」，不看表里存的姓名；
// 系统写的意见按查看人的语言渲染，审批人填写的意见原样返回。
func eventOutput(ctx context.Context, v entity.FlowEvent) fm.Event {
	actor := v.ActorName
	if v.ActorId == 0 {
		actor = i18n.T(ctx, "flow.system_actor", nil)
	}
	comment := v.Comment
	if systemCommentActions[v.Action] {
		comment = i18n.Stored(ctx, v.Comment, storedParams(v.TextParams))
	}
	return fm.Event{ID: v.Id, ActorName: actor, Action: v.Action, Comment: comment, CreatedAt: viewtime.Format(v.CreatedAt)}
}

func storedParams(params *gjson.Json) string {
	if params == nil {
		return ""
	}
	return params.MustToJsonString()
}
