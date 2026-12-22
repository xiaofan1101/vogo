package remoteconfig

import (
	"context"
	"encoding/json"
	"errors"
	"testing"

	"vogo-agent-client/logging"
	"vogo-agent-client/protocol"
)

type fakeAPI struct {
	response protocol.ConfigGetResponse
	err      error
	known    []int64
}

func (f *fakeAPI) GetConfiguration(_ context.Context, request protocol.ConfigGetRequest) (protocol.ConfigGetResponse, error) {
	f.known = append(f.known, request.KnownRevision)
	return f.response, f.err
}

func TestSyncAppliesEachRevisionOnce(t *testing.T) {
	api := &fakeAPI{response: protocol.ConfigGetResponse{Revision: 7, Changed: true, Settings: map[string]any{"limit": float64(1)}}}
	var applied []int64
	syncer := NewSyncer(api, func(revision int64, settings map[string]any) error {
		if settings["limit"] != float64(1) {
			t.Fatalf("settings were not passed on: %#v", settings)
		}
		applied = append(applied, revision)
		return nil
	}, logging.Default())
	if syncer.Revision() != 0 {
		t.Fatalf("revision before the first synchronization = %d", syncer.Revision())
	}

	if err := syncer.Sync(t.Context()); err != nil {
		t.Fatal(err)
	}
	api.response = protocol.ConfigGetResponse{Revision: 7}
	if err := syncer.Sync(t.Context()); err != nil {
		t.Fatal(err)
	}

	if syncer.Revision() != 7 || len(applied) != 1 || applied[0] != 7 {
		t.Fatalf("revision=%d applied=%v", syncer.Revision(), applied)
	}
	if len(api.known) != 2 || api.known[0] != 0 || api.known[1] != 7 {
		t.Fatalf("Server was not told the active revision: %v", api.known)
	}
}

func TestSyncKeepsTheActiveRevisionWhenTheUpdateIsUnusable(t *testing.T) {
	for name, api := range map[string]*fakeAPI{
		"request failed":              {err: errors.New("connection closed")},
		"no revision":                 {response: protocol.ConfigGetResponse{Changed: true}},
		"older revision":              {response: protocol.ConfigGetResponse{Revision: 2, Changed: true}},
		"unchanged but other version": {response: protocol.ConfigGetResponse{Revision: 4}},
		"rejected by the Agent":       {response: protocol.ConfigGetResponse{Revision: 4, Changed: true}},
	} {
		t.Run(name, func(t *testing.T) {
			syncer := NewSyncer(api, func(int64, map[string]any) error { return errors.New("unsupported field") }, logging.Default())
			syncer.revision.Store(3)
			if err := syncer.Sync(t.Context()); err == nil {
				t.Fatal("an unusable update was reported as synchronized")
			}
			if syncer.Revision() != 3 {
				t.Fatalf("an unusable update moved the active revision to %d", syncer.Revision())
			}
		})
	}
}

func TestSettingsRejectValuesOfAnotherType(t *testing.T) {
	for _, value := range []any{"5", 1.5, true, nil, json.Number("1.5"), []any{1}} {
		if _, ok := Integer(value); ok {
			t.Fatalf("%#v was accepted as an integer", value)
		}
	}
	for _, value := range []any{5, int64(5), float64(5), json.Number("5")} {
		if got, ok := PositiveInt(value); !ok || got != 5 {
			t.Fatalf("PositiveInt(%#v) = %d, %t", value, got, ok)
		}
	}
	if _, ok := PositiveInt(float64(0)); ok {
		t.Fatal("zero was accepted as a positive integer")
	}
	for _, value := range []any{"http", []any{"http", 1}, []any{"http", " "}, []string{""}} {
		if _, ok := StringSlice(value); ok {
			t.Fatalf("%#v was accepted as a string array", value)
		}
	}
	if items, ok := StringSlice([]any{"http", "go"}); !ok || len(items) != 2 || items[1] != "go" {
		t.Fatalf("string array = %v, %t", items, ok)
	}
	if HasOnlyKeys(map[string]any{"known": 1, "unknown": 2}, "known") || !HasOnlyKeys(nil, "known") {
		t.Fatal("unknown keys were not detected")
	}
}
