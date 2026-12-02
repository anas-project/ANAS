package fileaccess

import "fmt"

// ProviderRevocation acknowledges only the Provider side. The POSIX Provider
// creates no separate login credential or per-Consumer file copy; Core owns
// actual process/mount withdrawal and may not report full revoke from this.
type ProviderRevocation struct {
	APIVersion string  `json:"api_version"`
	Context    Context `json:"context"`
	SpecDigest string  `json:"spec_digest"`
	Stage      string  `json:"stage"`
}

func AcknowledgeProviderRevocation(request Request) (ProviderRevocation, error) {
	if err := request.Validate(); err != nil {
		return ProviderRevocation{}, err
	}
	digest, err := request.Spec.Digest()
	if err != nil {
		return ProviderRevocation{}, err
	}
	return ProviderRevocation{APIVersion: APIVersion, Context: request.Context, SpecDigest: digest, Stage: "provider_revoked"}, nil
}

func ParseProviderRevocation(body []byte, request Request) (ProviderRevocation, error) {
	var result ProviderRevocation
	if err := decode(body, &result); err != nil {
		return ProviderRevocation{}, err
	}
	expected, err := AcknowledgeProviderRevocation(request)
	if err != nil || result != expected {
		return ProviderRevocation{}, fmt.Errorf("%w: Provider revocation context", ErrUnverified)
	}
	return result, nil
}
