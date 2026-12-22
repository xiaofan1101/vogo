package config

import (
	"net/netip"
	"path/filepath"

	clientconfig "vogo-agent-client/config"
)

// PrepareTemplate 只将可共享字段重新编码进发布包。
func PrepareTemplate(base, serverCA []byte) ([]byte, []byte, error) {
	cfg := Default()
	cfg.Agent.MachineID = ""
	return clientconfig.PrepareTemplate(base, serverCA, &cfg, func(root []byte) bool { return cfg.validSharedTemplate(root) })
}

func (c Config) validSharedTemplate(root []byte) bool {
	if !c.Server.IsShareable() || c.Agent.MachineID != "" || c.Agent.ID != "" || !clientconfig.AreLabelsShareable(c.Agent.Labels) {
		return false
	}
	for _, cidr := range c.HTTP.AllowedCIDRs {
		if _, err := netip.ParsePrefix(cidr); err != nil {
			return false
		}
	}
	// 仅在校验副本中补齐下载时或首次启动时才有的字段。不能在构建机生成或读写安装身份。
	dir, err := filepath.Abs(".")
	if err != nil {
		return false
	}
	c.applyPaths(NewPaths(dir))
	c.Agent.MachineID, c.Agent.ID = "template", "template"
	c.Server.TLS.CAPEM = root
	return c.Validate() == nil
}
