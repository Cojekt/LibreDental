package domain

import "context"

// ClaimSubmissionResult represents the response from an external clearinghouse.
type ClaimSubmissionResult struct {
	ExternalClaimID string      `json:"external_claim_id"`
	Status          ClaimStatus `json:"status"`
	Messages        []string    `json:"messages"`
	// RawResponse is the clearinghouse's response body, returned to the caller but not
	// persisted. The audit entry records the provider, status, PCN and ExternalClaimID.
	RawResponse []byte `json:"raw_response"`
}

// ClaimSubmission bundles everything a clearinghouse needs to build an electronic claim.
// The claim alone is not enough: payers also require the patient's demographics, the
// billing practice's identifiers, and the rendering provider's identifiers.
type ClaimSubmission struct {
	Claim    *Claim
	Patient  *Patient
	Practice *PracticeConfig
	// RenderingProvider is the provider on the claim; nil when the claim has none.
	RenderingProvider *Provider
}

// ClaimProvider defines the contract for any external insurance integration.
type ClaimProvider interface {
	// Name returns the unique identifier for this provider (e.g., "stedi")
	Name() string

	// SupportedCountries returns the countries this provider can process claims for. Claims
	// from practices in other countries are refused before the provider is called.
	SupportedCountries() []CountryCode

	// SubmitClaim sends the claim to the external system
	// config holds this provider's credentials and settings as stored in the OS keychain, unredacted
	SubmitClaim(ctx context.Context, submission *ClaimSubmission, config map[string]string) (*ClaimSubmissionResult, error)
}
