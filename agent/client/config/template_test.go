package config

import (
	"bytes"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/x509"
	"encoding/json"
	"encoding/pem"
	"errors"
	"math/big"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

type sharedTemplate struct {
	Server ServerConfig `yaml:"server"`
}

func prepareSharedTemplate(base, serverCA []byte) ([]byte, []byte, error) {
	template := sharedTemplate{Server: DefaultServer()}
	return PrepareTemplate(base, serverCA, &template, func([]byte) bool { return template.Server.IsShareable() })
}

func testCertificate(t *testing.T, ca bool, expiry time.Time) []byte {
	t.Helper()
	pub, key, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	cert := &x509.Certificate{SerialNumber: big.NewInt(1), NotBefore: time.Now().Add(-time.Hour), NotAfter: expiry,
		BasicConstraintsValid: true, IsCA: ca, KeyUsage: x509.KeyUsageCertSign}
	der, err := x509.CreateCertificate(rand.Reader, cert, cert, pub, key)
	if err != nil {
		t.Fatal(err)
	}
	return pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der})
}

func TestPrepareTemplateRejectsAnythingButOneValidPublicRoot(t *testing.T) {
	ca := testCertificate(t, true, time.Now().Add(time.Hour))
	const base = "server:\n  url: wss://scheduler.example.test\n"
	const marker = "fixture-not-public"
	private := []byte("-----BEGIN PRIVATE KEY-----\n" + marker + "\n-----END PRIVATE KEY-----\n")
	if _, root, err := prepareSharedTemplate([]byte(base), ca); err != nil || !bytes.Equal(root, ca) {
		t.Fatalf("a valid root was rejected or changed: %v", err)
	}
	for _, bad := range [][]byte{private, append(private, ca...), append(bytes.Clone(ca), private...), append(bytes.Clone(ca), ca...),
		[]byte("not a certificate"), testCertificate(t, false, time.Now().Add(time.Hour)), testCertificate(t, true, time.Now().Add(-time.Minute))} {
		clean, root, err := prepareSharedTemplate([]byte(base), bad)
		if err == nil || strings.Contains(err.Error(), marker) || len(clean)+len(root) != 0 {
			t.Error("must reject non-root input without publishing any bytes")
		}
	}
}

func TestStageTemplateWritesOnlyTheSharedResourcesAndOverlay(t *testing.T) {
	directory := t.TempDir()
	base, ca, stage := filepath.Join(directory, "base.yaml"), filepath.Join(directory, "ca.crt"), filepath.Join(directory, "stage")
	for path, data := range map[string][]byte{
		base: []byte("server:\n  url: wss://scheduler.example.test\n"), ca: testCertificate(t, true, time.Now().Add(time.Hour)),
	} {
		if err := os.WriteFile(path, data, 0o600); err != nil {
			t.Fatal(err)
		}
	}

	if err := StageTemplate([]string{base, ca, stage}, prepareSharedTemplate); err != nil {
		t.Fatal(err)
	}

	for _, name := range []string{baseConfigResource, serverCAResource} {
		if data, err := os.ReadFile(filepath.Join(stage, name)); err != nil || len(data) == 0 {
			t.Fatalf("%s was not staged: %v", name, err)
		}
	}
	raw, err := os.ReadFile(filepath.Join(stage, "overlay.json"))
	if err != nil {
		t.Fatal(err)
	}
	var overlay struct{ Replace map[string]string }
	if err = json.Unmarshal(raw, &overlay); err != nil {
		t.Fatal(err)
	}
	if got := overlay.Replace[packedResourceFile]; got != filepath.Join(stage, "zz_build_pack_data.go") {
		t.Fatalf("overlay does not point into the staging directory: %q", got)
	}
}

func TestStageTemplateReportsFailuresWithoutInputPaths(t *testing.T) {
	missing := filepath.Join(t.TempDir(), "private-location")
	for name, arguments := range map[string][]string{"missing arguments": {missing}, "unreadable base": {missing, missing, missing}} {
		t.Run(name, func(t *testing.T) {
			err := StageTemplate(arguments, func([]byte, []byte) ([]byte, []byte, error) { return nil, nil, errors.New("unreachable") })
			if err == nil || strings.Contains(err.Error(), "private-location") {
				t.Fatalf("err=%v", err)
			}
		})
	}
}

func TestLabelsThatMayCarryCredentialsAreNotShareable(t *testing.T) {
	if !AreLabelsShareable(map[string]string{"region": "local"}) {
		t.Fatal("an ordinary label was rejected")
	}
	for _, labels := range []map[string]string{{"access_token": "x"}, {"Api-Key": "x"}, {"tenant.id": "x"}, {"region": "a\nb"}} {
		if AreLabelsShareable(labels) {
			t.Fatalf("%v was accepted", labels)
		}
	}
}
