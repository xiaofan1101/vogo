package snowflake

import "testing"

func TestInitRejectsNodeIDOutOfRange(t *testing.T) {
	if err := Init(-1); err == nil {
		t.Fatal("negative node id should be rejected")
	}
	if err := Init(MaxNodeID + 1); err == nil {
		t.Fatal("node id above 1023 should be rejected")
	}
}

func TestGenIDUsesInitializedNode(t *testing.T) {
	if err := Init(7); err != nil {
		t.Fatal(err)
	}
	if NodeID() != 7 {
		t.Fatalf("node id = %d, want 7", NodeID())
	}
	first, second := GenID(), GenID()
	if first <= 0 || second <= first {
		t.Fatalf("ids should be positive and increasing: %d, %d", first, second)
	}
}
