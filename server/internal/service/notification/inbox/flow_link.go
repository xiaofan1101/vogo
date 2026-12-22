package inbox

import (
	"strconv"
	"strings"
)

// flowSourcePrefix 是流程站内信来源标识的前缀，后面依次是实例编号、事件和接收人。
const flowSourcePrefix = "flow:"

// FlowSourceKey 返回流程站内信的来源标识：同一个实例的同一个事件，每个接收人只发一次。
func FlowSourceKey(instance int64, event string, user int64) string {
	return flowSourcePrefix + strconv.FormatInt(instance, 10) + ":" + event + ":" + strconv.FormatInt(user, 10)
}

// FlowInstanceID 从来源标识取出流程实例编号，页面据此直接打开流程详情；不是流程站内信时返回空串。
func FlowInstanceID(sourceKey string) string {
	rest, ok := strings.CutPrefix(sourceKey, flowSourcePrefix)
	if !ok {
		return ""
	}
	instance, _, _ := strings.Cut(rest, ":")
	return instance
}
