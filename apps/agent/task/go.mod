module vogo-task-agent

go 1.24

require (
	gopkg.in/yaml.v3 v3.0.1
	vogo-agent-client v0.0.0
)

require github.com/gorilla/websocket v1.5.3 // indirect

replace vogo-agent-client => ../client
