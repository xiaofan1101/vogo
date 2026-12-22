package config

import (
	"path/filepath"
	"runtime"
	"strings"

	"github.com/gogf/gf/v2/errors/gerror"

	"vogo-agent-client/identity"
)

// 数据目录固定，不能配置（与 Server 的数据目录同一做法）：发布构建是 /data/vogo/agent（Windows 是
// C:\ProgramData\vogo\agent），开发和测试构建是运行目录下的 vogo/agent。发布构建由 scripts/vogo/vogo.sh 用
// -ldflags "-X vogo-agent-client/config.buildMode=release" 标记，对各种 Agent 都一样。
const (
	releaseBuildMode   = "release"
	productRoot        = "/data/vogo/agent"
	windowsProductRoot = `C:\ProgramData\vogo\agent`
	developRoot        = "vogo/agent"
)

// machineIDPrefix 是新生成的机器编号的前缀；Agent 编号的前缀是它的类型。
const machineIDPrefix = "machine"

var buildMode string

// DataRoot 返回这个构建的数据目录（绝对路径）。
func DataRoot() (string, error) {
	if buildMode == releaseBuildMode {
		if runtime.GOOS == "windows" {
			return windowsProductRoot, nil
		}
		return productRoot, nil
	}
	root, err := filepath.Abs(developRoot)
	if err != nil {
		return "", gerror.Wrap(err, "resolve development Agent data directory")
	}
	return root, nil
}

// Paths 是数据目录下各种 Agent 都有的几项，由数据目录和 Agent 类型算出，不能配置：
//
//	<数据目录>/machine-id            同一台机器上各种 Agent 共用
//	<数据目录>/<类型>/agent-id
//	<数据目录>/<类型>/credentials/   客户端证书、私钥、令牌
//	<数据目录>/<类型>/logs/
type Paths struct {
	Root          string
	MachineIDFile string
	AgentDir      string
	AgentIDFile   string
	Credentials   string
	Logs          string
}

// NewPaths 按数据目录和 Agent 类型算出各项位置。
func NewPaths(root, agentType string) Paths {
	agentDir := filepath.Join(root, agentType)
	return Paths{
		Root:          root,
		MachineIDFile: filepath.Join(root, "machine-id"),
		AgentDir:      agentDir,
		AgentIDFile:   filepath.Join(agentDir, "agent-id"),
		Credentials:   filepath.Join(agentDir, "credentials"),
		Logs:          filepath.Join(agentDir, "logs"),
	}
}

// ResolveIdentity 返回补全了机器编号和 Agent 编号的身份。已有的保持不变；缺的从数据目录读，第一次启动时生成并存下来。
func (p Paths) ResolveIdentity(agent identity.Agent) (identity.Agent, error) {
	if strings.TrimSpace(agent.MachineID) == "" {
		value, err := identity.LoadOrCreate(p.MachineIDFile, machineIDPrefix)
		if err != nil {
			return identity.Agent{}, gerror.Wrap(err, "load machine identity")
		}
		agent.MachineID = value
	}
	if strings.TrimSpace(agent.ID) == "" {
		value, err := identity.LoadOrCreate(p.AgentIDFile, agent.Type)
		if err != nil {
			return identity.Agent{}, gerror.Wrap(err, "load Agent identity")
		}
		agent.ID = value
	}
	return agent, nil
}
