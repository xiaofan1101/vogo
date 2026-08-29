package bundle

import (
	"bytes"
	"errors"
	"testing"
)

func TestPackAndReadBootstrapConfiguration(t *testing.T) {
	base := []byte("prebuilt-agent-binary")
	want := BootstrapConfig{
		TenantID:        "tenant-a",
		Environment:     "production",
		EnrollmentToken: "vogo_enroll_once",
	}
	packed, err := Pack(base, want)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.HasPrefix(packed, base) {
		t.Fatal("packing changed the prebuilt Agent bytes")
	}
	got, baseLength, err := Read(bytes.NewReader(packed), int64(len(packed)))
	if err != nil {
		t.Fatal(err)
	}
	if got != want {
		t.Fatalf("bootstrap config=%+v want=%+v", got, want)
	}
	if baseLength != int64(len(base)) {
		t.Fatalf("base length=%d want=%d", baseLength, len(base))
	}
}

func TestPackReplacesAnExistingBundle(t *testing.T) {
	base := []byte("prebuilt-agent-binary")
	first, err := Pack(base, BootstrapConfig{TenantID: "tenant-a", Environment: "default"})
	if err != nil {
		t.Fatal(err)
	}
	second, err := Pack(first, BootstrapConfig{TenantID: "tenant-b", Environment: "staging"})
	if err != nil {
		t.Fatal(err)
	}
	got, baseLength, err := Read(bytes.NewReader(second), int64(len(second)))
	if err != nil {
		t.Fatal(err)
	}
	if got.TenantID != "tenant-b" || got.Environment != "staging" {
		t.Fatalf("replacement config=%+v", got)
	}
	if baseLength != int64(len(base)) {
		t.Fatalf("replacement retained an old bundle: base length=%d want=%d", baseLength, len(base))
	}
}

func TestReadRejectsMissingCorruptAndOversizedBundles(t *testing.T) {
	base := []byte("prebuilt-agent-binary")
	if _, _, err := Read(bytes.NewReader(base), int64(len(base))); !errors.Is(err, ErrBundleMissing) {
		t.Fatalf("missing bundle error=%v", err)
	}
	packed, err := Pack(base, BootstrapConfig{TenantID: "tenant-a", Environment: "default"})
	if err != nil {
		t.Fatal(err)
	}
	packed[len(base)] ^= 0xff
	if _, _, err = Read(bytes.NewReader(packed), int64(len(packed))); !errors.Is(err, ErrBundleCorrupt) {
		t.Fatalf("corrupt bundle error=%v", err)
	}
	oversized := BootstrapConfig{
		TenantID:        "tenant-a",
		Environment:     "default",
		EnrollmentToken: string(bytes.Repeat([]byte{'x'}, MaxEnrollmentTokenBytes+1)),
	}
	if _, err = Pack(base, oversized); err == nil {
		t.Fatal("oversized enrollment token was accepted")
	}
	trailingPayload := []byte(`{"tenantId":"tenant-a","environment":"default"}{}`)
	trailing := append(append(append([]byte{}, base...), trailingPayload...), encodeFooter(trailingPayload)...)
	if _, _, err = Read(bytes.NewReader(trailing), int64(len(trailing))); !errors.Is(err, ErrBundleCorrupt) {
		t.Fatalf("trailing payload error=%v", err)
	}
}

func TestPackRejectsInvalidIdentityAndDoesNotRequireTicket(t *testing.T) {
	base := []byte("prebuilt-agent-binary")
	for _, input := range []BootstrapConfig{
		{Environment: "default"},
		{TenantID: "tenant-a"},
		{TenantID: "tenant-a", Environment: "contains space"},
	} {
		if _, err := Pack(base, input); err == nil {
			t.Fatalf("invalid config was accepted: %+v", input)
		}
	}
	packed, err := Pack(base, BootstrapConfig{TenantID: "tenant-a", Environment: "default"})
	if err != nil {
		t.Fatalf("ticketless pending bundle rejected: %v", err)
	}
	got, _, err := Read(bytes.NewReader(packed), int64(len(packed)))
	if err != nil {
		t.Fatal(err)
	}
	if got.EnrollmentToken != "" {
		t.Fatal("ticketless bundle unexpectedly contains an enrollment token")
	}
}
