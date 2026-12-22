package alertbot

import (
	"context"
	"errors"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/encoding/gjson"
	"github.com/gogf/gf/v2/util/gconv"

	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/library/i18n"
	"vogo/internal/library/inputerror"
	"vogo/internal/library/notification"
	"vogo/internal/model/do"
	"vogo/internal/model/entity"
	"vogo/internal/service/bot"
)

// Channel 是两种告警规则里机器人渠道的编码。
const Channel = "bot"

// maxSelection 是一条规则选的告警机器人和私信人员的合计上限，与任务中心告警原有的接收人上限一致。
const maxSelection = 20

// Selection 是一条告警规则选的告警机器人和私信人员。
type Selection struct {
	BotIDs  []int64
	UserIDs []int64
}

func idText(id int64) string { return strconv.FormatInt(id, 10) }

// IDsJSON 把编号存成文字数组：大整数存成 JSON 数字，读出时会丢精度。
func IDsJSON(ids []int64) *gjson.Json {
	values := make([]string, 0, len(ids))
	for _, id := range ids {
		values = append(values, idText(id))
	}
	return gjson.New(values)
}

// ParseIDs 还原 IDsJSON 的结果。
func ParseIDs(value *gjson.Json) []int64 {
	ids := []int64{}
	if value == nil {
		return ids
	}
	for _, item := range gconv.Strings(value.Array()) {
		if id, err := strconv.ParseInt(item, 10, 64); err == nil && id > 0 {
			ids = append(ids, id)
		}
	}
	return ids
}

func normalizeIDs(ids []int64) []int64 {
	unique := slices.Clone(ids)
	slices.Sort(unique)
	unique = slices.Compact(unique)
	return slices.DeleteFunc(unique, func(id int64) bool { return id <= 0 })
}

// ValidateSelectionTx 校验规则选的告警机器人和私信人员都在本租户，返回去重后的选择。
// 选了私信人员时，至少要有一条告警机器人启用了机器人应用。告警机器人停用的也能选，启用后生效。
func ValidateSelectionTx(ctx context.Context, tx gdb.TX, tenant string, selection Selection) (Selection, error) {
	selection = Selection{BotIDs: normalizeIDs(selection.BotIDs), UserIDs: normalizeIDs(selection.UserIDs)}
	if len(selection.BotIDs) == 0 {
		return selection, inputerror.Invalid("alert_bot.required")
	}
	if len(selection.BotIDs)+len(selection.UserIDs) > maxSelection {
		return selection, inputerror.Invalid("alert_bot.selection_too_many")
	}
	var rows []entity.AlertBot
	// 共享锁：保存规则期间告警机器人不能被删除。
	if err := dao.AlertBot.Ctx(ctx).TX(tx).Where(do.AlertBot{TenantId: tenant}).WhereIn("id", selection.BotIDs).Order("id").LockShared().Scan(&rows); err != nil {
		return selection, err
	}
	if len(rows) != len(selection.BotIDs) {
		return selection, inputerror.Invalid("alert_bot.not_found")
	}
	if len(selection.UserIDs) == 0 {
		return selection, nil
	}
	hasApp := false
	for _, row := range rows {
		config, err := bot.DecryptConfig(ctx, tenant, row.Id, settingsPurpose, row.Settings)
		if err != nil {
			return selection, err
		}
		hasApp = hasApp || config.App.Enabled
	}
	if !hasApp {
		return selection, inputerror.Invalid("alert_bot.private_requires_app")
	}
	count, err := dao.AdminUser.Ctx(ctx).TX(tx).Where(do.AdminUser{TenantId: tenant, Status: consts.StatusEnabled}).WhereIn("id", selection.UserIDs).Count()
	if err == nil && count != len(selection.UserIDs) {
		err = inputerror.Invalid("alert_bot.user_unavailable")
	}
	return selection, err
}

// Planned 是一条告警要发到的一处。Receiver 存进投递记录，Name 给人看。
type Planned struct {
	Receiver string
	Name     string
}

