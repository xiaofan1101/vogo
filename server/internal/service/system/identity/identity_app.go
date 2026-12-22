package identity

import (
	"context"

	"github.com/gogf/gf/v2/database/gdb"
)

// SourceApp 是身份源对应的企业应用。
type SourceApp struct {
	Kind   string
	AppID  string
	CorpID string
}

// SourceAppTx 返回身份源用的平台和应用标识，供机器人配置核对两边是不是同一个应用或同一家企业；不返回密钥。
// ctx 要带当前租户。
func SourceAppTx(ctx context.Context, tx gdb.TX, id int64) (SourceApp, error) {
	source, err := sourceTx(ctx, tx, id, false)
	if err != nil {
		return SourceApp{}, err
	}
	config, err := sourceConfig(ctx, source)
	if err != nil {
		return SourceApp{}, err
	}
	return SourceApp{Kind: source.Kind, AppID: config.AppID, CorpID: config.CorpID}, nil
}
