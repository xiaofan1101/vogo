package notification

import (
	"slices"
	"strings"
	"unicode/utf8"

	"vogo/internal/library/i18n"
	"vogo/internal/library/inputerror"
	"vogo/internal/model"
	notificationinbox "vogo/internal/service/notification/inbox"
	smsservice "vogo/internal/service/sms"
	"vogo/utility/batchids"
)

const (
	// noticeMaxTargets 是一条公告最多选择的用户、部门或角色数。后台账号是租户员工，按人点选的范围在几百人以内；
	// 人数更多时应选部门、角色或「全部用户」，避免每条公告和每页公告列表都带着超大的编号数组。
	noticeMaxTargets = 500
	// 短信模板里的变量只有几个，变量名沿用短信变量编码的长度上限，变量值与短信模板渲染的上限一致。
	noticeSMSVariablesMaxKeys       = 20
	noticeSMSVariableKeyMaxLength   = 64
	noticeSMSVariableValueMaxLength = 512
)

// noticeTargetErrors 是各接收范围没选对象、选得太多时的提示。
var noticeTargetErrors = map[string]struct{ required, tooMany string }{
	notificationinbox.TargetUsers: {"notification.target_users_required", "notification.target_users_too_many"},
	notificationinbox.TargetDepts: {"notification.target_depts_required", "notification.target_depts_too_many"},
	notificationinbox.TargetRoles: {"notification.target_roles_required", "notification.target_roles_too_many"},
}

// normalizeNoticeTargets 规范接收范围：全部用户不保存对象；指定用户、部门、角色时限制个数并去重。
// 草稿也按同样的规则保存，对象是否存在、是否启用在发布时展开成账号时核对。
func normalizeNoticeTargets(targetType string, targetIds []int64) (string, []int64, error) {
	targetType = strings.TrimSpace(targetType)
	if targetType == "" || targetType == notificationinbox.TargetAll {
		return notificationinbox.TargetAll, []int64{}, nil
	}
	messages, ok := noticeTargetErrors[targetType]
	if !ok {
		return "", nil, inputerror.Invalid("notification.target_type_invalid")
	}
	if len(targetIds) > noticeMaxTargets {
		return "", nil, inputerror.Invalid(messages.tooMany, i18n.Params{"max": noticeMaxTargets})
	}
	targetIds = batchids.UniqueInt64s(targetIds)
	if len(targetIds) == 0 {
		return "", nil, inputerror.Invalid(messages.required)
	}
	return targetType, targetIds, nil
}

// normalizeNoticeSMSSettings 只有选了短信渠道才保留短信模板和变量，并限制变量个数和长度；返回新的设置，不改动入参。
func normalizeNoticeSMSSettings(input *model.NoticeDeliverySettings) (*model.NoticeDeliverySettings, error) {
	if input == nil {
		return nil, nil
	}
	if !slices.Contains(input.Channels, "sms") {
		return &model.NoticeDeliverySettings{Channels: input.Channels, SMSVariables: map[string]string{}}, nil
	}
	if len(input.SMSVariables) > noticeSMSVariablesMaxKeys {
		return nil, inputerror.Invalid("notification.sms_variables_too_many", i18n.Params{"max": noticeSMSVariablesMaxKeys})
	}
	variables := make(map[string]string, len(input.SMSVariables))
	for key, value := range input.SMSVariables {
		if utf8.RuneCountInString(key) > noticeSMSVariableKeyMaxLength {
			return nil, inputerror.Invalid("notification.sms_variable_name_too_long", i18n.Params{"max": noticeSMSVariableKeyMaxLength})
		}
		if utf8.RuneCountInString(value) > noticeSMSVariableValueMaxLength {
			return nil, inputerror.Invalid("notification.sms_variable_value_too_long", i18n.Params{"max": noticeSMSVariableValueMaxLength, "name": key})
		}
		// 与发送时的校验一致，保存时就拒绝换行、控制字符和链接。
		if err := smsservice.ValidateSmsVariableValue(key, value); err != nil {
			return nil, err
		}
		variables[key] = value
	}
	return &model.NoticeDeliverySettings{Channels: input.Channels, SMSTemplateId: input.SMSTemplateId, SMSVariables: variables}, nil
}
