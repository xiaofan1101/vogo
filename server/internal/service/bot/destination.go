package bot

import (
	"context"
	"strconv"

	"github.com/gogf/gf/v2/database/gdb"

	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/library/botplatform"
	"vogo/internal/library/i18n"
	"vogo/internal/library/pgmodel"
	"vogo/internal/model/do"
)

// Destination 是一条消息要发到的一处：群机器人地址、应用所在的一个群，或应用私信的一个后台账号。
// Key 不含地址和密钥，可以存库；发送时按它在配置里找回真正的目的地。
type Destination struct {
	Kind string
	Key  string
	Name string
	// UserID 是私信的后台账号编号，其他种类为 0。
	UserID int64
}

type recipient struct {
	Id       int64  `json:"id"`
	Username string `json:"username"`
	RealName string `json:"real_name"`
}

func (r recipient) name() string {
	if r.RealName != "" {
		return r.RealName
	}
	return r.Username
}

// DestinationsTx 展开一条配置要发到的全部地方：配了群机器人地址就有地址，配了机器人应用就有应用的每个群，都配了就都有；
// userIDs 是另外要私信的后台账号，已停用的跳过。配置不存在或已停用时返回空。
func DestinationsTx(ctx context.Context, tx gdb.TX, tenant string, ref ConfigRef, userIDs []int64) ([]Destination, error) {
	config, enabled, err := loadConfigTx(ctx, tx, tenant, ref)
	if err != nil || !enabled {
		return nil, err
	}
	return ExpandTx(ctx, tx, tenant, config, userIDs)
}

// ExpandTx 与 DestinationsTx 相同，用调用方已经读出的配置，也不看配置有没有停用：告警要给停用的机器人留下失败记录。
func ExpandTx(ctx context.Context, tx gdb.TX, tenant string, config botplatform.Config, userIDs []int64) ([]Destination, error) {
	destinations := groupDestinations(ctx, config)
	if len(userIDs) == 0 || !config.App.Enabled || !botplatform.SupportsPrivate(config.Platform) {
		return destinations, nil
	}
	var users []recipient
	if err := dao.AdminUser.Ctx(ctx).TX(tx).Where(do.AdminUser{TenantId: tenant, Status: consts.StatusEnabled}).WhereIn("id", userIDs).
		Fields("id,username,real_name").Order("id").Scan(&users); err != nil && !pgmodel.IsNoRows(err) {
		return nil, err
	}
	for _, user := range users {
		destinations = append(destinations, Destination{Kind: botplatform.TargetUser, Key: userKey(config, user.Id), Name: user.name(), UserID: user.Id})
	}
	return destinations, nil
}

func groupDestinations(ctx context.Context, config botplatform.Config) []Destination {
	targets := botplatform.Targets(config)
	destinations := make([]Destination, 0, len(targets))
	for _, target := range targets {
		name := target.Name
		if target.Kind == botplatform.TargetWebhook {
			name = i18n.T(ctx, "bot.webhook_name", nil)
		} else if name == "" {
			name = i18n.T(ctx, "bot.group_unnamed", nil)
		}
		destinations = append(destinations, Destination{Kind: target.Kind, Key: botplatform.TargetKey(config, target), Name: name})
	}
	return destinations
}

// UniqueDestinations 去掉重复的目的地：几条配置里有同一个群时只发一次。
func UniqueDestinations(destinations []Destination) []Destination {
	seen := make(map[string]bool, len(destinations))
	unique := make([]Destination, 0, len(destinations))
	for _, destination := range destinations {
		if !seen[destination.Key] {
			seen[destination.Key] = true
			unique = append(unique, destination)
		}
	}
	return unique
}

func userKey(config botplatform.Config, userID int64) string {
	return botplatform.TargetKey(config, botplatform.Target{Kind: botplatform.TargetUser, ID: strconv.FormatInt(userID, 10)})
}

// findTarget 在当前配置里找回目的地。换了地址、应用或去掉了群时找不到，消息不会改发到别处。
func findTarget(config botplatform.Config, destination Destination) (botplatform.Target, bool) {
	if destination.Kind == botplatform.TargetUser {
		return botplatform.Target{Kind: botplatform.TargetUser}, config.App.Enabled && destination.Key == userKey(config, destination.UserID)
	}
	for _, target := range botplatform.Targets(config) {
		if botplatform.TargetKey(config, target) == destination.Key {
			return target, true
		}
	}
	return botplatform.Target{}, false
}
