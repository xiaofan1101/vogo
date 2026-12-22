// Package bot 是公共的机器人发送能力：按配置归属读取机器人配置、展开目的地、查账号对应、限速、发送，并给没有投递队列的
// 模块提供发送队列。它没有自己的机器人配置表：配置存在哪张表、页面放在哪、谁有权限，都由各模块自己定，
// 用 RegisterOwner 登记后就能使用。
package bot

import (
	"context"
	"encoding/json"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/encoding/gjson"
	"github.com/gogf/gf/v2/errors/gerror"

	"vogo/internal/library/botplatform"
	"vogo/internal/library/envelope"
	"vogo/internal/library/inputerror"
	systemidentity "vogo/internal/service/system/identity"
)

// ConfigRef 指向一条机器人配置：归哪个模块、在那个模块里的编号。
type ConfigRef struct {
	Owner string
	ID    int64
}

// Owner 是一个模块登记的配置归属。
type Owner struct {
	// Load 在租户事务里按编号读本模块的机器人配置。enabled 为 false 表示配置不存在或已停用，消息不发。
	Load func(ctx context.Context, tx gdb.TX, tenant string, id int64) (config botplatform.Config, enabled bool, err error)
	// Authorize 检查当前用户有没有管理本模块机器人配置的权限；配置表单里测试连接、选群等操作前调用。
	Authorize func(ctx context.Context) error
}

var owners = map[string]Owner{}

// RegisterOwner 登记配置归属，在各模块的 init 里调用。name 会存进发送队列，登记后不要改名。
func RegisterOwner(name string, owner Owner) {
	if name == "" || owner.Load == nil || owner.Authorize == nil {
		panic("bot owner " + name + " is incomplete")
	}
	if _, exists := owners[name]; exists {
		panic("bot owner " + name + " is registered twice")
	}
	owners[name] = owner
}

func loadConfigTx(ctx context.Context, tx gdb.TX, tenant string, ref ConfigRef) (botplatform.Config, bool, error) {
	owner, ok := owners[ref.Owner]
	if !ok {
		return botplatform.Config{}, false, gerror.Newf("机器人配置归属 %q 没有登记", ref.Owner)
	}
	return owner.Load(ctx, tx, tenant, ref.ID)
}

// PrepareConfigTx 整理并校验页面提交的机器人配置：留空的密钥沿用 previous 里已保存的，换了应用必须重新填写。
// 各模块保存配置前调用；新增时 previous 传空配置。
func PrepareConfigTx(ctx context.Context, tx gdb.TX, input, previous botplatform.Config) (botplatform.Config, error) {
	config, err := mergeConfig(input, previous)
	if err != nil {
		return config, err
	}
	if err = botplatform.Validate(config); err != nil {
		return config, err
	}
	return config, checkIdentitySourceTx(ctx, tx, config)
}

func mergeConfig(input, previous botplatform.Config) (botplatform.Config, error) {
	return botplatform.KeepSecrets(botplatform.Normalize(input), previous)
}

// checkIdentitySourceTx 要求关联的身份源和机器人应用用同一套用户编号，否则私信会发错人或发不出去。
func checkIdentitySourceTx(ctx context.Context, tx gdb.TX, config botplatform.Config) error {
	if config.App.IdentitySourceID == 0 {
		return nil
	}
	source, err := systemidentity.SourceAppTx(ctx, tx, config.App.IdentitySourceID)
	if err != nil {
		return err
	}
	matches := source.Kind == config.Platform
	switch config.Platform {
	case botplatform.Feishu, botplatform.Lark:
		matches = matches && source.AppID == config.App.AppID
	default:
		matches = matches && source.CorpID != "" && source.CorpID == config.App.CorpID
	}
	if !matches {
		return inputerror.Invalid("bot.identity_source_mismatch")
	}
	return nil
}

// EncryptConfig 把机器人配置加密成可以存进 jsonb 列的内容。purpose 是模块自己的密文用途，要另用 envelope.RegisterField 登记。
func EncryptConfig(ctx context.Context, tenant string, id int64, purpose string, config botplatform.Config) (*gjson.Json, error) {
	raw, err := json.Marshal(config)
	if err != nil {
		return nil, gerror.Wrap(err, "机器人配置序列化失败")
	}
	var fields map[string]any
	if err = json.Unmarshal(raw, &fields); err != nil {
		return nil, gerror.Wrap(err, "机器人配置序列化失败")
	}
	encrypted, err := envelope.EncryptJSONObject(ctx, tenant, id, purpose, fields)
	if err != nil {
		return nil, err
	}
	return gjson.New(encrypted), nil
}

// DecryptConfig 还原 EncryptConfig 的结果。
func DecryptConfig(ctx context.Context, tenant string, id int64, purpose string, value *gjson.Json) (botplatform.Config, error) {
	var config botplatform.Config
	if value == nil {
		return config, gerror.New("机器人配置为空")
	}
	plain, err := envelope.DecryptJSONObject(ctx, tenant, id, purpose, value.Map())
	if err != nil {
		return config, err
	}
	raw, err := json.Marshal(plain)
	if err == nil {
		err = json.Unmarshal(raw, &config)
	}
	return config, gerror.Wrap(err, "机器人配置格式无效")
}
