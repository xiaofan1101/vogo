package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/signal"
	"syscall"

	_ "vogo-task-agent/internal/packed"

	"github.com/gogf/gf/v2/errors/gerror"
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gcmd"
	"github.com/gogf/gf/v2/os/gctx"
	"github.com/gogf/gf/v2/os/glog"

	"vogo-task-agent/internal/agent"
	"vogo-task-agent/internal/client"
	"vogo-task-agent/internal/config"
	"vogo-task-agent/internal/executor"
	agentlogging "vogo-task-agent/internal/logging"
)

var version = "dev"

var mainCommand = gcmd.Command{
	Name:   "vogo-agent-task",
	Usage:  "vogo-agent-task [OPTION]",
	Brief:  "Vogo Task Agent",
	Strict: true,
	Arguments: []gcmd.Argument{
		{Name: "version", Short: "v", Brief: "print Agent version", Orphan: true},
		{Name: "health-check", Brief: "validate embedded configuration and local runtime", Orphan: true},
	},
	Func: runAgent,
}

func main() {
	glog.SetDefaultHandler(glog.HandlerJson)
	if err := mainCommand.RunWithError(gctx.GetInitCtx()); err != nil {
		g.Log().Error(gctx.GetInitCtx(), "Task Agent stopped", g.Map{"error": err})
		os.Exit(1)
	}
}

func runAgent(ctx context.Context, parser *gcmd.Parser) error {
	if parser.GetOpt("version") != nil {
		fmt.Println(version)
		return nil
	}
	executablePath, err := os.Executable()
	if err != nil {
		return gerror.Wrap(err, "resolve Agent executable")
	}
	cfg, err := config.Load(ctx, executablePath)
	if err != nil {
		return gerror.Wrap(err, "load embedded Agent configuration")
	}
	logger := agentlogging.New(ctx)
	if parser.GetOpt("health-check") != nil {
		if err := healthCheck(cfg); err != nil {
			return gerror.Wrap(err, "Agent health check")
		}
		fmt.Println("healthy")
		return nil
	}
	ctx, stop := signal.NotifyContext(ctx, os.Interrupt, syscall.SIGTERM)
	defer stop()
	if err := client.WaitForCredentials(ctx, cfg.Server, cfg.Agent.TenantID, cfg.Agent.Environment, cfg.Agent.MachineID, cfg.Agent.ID, logger); err != nil {
		if errors.Is(err, context.Canceled) {
			return nil
		}
		return gerror.Wrap(err, "enroll Agent credentials")
	}
	api, err := client.New(cfg.Server, cfg.Agent.TenantID, cfg.Agent.Environment, cfg.Agent.MachineID, cfg.Agent.ID, logger)
	if err != nil {
		return gerror.Wrap(err, "create scheduler client")
	}
	// 上次异常退出时没来得及删的执行目录，在接任务之前删掉。
	if err := executor.CleanWorkspace(cfg.Paths.Workspace); err != nil {
		return gerror.Wrap(err, "clean Agent workspace")
	}
	registry, err := buildRegistry(cfg)
	if err != nil {
		return gerror.Wrap(err, "create handler registry")
	}
	capabilities := cfg.Agent.Capabilities
	if len(capabilities) == 0 {
		capabilities = registry.Capabilities()
	}
	manager, err := agent.NewManager(agent.Options{
		AgentID: cfg.Agent.ID, Environment: cfg.Agent.Environment, Version: version,
		Labels: cfg.Agent.Labels, Slots: cfg.Agent.Slots, Capabilities: capabilities,
		HeartbeatInterval: cfg.Agent.HeartbeatInterval, LeaseRenewInterval: cfg.Agent.LeaseRenewInterval,
		LongPollTimeout: cfg.Agent.PollTimeout, ShutdownTimeout: cfg.Agent.ShutdownTimeout,
		LogChunkBytes: cfg.Agent.LogChunkBytes, SpoolDir: cfg.Paths.Spool, CompletionDir: cfg.Paths.Completions,
		SpoolMaxBytes: cfg.Agent.SpoolMaxBytes, CompletionMaxBytes: cfg.Agent.CompletionMaxBytes,
		DeadLetterMaxBytes: cfg.Agent.DeadLetterMaxBytes, API: api, Registry: registry, Logger: logger,
	})
	if err != nil {
		return gerror.Wrap(err, "create Agent manager")
	}
	if err := manager.Run(ctx); err != nil && !errors.Is(err, context.Canceled) {
		return gerror.Wrap(err, "run Agent manager")
	}
	return nil
}

func buildRegistry(cfg config.Config) (*executor.Registry, error) {
	return executor.NewRegistry(executor.RegistryOptions{
		Enabled: cfg.Handlers.Enabled,
		Scripts: executor.ScriptOptions{
			Scripts: cfg.Scripts.Enabled, PythonInterpreter: cfg.Scripts.Python.Interpreter,
			WorkspaceRoot: cfg.Paths.Workspace, StateRoot: cfg.Paths.State,
			MaxOutputBytes: cfg.Handlers.MaxOutputBytes, KillGrace: cfg.Handlers.KillGrace,
		},
		Runtime: executor.RuntimeLimits{
			MaxExecutionSeconds: cfg.Runtime.MaxExecutionSeconds, MaxPayloadBytes: cfg.Runtime.MaxPayloadBytes,
		},
		HTTP: executor.HTTPOptions{
			Timeout: cfg.HTTP.Timeout, MaxResponseBytes: cfg.HTTP.MaxResponseBytes,
			AllowedCIDRs: cfg.HTTP.AllowedCIDRs,
		},
	})
}

func healthCheck(cfg config.Config) error {
	_, tokenErr := cfg.TokenProvider()()
	_, clientErr := client.New(cfg.Server, cfg.Agent.TenantID, cfg.Agent.Environment, cfg.Agent.MachineID, cfg.Agent.ID)
	if tokenErr != nil || clientErr != nil {
		if !cfg.Server.AutomaticEnrollmentConfigured() {
			if tokenErr != nil {
				return tokenErr
			}
			return clientErr
		}
		if err := client.ValidateEnrollmentConfiguration(cfg.Server, cfg.Agent.TenantID, cfg.Agent.MachineID, cfg.Agent.ID); err != nil {
			return err
		}
	}
	if _, err := buildRegistry(cfg); err != nil {
		return err
	}
	for _, directory := range []string{cfg.Paths.TaskDir, cfg.Paths.Workspace, cfg.Paths.State} {
		if err := os.MkdirAll(directory, 0o700); err != nil {
			return err
		}
		probe, err := os.CreateTemp(directory, ".health-*")
		if err != nil {
			return err
		}
		name := probe.Name()
		if err := probe.Close(); err != nil {
			return err
		}
		if err := os.Remove(name); err != nil {
			return err
		}
	}
	return nil
}
