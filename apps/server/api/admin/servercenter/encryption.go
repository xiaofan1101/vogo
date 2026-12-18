package servercenter

import "github.com/gogf/gf/v2/frame/g"

// EncryptionMasterKeyItem 是一把主密钥：本地模式是指纹；KMS 是服务商、区域、密钥编号（访问凭据走云厂商角色，不在这里）。
type EncryptionMasterKeyItem struct {
	Mode        string `json:"mode"`
	Provider    string `json:"provider"`
	Region      string `json:"region"`
	KeyId       string `json:"keyId"`
	KeyVersion  string `json:"keyVersion"`
	Endpoint    string `json:"endpoint"`
	Fingerprint string `json:"fingerprint"`
	// Ref 是这把主密钥在信封里的标识。
	Ref       string `json:"ref"`
	AddedAt   string `json:"addedAt"`
	RetiredAt string `json:"retiredAt"`
}

// EncryptionRewrapItem 是最近一次重新加密任务的进度；Remaining 是扫描完时各主密钥（按 ref）还剩的信封数。
type EncryptionRewrapItem struct {
	State      string           `json:"state"`
	StartedAt  string           `json:"startedAt"`
	FinishedAt string           `json:"finishedAt"`
	StartedBy  string           `json:"startedBy"`
	Fields     int              `json:"fields"`
	Done       int              `json:"done"`
	Rows       int64            `json:"rows"`
	Rewrapped  int64            `json:"rewrapped"`
	Failed     int64            `json:"failed"`
	LastError  string           `json:"lastError"`
	Remaining  map[string]int64 `json:"remaining"`
}

// EncryptionLocalKeyHoldingItem 是一把本地主密钥在在线 Server 节点上的持有情况：role 同 ServerNodeMasterKeyItem；
// held 是持有它的在线节点数，missingNodes 是缺它的在线节点（节点名加节点号），缺的在「Server中心 → 节点管理」同步。
type EncryptionLocalKeyHoldingItem struct {
	Fingerprint  string   `json:"fingerprint"`
	GeneratedAt  string   `json:"generatedAt"`
	Role         string   `json:"role"`
	Held         int      `json:"held"`
	MissingNodes []string `json:"missingNodes"`
}

// EncryptionLocalKeyItem 是处理本次请求的节点持有的一把本地主密钥。
type EncryptionLocalKeyItem struct {
	Fingerprint string `json:"fingerprint"`
	// GeneratedAt 是生成时间（UTC RFC3339）：取文件名里的生成时间和文件修改时间中较早的一个。
	GeneratedAt string `json:"generatedAt"`
}

// EncryptionStatusReq 加密主密钥状态
type EncryptionStatusReq struct {
	g.Meta `path:"/encryption/status" method:"get" tags:"Server中心" summary:"获取加密主密钥状态"`
}

// EncryptionNodeProbe 是在线节点最近一次主密钥探测。缺少报告时 probedAt 为空。
type EncryptionNodeProbe struct {
	NodeId      int64  `json:"nodeId"`
	Name        string `json:"name"`
	ProbedAt    string `json:"probedAt"`
	ProbeStatus string `json:"probeStatus"`
	ProbeCheck  string `json:"probeCheck"`
	ProbeReason string `json:"probeReason"`
}

// EncryptionStatusRes 加密主密钥状态响应
type EncryptionStatusRes struct {
	Configured bool `json:"configured"`
	// SigningKeyState 是签名密钥状态：missing（未配置主密钥）、ok、unreadable（主密钥丢失或本节点缺少主密钥文件，解不开）。
	SigningKeyState     string                    `json:"signingKeyState"`
	Current             *EncryptionMasterKeyItem  `json:"current"`
	History             []EncryptionMasterKeyItem `json:"history"`
	ReuseSeconds        int64                     `json:"reuseSeconds"`
	MaxUses             int64                     `json:"maxUses"`
	CacheInitialSeconds int64                     `json:"cacheInitialSeconds"`
	CacheExtendSeconds  int64                     `json:"cacheExtendSeconds"`
	CacheMaxAgeSeconds  int64                     `json:"cacheMaxAgeSeconds"`
	CacheMaxEntries     int                       `json:"cacheMaxEntries"`
	// OnlineNodes 是在线 Server 节点数；MasterKeys 是当前、历史、后台生成过的和节点上有但没登记的本地主密钥的持有情况。
	NodeProbes  []EncryptionNodeProbe           `json:"nodeProbes"`
	OnlineNodes int                             `json:"onlineNodes"`
	MasterKeys  []EncryptionLocalKeyHoldingItem `json:"masterKeys"`
	// LocalKeys 是处理本次请求的节点持有的本地主密钥。
	LocalKeys []EncryptionLocalKeyItem `json:"localKeys"`
	// LocalKeyDir 是处理本次请求的节点的本地主密钥目录（绝对路径）。
	LocalKeyDir string `json:"localKeyDir"`
	// Rewrap 是最近一次重新加密任务；没跑过为 null。
	Rewrap *EncryptionRewrapItem `json:"rewrap"`
}

