package main

import "testing"

// 会改数据的几步必须在副本上跑，否则性能库跑完就坏了；写错或没写步骤名时也按会改数据处理。
func TestOnlyStepsThatKeepDataRunOnTheBigDatabase(t *testing.T) {
	cases := map[string]bool{
		"":                   true,
		"mixed":              false,
		"mixed,isolation":    false,
		"mixed,retention":    true,
		"export":             true,
		"maintenance,tenant": true,
		"isolation,misspelt": true,
		"mixed, isolation":   true,
	}
	for only, want := range cases {
		if got := changesData(only); got != want {
			t.Errorf("changesData(%q) = %v, want %v", only, got, want)
		}
	}
}
