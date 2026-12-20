package v1

// Param 是内置脚本说明里的一个参数。
type Param struct {
	Name        string   `json:"name"`
	Type        string   `json:"type" dc:"string、integer、number、boolean"`
	Required    bool     `json:"required"`
	Description string   `json:"description"`
	MaxLength   int      `json:"maxLength"`
	Min         *float64 `json:"min"`
	Max         *float64 `json:"max"`
	Enum        []string `json:"enum"`
	Pattern     string   `json:"pattern"`
}

// Item 是运行环境里 Agent 报上来的一个内置脚本；多个 Agent 报的说明不同时取最近注册的那一份。
type Item struct {
	Type           string  `json:"type" dc:"python 或 go"`
	Name           string  `json:"name"`
	Description    string  `json:"description"`
	TimeoutSeconds int     `json:"timeoutSeconds"`
	Params         []Param `json:"params"`
	Digest         string  `json:"digest" dc:"Python 脚本内容的 SHA-256"`
	AgentCount     int     `json:"agentCount" dc:"报了这个脚本的 Agent 数"`
}
