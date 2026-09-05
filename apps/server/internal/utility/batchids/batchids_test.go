package batchids

import "testing"

func TestNormalizeInt64(t *testing.T) {
	got, err := NormalizeInt64([]int64{3, 1, 3, 2})
	if err != nil {
		t.Fatalf("NormalizeInt64 returned error: %v", err)
	}
	want := []int64{1, 2, 3}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("NormalizeInt64() = %v, want %v", got, want)
		}
	}
	if _, err = NormalizeInt64(nil); err == nil {
		t.Fatal("empty batch must be rejected")
	}
	if _, err = NormalizeInt64([]int64{0}); err == nil {
		t.Fatal("non-positive IDs must be rejected")
	}
	tooMany := make([]int64, MaxSize+1)
	for i := range tooMany {
		tooMany[i] = int64(i + 1)
	}
	if _, err = NormalizeInt64(tooMany); err == nil {
		t.Fatal("oversized batch must be rejected")
	}
}

func TestNormalizeStrings(t *testing.T) {
	got, err := NormalizeStrings([]string{" b ", "a", "b"})
	if err != nil {
		t.Fatalf("NormalizeStrings returned error: %v", err)
	}
	want := []string{"a", "b"}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("NormalizeStrings() = %v, want %v", got, want)
		}
	}
	if _, err = NormalizeStrings([]string{""}); err == nil {
		t.Fatal("blank IDs must be rejected")
	}
}
