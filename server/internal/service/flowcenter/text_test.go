package flowcenter

import (
	"context"
	"testing"

	"vogo/internal/library/bizctx"
	"vogo/internal/library/i18n"
	"vogo/internal/model/entity"
	notificationinbox "vogo/internal/service/notification/inbox"
)

func withLanguage(lang i18n.Lang) context.Context {
	return bizctx.WithValues(context.Background(), bizctx.Values{Language: string(lang)})
}

func TestEventOutputRendersSystemCommentsPerViewerLanguage(t *testing.T) {
	// Arrange：阻塞原因存编码和参数，actor_id=0 的记录无论表里存了什么姓名都显示为「系统」。
	reason := i18n.M("flow.blocked_no_assignee", i18n.Params{"step": "部门审批"})
	blocked := entity.FlowEvent{Id: 1, ActorId: 0, ActorName: "旧名字", Action: "blocked", Comment: reason.Key, TextParams: i18n.ParamsJSON(reason.Params)}
	approved := entity.FlowEvent{Id: 2, ActorId: 9, ActorName: "张三", Action: "approve", Comment: "flow.blocked_no_assignee"}

	// Act
	zh := eventOutput(withLanguage(i18n.ZhCN), blocked)
	en := eventOutput(withLanguage(i18n.EnUS), blocked)
	user := eventOutput(withLanguage(i18n.EnUS), approved)

	// Assert
	if zh.ActorName != "系统" || zh.Comment != "部门审批没有有效处理人" {
		t.Fatalf("中文读出 = %q / %q", zh.ActorName, zh.Comment)
	}
	if en.ActorName != "System" || en.Comment != "部门审批 has no valid assignees." {
		t.Fatalf("英文读出 = %q / %q", en.ActorName, en.Comment)
	}
	// 审批人填写的意见是数据，即使恰好与编码相同也原样返回。
	if user.ActorName != "张三" || user.Comment != "flow.blocked_no_assignee" {
		t.Fatalf("用户意见读出 = %q / %q", user.ActorName, user.Comment)
	}
}

func TestEventOutputKeepsUnregisteredSystemCommentsAsIs(t *testing.T) {
	event := entity.FlowEvent{Action: "restore_cancelled", Comment: "第三方原文"}
	if got := eventOutput(withLanguage(i18n.EnUS), event); got.Comment != "第三方原文" || got.ActorName != "System" {
		t.Fatalf("读出 = %q / %q", got.ActorName, got.Comment)
	}
}

func TestFlowNoticesRenderPerViewerLanguage(t *testing.T) {
	instance := entity.FlowInstance{Title: "请假申请"}
	cases := []struct {
		name               string
		text               notificationinbox.SystemText
		zhTitle, zhContent string
		enTitle, enContent string
	}{
		{"待办", taskNotice("flow.inbox_todo_title", instance, "部门审批"), "新的流程待办", "请假申请 · 部门审批", "New flow task", "请假申请 · 部门审批"},
		{"阻塞", blockedNotice(instance, i18n.M("flow.blocked_no_matching_step")), "流程待管理员处理", "请假申请：表单没有命中任何审批节点", "Flow needs administrator action", "请假申请: The form did not match any approval step."},
		{"结果", resultNotice(instance, "approved", nil), "流程处理结果", "请假申请：已通过", "Flow result", "请假申请: Approved"},
		{"拒绝带原因", resultNotice(instance, "rejected", "材料不全"), "流程处理结果", "请假申请：已拒绝。原因：材料不全", "Flow result", "请假申请: Rejected. Reason: 材料不全"},
		{"逾期终止", resultNotice(instance, "cancelled", i18n.M("flow.return_expired")), "流程处理结果", "请假申请：已终止。原因：退回后逾期没有重新提交", "Flow result", "请假申请: Terminated. Reason: Not resubmitted in time after being returned"},
		{"退回有期限", returnedNotice(instance, "材料不全", 30), "流程已退回", "请假申请：材料不全。请在30天内修改后重新提交，逾期自动终止", "Flow returned", "请假申请: 材料不全. Edit and resubmit within 30 days, or it will be terminated automatically."},
		{"退回", returnedNotice(instance, "材料不全", 0), "流程已退回", "请假申请：材料不全", "Flow returned", "请假申请: 材料不全"},
	}
	zh, en := withLanguage(i18n.ZhCN), withLanguage(i18n.EnUS)
	for _, c := range cases {
		// 按存进 text_params 再读出的参数渲染，确认嵌套的编码能还原。
		stored := c.text.StoredParams().MustToJsonString()
		got := []string{
			i18n.Stored(zh, c.text.TitleKey, stored), i18n.Stored(zh, c.text.ContentKey, stored),
			i18n.Stored(en, c.text.TitleKey, stored), i18n.Stored(en, c.text.ContentKey, stored),
		}
		want := []string{c.zhTitle, c.zhContent, c.enTitle, c.enContent}
		for index := range want {
			if got[index] != want[index] {
				t.Fatalf("%s 第 %d 段 = %q，期望 %q", c.name, index, got[index], want[index])
			}
		}
	}
}
