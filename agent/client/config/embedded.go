package config

import (
	"context"
	"os"

	"github.com/gogf/gf/v2/errors/gerror"
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gcfg"
	"github.com/gogf/gf/v2/os/gres"
	"github.com/gogf/gf/v2/util/gconv"

	agentbundle "vogo-agent-bundle"
	"vogo-agent-client/datadir"
)

const (
	baseConfigResource = "manifest/config/config.yaml"
	serverCAResource   = "resource/certs/server-ca.crt"
)

// Embedded 是启动时从程序自身读出的内容：发布时编进去的基础配置和 Server 根证书、Server 附加在程序末尾的租户信息，
// 以及这个构建的数据目录。不读任何外部配置文件。
type Embedded struct {
	Base      []byte
	ServerCA  []byte
	Bootstrap agentbundle.BootstrapConfig
	DataRoot  string
}

// ReadEmbedded 读取 executablePath 这个程序自带的内容。发布构建还会先准备好数据目录，权限过宽时返回错误。
func ReadEmbedded(executablePath string) (Embedded, error) {
	base := gres.GetContent(baseConfigResource)
	if len(base) == 0 {
		return Embedded{}, gerror.Newf("embedded Agent base configuration %q is missing", baseConfigResource)
	}
	serverCA := gres.GetContent(serverCAResource)
	if len(serverCA) == 0 {
		return Embedded{}, gerror.Newf("embedded Server CA %q is missing", serverCAResource)
	}
	file, err := os.Open(executablePath)
	if err != nil {
		return Embedded{}, gerror.Wrap(err, "open Agent executable")
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil {
		return Embedded{}, gerror.Wrap(err, "stat Agent executable")
	}
	bootstrap, _, err := agentbundle.Read(file, info.Size())
	if err != nil {
		return Embedded{}, gerror.Wrap(err, "read Agent bootstrap footer")
	}
	root, err := DataRoot()
	if err != nil {
		return Embedded{}, err
	}
	// 开发构建的数据在运行目录下，由开发者自己管；发布构建的目录在公共位置，用之前先挡住同机的其他用户。
	if buildMode == releaseBuildMode {
		if err = datadir.Protect(root); err != nil {
			return Embedded{}, gerror.Wrap(err, "protect Agent data directory")
		}
	}
	return Embedded{Base: base, ServerCA: serverCA, Bootstrap: bootstrap, DataRoot: root}, nil
}

// forbiddenBaseKeys 是不能写进内置基础配置的项：租户、运行环境和票据只来自 Server 附加在程序末尾的信息，
// 数据目录下的各项位置固定（见 Paths）。
var forbiddenBaseKeys = []string{
	"agent.tenantId", "agent.environment", "server.bearerToken", "server.enrollmentToken", "server.enrollmentTokenFile",
	"server.tls.caFile", "server.bearerTokenFile", "server.tls.certFile", "server.tls.keyFile",
	"agent.machineIdFile", "agent.idFile", "agent.dataDir", "logger.path",
}

// DecodeBase 把基础配置写进 target（指向具体 Agent 的配置结构，已填好默认值），并拒绝不该出现在里面的项。
// 返回的 adapter 在配置检查通过后交给 ConfigureGoFrame。
func (e Embedded) DecodeBase(ctx context.Context, target any) (*gcfg.AdapterContent, error) {
	adapter, err := gcfg.NewAdapterContent(string(e.Base))
	if err != nil {
		return nil, gerror.Wrap(err, "decode embedded Agent base configuration")
	}
	for _, path := range forbiddenBaseKeys {
		value, getErr := adapter.Get(ctx, path)
		if getErr != nil {
			return nil, gerror.Wrapf(getErr, "read forbidden static configuration %q", path)
		}
		if value != nil {
			return nil, gerror.Newf("%s must not be set in the embedded base configuration: it comes from the Agent bundle, the embedded trust resource or the fixed data directory", path)
		}
	}
	data, err := adapter.Data(ctx)
	if err != nil {
		return nil, gerror.Wrap(err, "read embedded Agent base configuration")
	}
	if err = gconv.Struct(data, target); err != nil {
		return nil, gerror.Wrap(err, "map embedded Agent base configuration")
	}
	return adapter, nil
}

// ConfigureGoFrame 让 glog 等 GoFrame 组件用同一份基础配置，并把日志写到数据目录。
// 程序末尾的租户信息含一次性票据，不放进全局配置。
func ConfigureGoFrame(adapter *gcfg.AdapterContent, logger LoggerConfig) error {
	g.Cfg().SetAdapter(adapter)
	settings := g.Log().GetConfig()
	settings.Path = logger.Path
	settings.RotateSize = logger.RotateSize
	settings.RotateBackupLimit = logger.RotateBackupLimit
	settings.RotateBackupExpire = logger.RotateBackupExpire
	settings.RotateBackupCompress = logger.RotateBackupCompress
	if err := g.Log().SetConfig(settings); err != nil {
		return gerror.Wrap(err, "configure embedded Agent log path")
	}
	return nil
}