// PlanTx 展开一条规则要发到的全部地方，几条告警机器人里有同一个群时只发一次。
func PlanTx(ctx context.Context, tx gdb.TX, tenant string, selection Selection) ([]Planned, error) {
	planned, seen := []Planned{}, map[string]bool{}
	for _, id := range selection.BotIDs {
		row, err := rowTx(ctx, tx, tenant, id, false)
		if err != nil {
			return nil, err
		}
		if row.Id == 0 {
			continue
		}
		config, err := bot.DecryptConfig(ctx, tenant, row.Id, settingsPurpose, row.Settings)
		if err != nil {
			return nil, err
		}
		// 停用的机器人照样写投递，发送时记失败并写明原因，不会悄悄少一处。
		destinations, err := bot.ExpandTx(ctx, tx, tenant, config, selection.UserIDs)
		if err != nil {
			return nil, err
		}
		for _, destination := range destinations {
			if seen[destination.Key] {
				continue
			}
			seen[destination.Key] = true
			planned = append(planned, Planned{Receiver: encodeReceiver(id, destination), Name: row.Name + " / " + destination.Name})
		}
	}
	return planned, nil
}

const receiverSeparator = "|"

func encodeReceiver(botID int64, destination bot.Destination) string {
	return strings.Join([]string{idText(botID), idText(destination.UserID), destination.Kind, destination.Key}, receiverSeparator)
}

func decodeReceiver(receiver string) (int64, bot.Destination, bool) {
	parts := strings.Split(receiver, receiverSeparator)
	if len(parts) != 4 {
		return 0, bot.Destination{}, false
	}
	botID, botErr := strconv.ParseInt(parts[0], 10, 64)
	userID, userErr := strconv.ParseInt(parts[1], 10, 64)
	return botID, bot.Destination{UserID: userID, Kind: parts[2], Key: parts[3]}, botErr == nil && userErr == nil && botID > 0
}

// IsReceiver 判断投递记录里的接收人是不是 PlanTx 给出的格式。
func IsReceiver(receiver string) bool {
	_, _, ok := decodeReceiver(receiver)
	return ok
}

// Postponed 表示被限速、消息确定没有发出：放回排队到 At 再发，不占重试次数。
type Postponed struct{ At time.Time }

func (e *Postponed) Error() string { return "机器人被限速，稍后再发" }

// Cancelled 表示这条告警不再发送：目的地已从配置里去掉，或因限速排队太久。
type Cancelled struct{ Reason i18n.Message }

func (e *Cancelled) Error() string { return "机器人告警已取消: " + e.Reason.Key }

// Deliver 发送一条告警。createdAt 是投递的创建时间，用来判断排队有没有超过 bot.AlertExpiry。
// 返回 nil 表示已发送；*Postponed、*Cancelled 见各自说明；其他错误按告警原有的重试规则处理。
func Deliver(ctx context.Context, tenant, receiver string, message bot.Message, sendKey string, createdAt time.Time) error {
	return deliver(ctx, bot.Default().Send, tenant, receiver, message, sendKey, createdAt)
}

type sender func(ctx context.Context, tenant string, ref bot.ConfigRef, destination bot.Destination, message bot.Message, sendKey string) (bot.Result, error)

func deliver(ctx context.Context, send sender, tenant, receiver string, message bot.Message, sendKey string, createdAt time.Time) error {
	botID, destination, ok := decodeReceiver(receiver)
	if !ok {
		return inputerror.Internal("alert_bot.receiver_invalid")
	}
	expiresAt := createdAt.Add(bot.AlertExpiry)
	result, err := send(ctx, tenant, bot.ConfigRef{Owner: owner, ID: botID}, destination, message, sendKey)
	if err != nil {
		return err
	}
	switch result.Status {
	case bot.StatusSent:
		return nil
	case bot.StatusCancelled:
		return &Cancelled{Reason: result.Reason}
	case bot.StatusRetry:
		at := time.Now().Add(result.RetryAfter)
		if at.After(expiresAt) {
			return &Cancelled{Reason: i18n.M("alert_bot.rate_limit_expired", i18n.Params{"minutes": int(bot.AlertExpiry.Minutes())})}
		}
		return &Postponed{At: at}
	}
	failure := inputerror.Internal(result.Reason.Key, result.Reason.Params)
	if result.Permanent {
		return notification.PermanentDelivery(failure)
	}
	return failure
}

// Outcome 从发送错误里取出限速延后或取消；两者都不是时返回空，由告警按失败处理。
func Outcome(err error) (*Postponed, *Cancelled) {
	var postponed *Postponed
	var cancelled *Cancelled
	errors.As(err, &postponed)
	errors.As(err, &cancelled)
	return postponed, cancelled
}
