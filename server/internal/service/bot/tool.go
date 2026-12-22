package bot

import (
	"context"
	"strconv"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/errors/gerror"
	"github.com/gogf/gf/v2/frame/g"

	"vogo/internal/library/bizctx"
	"vogo/internal/library/botplatform"
	"vogo/internal/library/i18n"
	"vogo/internal/library/inputerror"
	"vogo/internal/library/tenancy"
	"vogo/utility/snowflake"
)

// minGroupMembers 是企业微信应用建群要求的最少成员数。
const minGroupMembers = 2

// ToolInput 是配置表单里的操作：表单当前填写的内容，以及它属于哪个模块的哪条配置（新增时 ID 为 0）。
type ToolInput struct {
	Ref    ConfigRef
	Config botplatform.Config
}

// TestResult 是测试消息在一处的结果。
type TestResult struct {
	Name   string
	Status string
	Reason i18n.Message
}

func int64Text(value int64) string { return strconv.FormatInt(value, 10) }

// prepareTool 检查权限，把表单里留空的密钥补成已保存的值，并校验机器人应用。这些操作要调用平台接口，不能在数据库事务里进行。
func prepareTool(ctx context.Context, input ToolInput, requireApp bool) (botplatform.Config, error) {
	if gdb.TXFromCtx(ctx, g.DB().GetGroup()) != nil {
		return botplatform.Config{}, gerror.New("机器人配置操作不能在数据库事务里进行")
	}
	owner, ok := owners[input.Ref.Owner]
	if !ok {
		return botplatform.Config{}, inputerror.Invalid("bot.owner_unknown")
	}
	if err := owner.Authorize(ctx); err != nil {
		return botplatform.Config{}, err
	}
	var config botplatform.Config
	tenant := bizctx.TenantIDOrDefault(ctx)
	err := tenancy.WithTenantContext(ctx, tenant, func(ctx context.Context, tx gdb.TX) error {
		var previous botplatform.Config
		var err error
		if input.Ref.ID != 0 {
			// 已停用的配置也要能测试，所以不看 enabled。
			if previous, _, err = owner.Load(ctx, tx, tenant, input.Ref.ID); err != nil {
				return err
			}
		}
		if config, err = mergeConfig(input.Config, previous); err != nil {
			return err
		}
		if !botplatform.IsPlatform(config.Platform) {
			return inputerror.Invalid("bot.platform_unsupported")
		}
		if requireApp {
			err = botplatform.ValidateApp(config, true)
		} else {
			err = botplatform.Validate(config)
		}
		if err != nil {
			return err
		}
		return checkIdentitySourceTx(ctx, tx, config)
	})
	return config, err
}

// Check 测试机器人应用的凭据。
func (s *Service) Check(ctx context.Context, input ToolInput) error {
	config, err := prepareTool(ctx, input, true)
	if err != nil {
		return err
	}
	return s.client.Check(ctx, config)
}

// Groups 列出机器人应用所在的群。
func (s *Service) Groups(ctx context.Context, input ToolInput) ([]botplatform.Group, error) {
	config, err := prepareTool(ctx, input, true)
	if err != nil {
		return nil, err
	}
	return s.client.ListGroups(ctx, config)
}

// CreateGroup 用企业微信应用拉一个新群，成员是 userIDs 里能在企业微信找到的后台账号。返回没找到的人数。
func (s *Service) CreateGroup(ctx context.Context, input ToolInput, name string, userIDs []int64) (botplatform.Group, int, error) {
	config, err := prepareTool(ctx, input, true)
	if err != nil {
		return botplatform.Group{}, 0, err
	}
	if config.Platform != botplatform.WeCom {
		return botplatform.Group{}, 0, inputerror.Invalid("bot.group_create_unsupported")
	}
	members := make([]string, 0, len(userIDs))
	for _, userID := range userIDs {
		id, err := s.platformUser(ctx, bizctx.TenantIDOrDefault(ctx), config, userID)
		if err != nil {
			if _, coded := inputerror.Message(err); !coded {
				return botplatform.Group{}, 0, err
			}
			continue
		}
		members = append(members, id)
	}
	if len(members) < minGroupMembers {
		return botplatform.Group{}, 0, inputerror.Invalid("bot.group_members_insufficient", i18n.Params{"min": minGroupMembers, "found": len(members)})
	}
	group, err := s.client.CreateGroup(ctx, config, name, members)
	return group, len(userIDs) - len(members), err
}

// Test 向表单里已启用的全部地方各发一条测试消息，返回每一处的结果。测试消息也计入限速。
func (s *Service) Test(ctx context.Context, input ToolInput) ([]TestResult, error) {
	config, err := prepareTool(ctx, input, false)
	if err != nil {
		return nil, err
	}
	destinations := groupDestinations(ctx, config)
	if len(destinations) == 0 {
		return nil, inputerror.Invalid("bot.test_target_required")
	}
	message := Message{Title: i18n.T(ctx, "bot.test_title", nil), Content: i18n.T(ctx, "bot.test_content", nil), OccurredAt: s.now()}
	results := make([]TestResult, 0, len(destinations))
	for _, destination := range destinations {
		target, _ := findTarget(config, destination)
		result, err := s.deliver(ctx, bizctx.TenantIDOrDefault(ctx), config, destination, target, message, SendKey("test", snowflake.GenID()))
		if err != nil {
			return results, err
		}
		results = append(results, TestResult{Name: destination.Name, Status: result.Status, Reason: result.Reason})
	}
	return results, nil
}

// ResetLookups 让没找到的账号下次重新查找，管理员补好手机号或应用可见范围后使用。
func (s *Service) ResetLookups(ctx context.Context, input ToolInput) error {
	config, err := prepareTool(ctx, input, true)
	if err != nil {
		return err
	}
	tenant := bizctx.TenantIDOrDefault(ctx)
	return tenancy.WithTenantContext(ctx, tenant, func(ctx context.Context, tx gdb.TX) error {
		return resetMissingLinksTx(ctx, tx, tenant, config)
	})
}

// StartBind 开始绑定钉钉群，返回要在群里发的数字。
func (s *Service) StartBind(ctx context.Context, input ToolInput) (BindState, error) {
	config, err := prepareTool(ctx, input, true)
	if err != nil {
		return BindState{}, err
	}
	return s.startBind(ctx, bizctx.TenantIDOrDefault(ctx), bizctx.UserID(ctx), config)
}

// Bind 返回自己发起的绑定的进度；已过期、已取消或被别人的绑定顶替时返回 expired。
func (s *Service) Bind(ctx context.Context, id string) (BindState, error) {
	state, err := loadBindState(ctx, bizctx.TenantIDOrDefault(ctx))
	if err != nil {
		return BindState{}, err
	}
	if state.ID != id || state.UserID != bizctx.UserID(ctx) {
		return BindState{ID: id, Status: BindExpired}, nil
	}
	return state, nil
}

// CancelBind 取消自己发起的绑定，后台随后断开和钉钉的连接。
func (s *Service) CancelBind(ctx context.Context, id string) error {
	state, err := s.Bind(ctx, id)
	if err != nil || state.Status == BindExpired {
		return err
	}
	_, err = g.Redis().Do(ctx, "DEL", bindKey(bizctx.TenantIDOrDefault(ctx)))
	return err
}
