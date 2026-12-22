package scripts_test

import (
	"context"
	"testing"

	"vogo-task-agent/scripts"
	_ "vogo-task-agent/scripts/gotask"
)

func TestBuiltInScriptsLoadWithValidDescriptions(t *testing.T) {
	catalog := scripts.Catalog()
	found := map[string]scripts.Spec{}
	for _, spec := range catalog {
		found[spec.Type+"/"+spec.Name] = spec
	}
	python, ok := found["python/example_echo"]
	if !ok || len(python.Digest) != 64 {
		t.Fatalf("the Python example must be built in with its SHA-256 digest: %#v", python)
	}
	if _, ok := found["go/example_echo"]; !ok {
		t.Fatal("the Go example must be built in")
	}
	source, _, ok := scripts.Python("example_echo")
	if !ok || len(source) == 0 {
		t.Fatal("the Python example source is not embedded")
	}
	source[0] ^= 0xff
	if again, _, _ := scripts.Python("example_echo"); again[0] == source[0] {
		t.Fatal("callers must not be able to modify the embedded script source")
	}
}

func TestRegisterGoRejectsInvalidDescriptions(t *testing.T) {
	for name, spec := range map[string]scripts.Spec{
		"duplicate":           {Name: "example_echo"},
		"uppercase name":      {Name: "Echo"},
		"path name":           {Name: "../echo"},
		"bad param type":      {Name: "bad_type", Params: []scripts.Param{{Name: "x", Type: "object"}}},
		"duplicate param":     {Name: "bad_dup", Params: []scripts.Param{{Name: "x", Type: "string"}, {Name: "x", Type: "string"}}},
		"invalid pattern":     {Name: "bad_pattern", Params: []scripts.Param{{Name: "x", Type: "string", Pattern: "("}}},
		"timeout above a day": {Name: "bad_timeout", TimeoutSeconds: 24*60*60 + 1},
	} {
		t.Run(name, func(t *testing.T) {
			defer func() {
				if recover() == nil {
					t.Fatal("an invalid Go script description was registered")
				}
			}()
			scripts.RegisterGo(spec, func(context.Context, scripts.GoInput) error { return nil })
		})
	}
}
