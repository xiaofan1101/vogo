package apisweep

import "testing"

func TestSweepRejectsTransportErrorsEvenAfterSuccess(t *testing.T) {
	rep := report{Ops: []opSummary{{Op: "GET /example", OK: true, Calls: 2}}, Calls: []callResult{{Op: "GET /example", Status: 200, OK: true}, {Op: "GET /example", Code: -1}}}
	if len(rep.unexpected()) == 0 {
		t.Fatal("transport error hidden by another successful request")
	}
}

func TestSweepRequiresSuccessInOwnCase(t *testing.T) {
	op := &operation{Method: "POST", Path: apiPrefix + "/example"}
	s := &sweep{}
	for _, variant := range []string{"login", "setup", "helper", "background"} {
		s.results = append(s.results, callResult{Op: op.key(), Variant: variant, Status: 200, OK: true})
	}
	s.results = append(s.results, callResult{Op: op.key(), Variant: variantRequired, Status: 400, Code: 20002})
	if len(s.report([]*operation{op}).unexpected()) == 0 {
		t.Fatal("setup or helper calls masked a failing case")
	}
	s.results = append(s.results, callResult{Op: op.key(), Variant: variantRequired, Status: 200, OK: true})
	if failures := s.report([]*operation{op}).unexpected(); len(failures) != 0 {
		t.Fatal(failures)
	}
}

// 反例必须精确匹配，并且只能和独立的成功请求一起通过。
func TestExplicitRejectionRequiresPositiveCoverageAndExactReason(t *testing.T) {
	op := &operation{Method: "POST", Path: apiPrefix + "/example"}
	want := &failureExpectation{Status: 400, Code: 20002, Reason: "example.invalid"}
	rejected := callResult{Op: op.key(), Status: 400, Code: 20002, Reason: "example.invalid", WantError: want}
	success := callResult{Op: op.key(), Variant: variantRequired, Status: 200, OK: true}
	validate := func(calls ...callResult) bool {
		return len((&sweep{results: calls}).report([]*operation{op}).unexpected()) == 0
	}
	if validate(rejected) || !validate(rejected, success) {
		t.Fatal("a rejection must not count as a success")
	}
	for _, change := range []func(*callResult){
		func(r *callResult) { r.Status = 403 }, func(r *callResult) { r.Code++ }, func(r *callResult) { r.Reason = "example.expired" }, func(r *callResult) { r.OK = true; r.Status = 200 },
	} {
		bad := rejected
		change(&bad)
		if validate(bad, success) {
			t.Fatal("wrong rejection accepted")
		}
	}
}

func TestOnlySourceWritersAreSkipped(t *testing.T) {
	ops, err := loadOperations()
	if err != nil {
		t.Fatal(err)
	}
	skipped := map[string]bool{}
	for _, op := range ops {
		if reason := notCalled[op.key()]; reason != "" {
			skipped[op.key()] = true
		}
	}
	if len(skipped) != 2 || len(notCalled) != 2 || !skipped["POST /admin/platform/gen/execute"] || !skipped["POST /admin/platform/gen/create-table"] {
		t.Fatalf("unexpected skipped routes %v", skipped)
	}
}
