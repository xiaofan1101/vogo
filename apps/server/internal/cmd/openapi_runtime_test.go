package cmd

import (
	"bytes"
	"encoding/json"
	"os"
	"testing"
)

func TestRuntimeOpenAPIUsesTheGeneratedContractAsItsSingleSource(t *testing.T) {
	runtimeSpec, err := os.ReadFile("admin-openapi.json")
	if err != nil {
		t.Fatalf("read runtime OpenAPI artifact: %v", err)
	}
	generatedSpec, err := os.ReadFile("../../../../docs/generated/admin-openapi.json")
	if err != nil {
		t.Fatalf("read generated OpenAPI artifact: %v", err)
	}
	if !json.Valid(runtimeSpec) || !bytes.Equal(runtimeSpec, generatedSpec) {
		t.Fatal("runtime /api.json artifact must exactly match docs/generated/admin-openapi.json")
	}
	cmdSource, err := os.ReadFile("cmd.go")
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Contains(cmdSource, []byte("bindAPIReference(s)")) {
		t.Fatal("server does not bind the generated runtime API reference")
	}
}
