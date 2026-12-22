package scriptspec_test

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"vogo-agent-scriptspec"
)

func TestValidateParamsFollowsTheScriptDescription(t *testing.T) {
	low, high := 1.0, 10.0
	spec := scriptspec.Spec{Type: scriptspec.TypeGo, Name: "spec", Params: []scriptspec.Param{
		{Name: "name", Type: scriptspec.ParamString, Required: true, MaxLength: 5, Pattern: "[a-z]+"},
		{Name: "count", Type: scriptspec.ParamInteger, Min: &low, Max: &high},
		{Name: "ratio", Type: scriptspec.ParamNumber},
		{Name: "mode", Type: scriptspec.ParamString, Enum: []string{"fast", "safe"}},
		{Name: "dry", Type: scriptspec.ParamBoolean},
	}}
	accepted, err := scriptspec.ValidateParams(spec, decode(t, `{"name":"abc","count":3,"ratio":0.5,"mode":"safe","dry":true}`))
	if err != nil {
		t.Fatal(err)
	}
	if accepted["count"] != int64(3) || accepted["ratio"] != 0.5 {
		t.Fatalf("numbers were not normalized: %#v", accepted)
	}
	for raw, want := range map[string]scriptspec.ParamError{
		`{"name":"abc","shell":"id"}`: {Param: "shell", Reason: scriptspec.ReasonUndeclared},
		`{}`:                          {Param: "name", Reason: scriptspec.ReasonRequired},
		`{"name":"abcdef"}`:           {Param: "name", Reason: scriptspec.ReasonLength},
		`{"name":"ABC"}`:              {Param: "name", Reason: scriptspec.ReasonPattern},
		`{"name":"a","count":0}`:      {Param: "count", Reason: scriptspec.ReasonRange},
		`{"name":"a","count":11}`:     {Param: "count", Reason: scriptspec.ReasonRange},
		`{"name":"a","count":1.5}`:    {Param: "count", Reason: scriptspec.ReasonType},
		`{"name":"a","mode":"other"}`: {Param: "mode", Reason: scriptspec.ReasonEnum},
		`{"name":"a","ratio":"1"}`:    {Param: "ratio", Reason: scriptspec.ReasonType},
		`{"name":"a","dry":"true"}`:   {Param: "dry", Reason: scriptspec.ReasonType},
		`{"name":{"x":1}}`:            {Param: "name", Reason: scriptspec.ReasonType},
	} {
		_, err := scriptspec.ValidateParams(spec, decode(t, raw))
		var paramErr *scriptspec.ParamError
		if !errors.As(err, &paramErr) || *paramErr != want {
			t.Fatalf("params %s: got %v, want %+v", raw, err, want)
		}
	}
}

func TestValidateSpecRejectsReportsOutsideTheRules(t *testing.T) {
	digest := strings.Repeat("a", 64)
	valid := scriptspec.Spec{Type: scriptspec.TypePython, Name: "echo", Digest: digest,
		Params: []scriptspec.Param{{Name: "x", Type: scriptspec.ParamString}}}
	if err := scriptspec.ValidateSpec(valid); err != nil {
		t.Fatal(err)
	}
	for name, mutate := range map[string]func(*scriptspec.Spec){
		"unknown type":           func(s *scriptspec.Spec) { s.Type = "shell" },
		"python without digest":  func(s *scriptspec.Spec) { s.Digest = "" },
		"go with digest":         func(s *scriptspec.Spec) { s.Type = scriptspec.TypeGo },
		"malformed digest":       func(s *scriptspec.Spec) { s.Digest = strings.Repeat("Z", 64) },
		"path in name":           func(s *scriptspec.Spec) { s.Name = "../echo" },
		"too many params":        func(s *scriptspec.Spec) { s.Params = make([]scriptspec.Param, scriptspec.MaxParams+1) },
		"duplicate param":        func(s *scriptspec.Spec) { s.Params = append(s.Params, s.Params[0]) },
		"unsupported param type": func(s *scriptspec.Spec) { s.Params[0].Type = "object" },
		"invalid pattern":        func(s *scriptspec.Spec) { s.Params[0].Pattern = "(" },
		"timeout above a day":    func(s *scriptspec.Spec) { s.TimeoutSeconds = scriptspec.MaxTimeoutSeconds + 1 },
		"min above max":          func(s *scriptspec.Spec) { low, high := 2.0, 1.0; s.Params[0].Min, s.Params[0].Max = &low, &high },
		"description too long":   func(s *scriptspec.Spec) { s.Description = strings.Repeat("x", scriptspec.MaxDescriptionLength+1) },
	} {
		t.Run(name, func(t *testing.T) {
			spec := valid
			spec.Params = append([]scriptspec.Param(nil), valid.Params...)
			mutate(&spec)
			if err := scriptspec.ValidateSpec(spec); err == nil {
				t.Fatalf("invalid script description was accepted: %#v", spec)
			}
		})
	}
}

func decode(t *testing.T, raw string) map[string]any {
	t.Helper()
	decoder := json.NewDecoder(strings.NewReader(raw))
	decoder.UseNumber()
	var result map[string]any
	if err := decoder.Decode(&result); err != nil {
		t.Fatal(err)
	}
	return result
}