// EncryptionSaveReq 保存加密主密钥；password、code 是当前账号的密码和两步验证码（开了两步验证才填）。
type EncryptionSaveReq struct {
	g.Meta              `path:"/encryption/save" method:"post" tags:"Server中心" summary:"保存加密主密钥" transaction:"service"`
	Mode                string `json:"mode" v:"required|in:kms,local#encryption.mode_invalid|encryption.mode_invalid"`
	Provider            string `json:"provider" v:"max-length:16#encryption.provider_invalid"`
	Region              string `json:"region" v:"max-length:256#encryption.field_too_long"`
	KeyId               string `json:"keyId" v:"max-length:512#encryption.field_too_long"`
	KeyVersion          string `json:"keyVersion" v:"max-length:128#encryption.field_too_long"`
	Endpoint            string `json:"endpoint" v:"max-length:512#encryption.field_too_long"`
	Fingerprint         string `json:"fingerprint" v:"max-length:16#encryption.fingerprint_invalid"`
	ReuseSeconds        int64  `json:"reuseSeconds"`
	MaxUses             int64  `json:"maxUses"`
	CacheInitialSeconds int64  `json:"cacheInitialSeconds"`
	CacheExtendSeconds  int64  `json:"cacheExtendSeconds"`
	CacheMaxAgeSeconds  int64  `json:"cacheMaxAgeSeconds"`
	CacheMaxEntries     int    `json:"cacheMaxEntries"`
	// ResetSigningKey 只在签名密钥解不开（原主密钥找不回来）时使用：生成新的签名密钥，原来的手机号摘要、恢复码等随之失效。
	ResetSigningKey bool   `json:"resetSigningKey"`
	Password        string `json:"password" v:"required|max-length:128#user.current_password_required|auth.password_input_too_long"`
	Code            string `json:"code" v:"max-length:16#auth.mfa_code_format_invalid"`
}

// EncryptionSaveRes 保存加密主密钥响应
type EncryptionSaveRes struct{}

// EncryptionGenerateKeyReq 生成本地主密钥
type EncryptionGenerateKeyReq struct {
	g.Meta `path:"/encryption/local-key" method:"post" tags:"Server中心" summary:"生成本地主密钥" transaction:"service"`
}

// EncryptionGenerateKeyRes 生成的本地主密钥已写进处理请求的 Server 节点的主密钥目录；主密钥内容不返回，
// 别的节点在「Server中心 → 节点管理」同步。
type EncryptionGenerateKeyRes struct {
	Fingerprint string `json:"fingerprint"`
	// FileName 是主密钥文件名：指纹加生成时间（UTC），例如 3125dc1777fc320b-20261207T002159Z.key。
	FileName string `json:"fileName"`
	// Dir 是处理本次请求的节点的本地主密钥目录（绝对路径）。
	Dir string `json:"dir"`
}

// EncryptionRewrapReq 启动重新加密：把全部密文改用当前主密钥，并统计各主密钥还剩多少密文
type EncryptionRewrapReq struct {
	g.Meta `path:"/encryption/rewrap" method:"post" tags:"Server中心" summary:"启动重新加密" transaction:"service"`
}

// EncryptionRewrapRes 启动重新加密响应
type EncryptionRewrapRes struct{}

// EncryptionHistoryRemoveReq 删除历史主密钥；password、code 是当前账号的密码和两步验证码。
type EncryptionHistoryRemoveReq struct {
	g.Meta   `path:"/encryption/history-remove" method:"post" tags:"Server中心" summary:"删除历史主密钥" transaction:"service"`
	Ref      string `json:"ref" v:"required|max-length:1024#encryption.history_not_found|encryption.history_not_found"`
	Password string `json:"password" v:"required|max-length:128#user.current_password_required|auth.password_input_too_long"`
	Code     string `json:"code" v:"max-length:16#auth.mfa_code_format_invalid"`
}

// EncryptionHistoryRemoveRes 删除历史主密钥响应
type EncryptionHistoryRemoveRes struct{}
