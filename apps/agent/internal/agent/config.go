package agent

import (
	"os"
	"strconv"
	"strings"
)

const Version = "0.1.0"

type Config struct {
	AgentId      string
	ServerURL    string
	Token        string
	Hostname     string
	Capabilities []string
	Slots        int
}

func LoadConfigFromEnv() Config {
	hostname, _ := os.Hostname()
	if hostname == "" {
		hostname = "unknown"
	}
	agentId := strings.TrimSpace(os.Getenv("VOGO_AGENT_ID"))
	if agentId == "" {
		agentId = hostname
	}
	return Config{
		AgentId:      agentId,
		ServerURL:    envString("VOGO_AGENT_SERVER_URL", "ws://127.0.0.1:8000/api/v1/data-integration/agent/ws"),
		Token:        envString("VOGO_AGENT_TOKEN", "dev-rule-agent-token"),
		Hostname:     hostname,
		Capabilities: envList("VOGO_AGENT_CAPABILITIES", []string{"kafka", "s3", "http", "log"}),
		Slots:        envInt("VOGO_AGENT_SLOTS", 4),
	}
}

func envString(key, fallback string) string {
	value := strings.TrimSpace(os.Getenv(key))
	if value == "" {
		return fallback
	}
	return value
}

func envList(key string, fallback []string) []string {
	value := strings.TrimSpace(os.Getenv(key))
	if value == "" {
		return append([]string{}, fallback...)
	}
	items := strings.Split(value, ",")
	result := make([]string, 0, len(items))
	for _, item := range items {
		item = strings.TrimSpace(item)
		if item != "" {
			result = append(result, item)
		}
	}
	if len(result) == 0 {
		return append([]string{}, fallback...)
	}
	return result
}

func envInt(key string, fallback int) int {
	value := strings.TrimSpace(os.Getenv(key))
	if value == "" {
		return fallback
	}
	parsed, err := strconv.Atoi(value)
	if err != nil || parsed <= 0 {
		return fallback
	}
	return parsed
}
