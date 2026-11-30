package safelog

import (
	"reflect"
	"testing"
)

func TestRedactPayloadReturnsACopyAndKeepsTheInput(t *testing.T) {
	input := map[string]any{
		"name":   "tenant",
		"nested": map[string]any{"client_secret": "s"},
		"list":   []any{"https://x.example/a?sig=1", map[string]any{"token": "t"}},
		"module": "m",
	}
	before := map[string]any{
		"name":   "tenant",
		"nested": map[string]any{"client_secret": "s"},
		"list":   []any{"https://x.example/a?sig=1", map[string]any{"token": "t"}},
		"module": "m",
	}
	got := RedactPayload(input, func(key string) bool { return key == "module" })
	want := map[string]any{
		"name":   "tenant",
		"nested": map[string]any{"client_secret": RedactedPayloadValue},
		"list":   []any{RedactedPayloadValue, map[string]any{"token": RedactedPayloadValue}},
		"module": RedactedPayloadValue,
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("redacted = %#v, want %#v", got, want)
	}
	if !reflect.DeepEqual(input, before) {
		t.Fatalf("RedactPayload must not modify its input: %#v", input)
	}
}
