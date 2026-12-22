package outboundhttp

import "sync/atomic"

// 部署允许访问的内网地址和网段：平台在后台「系统配置」里填写（只有平台能改），启动代码在值变化时用
// SetDeploymentAllowlist 整体换上。没有设置时不放行任何内网地址。

type deploymentPolicies struct {
	http Policy
	dial Policy
}

var deployment atomic.Pointer[deploymentPolicies]

// SetDeploymentAllowlist 换上部署允许访问的内网地址（精确的 http(s) Origin）和网段（CIDR）。
// 值无效时返回错误、保留原来的设置，调用方记日志即可。
func SetDeploymentAllowlist(origins, cidrs []string) error {
	httpPolicy, err := NewPolicy(origins, cidrs)
	if err != nil {
		return err
	}
	dialPolicy, err := NewPolicy(nil, cidrs)
	if err != nil {
		return err
	}
	deployment.Store(&deploymentPolicies{http: httpPolicy, dial: dialPolicy})
	return nil
}

// DeploymentPolicy 返回按部署允许访问的内网地址和网段放行的 HTTP 出站策略（短信服务商、对象存储等）。
func DeploymentPolicy() Policy {
	if current := deployment.Load(); current != nil {
		return current.http
	}
	return noPrivatePolicy()
}

// DeploymentDialPolicy 返回只按部署允许访问的内网网段放行的策略，给非 HTTP 协议（例如 SMTP）拨号用：
// 允许的 HTTP Origin 不顺带放行其他协议。
func DeploymentDialPolicy() Policy {
	if current := deployment.Load(); current != nil {
		return current.dial
	}
	return noPrivatePolicy()
}

func noPrivatePolicy() Policy {
	policy, _ := NewPolicy(nil, nil)
	return policy
}
