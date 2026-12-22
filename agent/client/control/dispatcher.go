// Package control 接收 Server 下发的控制命令，交给具体 Agent 处理后应答；采集剖析的命令在这里直接处理。
package control

import (
	"context"
	"sync"
	"time"

	"vogo-agent-client/logging"
	"vogo-agent-client/profiling"
	"vogo-agent-client/protocol"
)

const acknowledgeTimeout = 10 * time.Second

type API interface {
	profiling.API
	Commands() <-chan protocol.Command
}

// Handler 处理一条命令，返回应答的状态和说明。它不能阻塞：后面的命令要等它返回。
// 没通过检查的命令和采集剖析的命令不会交给它。
type Handler func(protocol.Command) (status, message string)

type Dispatcher struct {
	agentID  string
	api      API
	handle   Handler
	logger   logging.Logger
	profiler *profiling.Worker
	acks     chan protocol.CommandAckRequest
}

func NewDispatcher(agentID string, api API, handle Handler, logger logging.Logger) *Dispatcher {
	return &Dispatcher{
		agentID: agentID, api: api, handle: handle, logger: logger,
		profiler: profiling.NewWorker(agentID, api, logger),
		acks:     make(chan protocol.CommandAckRequest, protocol.MaxControlCommands),
	}
}

// PendingAcks 是还没发出的应答数，计入诊断报告的队列深度。
func (d *Dispatcher) PendingAcks() int {
	return len(d.acks)
}

// Run 接收并处理命令，直到 ctx 结束。
func (d *Dispatcher) Run(ctx context.Context) {
	var loops sync.WaitGroup
	loops.Go(func() { d.receive(ctx) })
	loops.Go(func() { d.acknowledge(ctx) })
	loops.Go(func() { d.profiler.Run(ctx) })
	loops.Wait()
}

func (d *Dispatcher) receive(ctx context.Context) {
	commands := d.api.Commands()
	for {
		select {
		case <-ctx.Done():
			return
		case command, open := <-commands:
			if !open {
				return
			}
			status, message, answered := d.apply(command)
			if answered {
				continue
			}
			if status == protocol.CommandStatusFailed {
				d.logger.Warn("control command rejected", "commandId", logging.Bounded(command.ID), "commandType", logging.Bounded(command.Type))
			}
			select {
			case d.acks <- protocol.CommandAckRequest{AgentID: d.agentID, CommandID: command.ID, Status: status, Message: message}:
			default:
				// The local command has already been applied. The Server keeps the
				// command durable and will resend it, so dropping only this ACK is
				// safer than blocking command consumption behind a slow control RPC.
				d.logger.Warn("command acknowledgement queue is full", "commandId", command.ID)
			}
		}
	}
}

// apply 处理一条命令。answered 为 true 表示不用在这里应答：剖析命令由采集器在真正开始采集时应答。
func (d *Dispatcher) apply(command protocol.Command) (status, message string, answered bool) {
	if command.ValidationError != "" {
		return protocol.CommandStatusFailed, "invalid control command", false
	}
	if command.Type == protocol.CommandProfile {
		if d.profiler.Submit(command) {
			return "", "", true
		}
		return protocol.CommandStatusFailed, "profile queue is full", false
	}
	status, message = d.handle(command)
	return status, message, false
}

func (d *Dispatcher) acknowledge(ctx context.Context) {
	for {
		select {
		case <-ctx.Done():
			return
		case request := <-d.acks:
			requestCtx, cancel := context.WithTimeout(ctx, acknowledgeTimeout)
			err := d.api.AckCommand(requestCtx, request)
			cancel()
			if err != nil {
				d.logger.Warn("command acknowledgement failed", "commandId", request.CommandID, "error", err)
			}
		}
	}
}
