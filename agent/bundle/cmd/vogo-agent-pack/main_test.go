package main

import (
	"bytes"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	agentbundle "vogo-agent-bundle"
)

func TestRunPacksTicketlessBootstrapAndWritesExecutable(t *testing.T) {
	temporaryDirectory := t.TempDir()
	inputPath := filepath.Join(temporaryDirectory, "template")
	outputPath := filepath.Join(temporaryDirectory, "vogo-agent-task")
	template := []byte("agent-template-binary")
	if err := os.WriteFile(inputPath, template, 0o600); err != nil {
		t.Fatal(err)
	}

	if err := run([]string{
		"-input", inputPath,
		"-output", outputPath,
		"-tenant", "tenant-a",
		"-environment", "development",
	}, &bytes.Buffer{}); err != nil {
		t.Fatal(err)
	}

	packed, err := os.ReadFile(outputPath)
	if err != nil {
		t.Fatal(err)
	}
	bootstrap, baseLength, err := agentbundle.Read(bytes.NewReader(packed), int64(len(packed)))
	if err != nil {
		t.Fatal(err)
	}
	if bootstrap.TenantID != "tenant-a" || bootstrap.Environment != "development" {
		t.Fatalf("unexpected bootstrap: %+v", bootstrap)
	}
	if bootstrap.EnrollmentToken != "" {
		t.Fatal("footer CLI must not put an enrollment ticket in the Agent")
	}
	if baseLength != int64(len(template)) || !bytes.Equal(packed[:baseLength], template) {
		t.Fatal("footer CLI changed the Agent template bytes")
	}
	info, err := os.Stat(outputPath)
	if err != nil {
		t.Fatal(err)
	}
	if got := info.Mode().Perm(); got != 0o555 {
		t.Fatalf("output mode=%#o want=%#o", got, fs.FileMode(0o555))
	}
}

func TestRunRemovesExistingEnrollmentTicketFromTemplate(t *testing.T) {
	temporaryDirectory := t.TempDir()
	inputPath := filepath.Join(temporaryDirectory, "ticketed-template")
	outputPath := filepath.Join(temporaryDirectory, "ticketless-agent")
	template := []byte("agent-template-binary")
	ticketed, err := agentbundle.Pack(template, agentbundle.BootstrapConfig{
		TenantID: "old-tenant", Environment: "old-environment", EnrollmentToken: "one-time-ticket",
	})
	if err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(inputPath, ticketed, 0o600); err != nil {
		t.Fatal(err)
	}

	if err = run([]string{
		"-input", inputPath,
		"-output", outputPath,
		"-tenant", "tenant-a",
		"-environment", "development",
	}, &bytes.Buffer{}); err != nil {
		t.Fatal(err)
	}

	packed, err := os.ReadFile(outputPath)
	if err != nil {
		t.Fatal(err)
	}
	bootstrap, baseLength, err := agentbundle.Read(bytes.NewReader(packed), int64(len(packed)))
	if err != nil {
		t.Fatal(err)
	}
	if bootstrap.EnrollmentToken != "" {
		t.Fatal("footer CLI retained an enrollment ticket from its input")
	}
	if baseLength != int64(len(template)) || !bytes.Equal(packed[:baseLength], template) {
		t.Fatal("footer CLI nested the previous bootstrap footer")
	}
}

func TestRunRequiresEveryBootstrapArgument(t *testing.T) {
	for _, arguments := range [][]string{
		{"-output", "agent", "-tenant", "tenant-a", "-environment", "development"},
		{"-input", "template", "-tenant", "tenant-a", "-environment", "development"},
		{"-input", "template", "-output", "agent", "-environment", "development"},
		{"-input", "template", "-output", "agent", "-tenant", "tenant-a"},
	} {
		if err := run(arguments, &bytes.Buffer{}); err == nil {
			t.Fatalf("missing required argument was accepted: %v", arguments)
		}
	}
}

func TestRunPreservesInputAndOutputErrors(t *testing.T) {
	temporaryDirectory := t.TempDir()
	missingInput := filepath.Join(temporaryDirectory, "missing-template")
	err := run([]string{
		"-input", missingInput,
		"-output", filepath.Join(temporaryDirectory, "agent"),
		"-tenant", "tenant-a",
		"-environment", "development",
	}, &bytes.Buffer{})
	if !errors.Is(err, fs.ErrNotExist) || !strings.Contains(err.Error(), missingInput) {
		t.Fatalf("input error lost its original cause: %v", err)
	}

	inputPath := filepath.Join(temporaryDirectory, "template")
	if err = os.WriteFile(inputPath, []byte("template"), 0o600); err != nil {
		t.Fatal(err)
	}
	missingOutputDirectory := filepath.Join(temporaryDirectory, "missing", "agent")
	err = run([]string{
		"-input", inputPath,
		"-output", missingOutputDirectory,
		"-tenant", "tenant-a",
		"-environment", "development",
	}, &bytes.Buffer{})
	if !errors.Is(err, fs.ErrNotExist) || !strings.Contains(err.Error(), missingOutputDirectory) {
		t.Fatalf("output error lost its original cause: %v", err)
	}
}

func TestRunReturnsBundleValidationCause(t *testing.T) {
	temporaryDirectory := t.TempDir()
	inputPath := filepath.Join(temporaryDirectory, "template")
	if err := os.WriteFile(inputPath, []byte("template"), 0o600); err != nil {
		t.Fatal(err)
	}
	err := run([]string{
		"-input", inputPath,
		"-output", filepath.Join(temporaryDirectory, "agent"),
		"-tenant", "invalid tenant",
		"-environment", "development",
	}, &bytes.Buffer{})
	if err == nil || !strings.Contains(err.Error(), "tenantId must be") {
		t.Fatalf("bundle validation cause was not preserved: %v", err)
	}
}
