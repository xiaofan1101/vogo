package main

import (
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	agentbundle "vogo-agent-bundle"
)

const outputMode = 0o555

func main() {
	if err := run(os.Args[1:], os.Stderr); err != nil {
		_, _ = fmt.Fprintf(os.Stderr, "vogo-agent-pack: %v\n", err)
		os.Exit(1)
	}
}

func run(arguments []string, errorOutput io.Writer) error {
	flags := flag.NewFlagSet("vogo-agent-pack", flag.ContinueOnError)
	flags.SetOutput(errorOutput)
	var (
		inputPath   = flags.String("input", "", "Agent template executable")
		outputPath  = flags.String("output", "", "ticketless Agent executable")
		tenantID    = flags.String("tenant", "", "tenant ID")
		environment = flags.String("environment", "", "runtime environment code")
	)
	if err := flags.Parse(arguments); err != nil {
		return fmt.Errorf("parse Agent footer arguments: %w", err)
	}
	if flags.NArg() != 0 {
		return fmt.Errorf("unexpected positional arguments: %s", strings.Join(flags.Args(), " "))
	}
	for _, required := range []struct {
		name  string
		value string
	}{
		{name: "input", value: *inputPath},
		{name: "output", value: *outputPath},
		{name: "tenant", value: *tenantID},
		{name: "environment", value: *environment},
	} {
		if strings.TrimSpace(required.value) == "" {
			return fmt.Errorf("-%s is required", required.name)
		}
	}

	template, err := os.ReadFile(*inputPath)
	if err != nil {
		return fmt.Errorf("read Agent template %q: %w", *inputPath, err)
	}
	packed, err := agentbundle.Pack(template, agentbundle.BootstrapConfig{
		TenantID:    *tenantID,
		Environment: *environment,
	})
	if err != nil {
		return fmt.Errorf("pack ticketless Agent footer: %w", err)
	}
	if err = writeExecutable(*outputPath, packed); err != nil {
		return fmt.Errorf("write Agent executable %q: %w", *outputPath, err)
	}
	return nil
}

func writeExecutable(path string, content []byte) error {
	temporary, err := os.CreateTemp(filepath.Dir(path), ".vogo-agent-pack-*")
	if err != nil {
		return err
	}
	temporaryPath := temporary.Name()
	defer os.Remove(temporaryPath)

	if _, err = temporary.Write(content); err != nil {
		_ = temporary.Close()
		return err
	}
	if err = temporary.Sync(); err != nil {
		_ = temporary.Close()
		return err
	}
	if err = temporary.Chmod(outputMode); err != nil {
		_ = temporary.Close()
		return err
	}
	if err = temporary.Close(); err != nil {
		return err
	}
	return os.Rename(temporaryPath, path)
}
