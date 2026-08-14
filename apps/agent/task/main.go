package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"

	"vogo-task-agent/internal/agent"
	"vogo-task-agent/internal/client"
	"vogo-task-agent/internal/config"
	"vogo-task-agent/internal/executor"
)

var version = "dev"

func main() {
	configPath := flag.String("config", "manifest/config/config.yaml", "agent YAML config path")
	showVersion := flag.Bool("version", false, "print agent version")
	health := flag.Bool("health-check", false, "validate local agent configuration")
	flag.Parse()
	if *showVersion {
		fmt.Println(version)
		return
	}
	logger := slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelInfo}))
	slog.SetDefault(logger)

	cfg, err := config.Load(*configPath)
	if err != nil {
		logger.Error("load agent config failed", "error", err)
		os.Exit(1)
	}
	if *health {
		if err := healthCheck(cfg); err != nil {
			logger.Error("agent health check failed", "error", err)
			os.Exit(1)
		}
		fmt.Println("healthy")
		return
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if err := client.EnsureCredentials(ctx, cfg.Server, cfg.Agent.TenantID, cfg.Agent.Environment, cfg.Agent.MachineID, cfg.Agent.ID); err != nil {
		logger.Error("enroll Agent credentials failed", "error", err)
		os.Exit(1)
	}
	api, err := client.New(cfg.Server, cfg.Agent.TenantID, cfg.Agent.Environment, cfg.Agent.MachineID, cfg.Agent.ID)
	if err != nil {
		logger.Error("create scheduler client failed", "error", err)
		os.Exit(1)
	}
	registry, err := buildRegistry(cfg)
	if err != nil {
		logger.Error("create handler registry failed", "error", err)
		os.Exit(1)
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
		LogChunkBytes: cfg.Agent.LogChunkBytes, SpoolDir: filepath.Join(cfg.Agent.DataDir, "spool"),
		CompletionDir: filepath.Join(cfg.Agent.DataDir, "completions"),
		SpoolMaxBytes: cfg.Agent.SpoolMaxBytes, CompletionMaxBytes: cfg.Agent.CompletionMaxBytes,
		DeadLetterMaxBytes: cfg.Agent.DeadLetterMaxBytes, API: api, Registry: registry, Logger: logger,
	})
	if err != nil {
		logger.Error("create agent manager failed", "error", err)
		os.Exit(1)
	}
	if err := manager.Run(ctx); err != nil && !errors.Is(err, context.Canceled) {
		logger.Error("agent stopped", "error", err)
		os.Exit(1)
	}
}

func buildRegistry(cfg config.Config) (*executor.Registry, error) {
	return executor.NewRegistry(executor.RegistryOptions{
		Enabled: cfg.Handlers.Enabled, AllowedCommands: cfg.Handlers.AllowedCommands,
		WorkspaceRoot: cfg.EffectiveWorkspaceRoot(), MaxOutputBytes: cfg.Handlers.MaxOutputBytes,
		KillGrace: cfg.Handlers.KillGrace,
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
	for _, directory := range []string{cfg.Agent.DataDir, cfg.EffectiveWorkspaceRoot()} {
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
