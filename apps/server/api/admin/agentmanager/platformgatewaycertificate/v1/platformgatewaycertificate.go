package v1

type GatewayCertificateStatus struct {
	Configured            bool   `json:"configured"`
	Ready                 bool   `json:"ready"`
	Running               bool   `json:"running"`
	Address               string `json:"address,omitempty"`
	Source                string `json:"source"`
	Reason                string `json:"reason,omitempty"`
	Fingerprint           string `json:"fingerprint,omitempty"`
	RootFingerprint       string `json:"rootFingerprint,omitempty"`
	ChainCertificateCount int    `json:"chainCertificateCount,omitempty"`
	ChainVerified         bool   `json:"chainVerified"`
	TrustStatus           string `json:"trustStatus,omitempty"`
	TrustRequirement      string `json:"trustRequirement,omitempty"`
	Subject               string `json:"subject,omitempty"`
	NotBefore             string `json:"notBefore,omitempty"`
	NotAfter              string `json:"notAfter,omitempty"`
	UpdatedAt             string `json:"updatedAt,omitempty"`
}
