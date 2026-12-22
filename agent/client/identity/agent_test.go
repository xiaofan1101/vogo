package identity

import (
	"crypto/x509"
	"crypto/x509/pkix"
	"net/url"
	"strings"
	"testing"
)

func validAgent() Agent {
	return Agent{TenantID: "tenant-a", Environment: "default", MachineID: "machine-a", Type: "task", ID: "agent-a"}
}

func certificateWithPath(scheme, host, path string) *x509.Certificate {
	return &x509.Certificate{URIs: []*url.URL{{Scheme: scheme, Host: host, Path: path}}}
}

func TestMatchesCertificateAcceptsOnlyTheFullIdentity(t *testing.T) {
	const path = "/tenant/tenant-a/environment/default/machine/machine-a/agent/task/agent-a"
	certificate := certificateWithPath("spiffe", "vogo", path)
	if !validAgent().MatchesCertificate(certificate) {
		t.Fatal("the Agent's own certificate was rejected")
	}
	for name, mutate := range map[string]func(*Agent){
		"tenant":      func(a *Agent) { a.TenantID = "tenant-b" },
		"environment": func(a *Agent) { a.Environment = "production" },
		"machine":     func(a *Agent) { a.MachineID = "machine-b" },
		"type":        func(a *Agent) { a.Type = "collector" },
		"id":          func(a *Agent) { a.ID = "agent-b" },
	} {
		t.Run(name, func(t *testing.T) {
			other := validAgent()
			mutate(&other)
			if other.MatchesCertificate(certificate) {
				t.Fatalf("a certificate for another %s was accepted", name)
			}
		})
	}
	for _, rejected := range []*x509.Certificate{
		nil,
		{Subject: pkix.Name{CommonName: "agent-a"}},
		{URIs: []*url.URL{nil}},
		certificateWithPath("spiffe", "vogo", "/agent/agent-a"),
		certificateWithPath("spiffe", "vogo", "/tenant/tenant-a/agent/task/agent-a"),
		certificateWithPath("spiffe", "vogo", path+"/extra"),
		certificateWithPath("spiffe", "vogo", path+"-prefix"),
		certificateWithPath("spiffe", "attacker", path),
		certificateWithPath("https", "vogo", path),
	} {
		if validAgent().MatchesCertificate(rejected) {
			t.Fatalf("a malformed or partial SPIFFE identity was accepted: %#v", rejected)
		}
	}
}

func TestValidateRejectsIncompleteIdentity(t *testing.T) {
	if err := validAgent().Validate(); err != nil {
		t.Fatal(err)
	}
	for name, mutate := range map[string]func(*Agent){
		"empty tenant":       func(a *Agent) { a.TenantID = " " },
		"empty environment":  func(a *Agent) { a.Environment = "" },
		"invalid machine ID": func(a *Agent) { a.MachineID = "machine one" },
		"empty type":         func(a *Agent) { a.Type = "" },
		"type with slash":    func(a *Agent) { a.Type = "task/other" },
		"overlong agent ID":  func(a *Agent) { a.ID = strings.Repeat("a", 129) },
	} {
		t.Run(name, func(t *testing.T) {
			agent := validAgent()
			mutate(&agent)
			if err := agent.Validate(); err == nil {
				t.Fatal("an incomplete identity was accepted")
			}
		})
	}
}
