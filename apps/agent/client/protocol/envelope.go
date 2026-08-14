package protocol

import (
	"encoding/json"
	"fmt"
)

const Version = "1"

type Channel string

const (
	ChannelControl    Channel = "control"
	ChannelTask       Channel = "task"
	ChannelReport     Channel = "report"
	ChannelLog        Channel = "log"
	ChannelConfig     Channel = "config"
	ChannelDiagnostic Channel = "diagnostic"
)

var Channels = []Channel{ChannelControl, ChannelTask, ChannelReport, ChannelLog, ChannelConfig, ChannelDiagnostic}

type Envelope struct {
	ID      string          `json:"id"`
	Type    string          `json:"type"`
	Payload json.RawMessage `json:"payload,omitempty"`
	Error   *Error          `json:"error,omitempty"`
}

type Error struct {
	Code      int    `json:"code"`
	Message   string `json:"message"`
	Retryable bool   `json:"retryable"`
}

func (e *Error) Error() string {
	if e == nil {
		return "remote error"
	}
	if e.Code == 0 {
		return e.Message
	}
	return fmt.Sprintf("remote error %d: %s", e.Code, e.Message)
}

func (e *Error) Permanent() bool {
	return e != nil && !e.Retryable
}

func IsChannel(value Channel) bool {
	for _, channel := range Channels {
		if value == channel {
			return true
		}
	}
	return false
}
