package fileaccess

import "testing"

// TEST_CASES: FILEACCESS-T-015
func TestProviderRevocationAcknowledgesContextNotRuntimeWithdrawal(t *testing.T) {
	request := exampleRequest(t)
	ack, err := AcknowledgeProviderRevocation(request)
	if err != nil || ack.Stage != "provider_revoked" {
		t.Fatal("Provider acknowledgement", err)
	}
	if _, err := ParseProviderRevocation(encode(t, ack), request); err != nil {
		t.Fatal(err)
	}
	ack.Context.Consumer = "another_consumer"
	if _, err := ParseProviderRevocation(encode(t, ack), request); err == nil {
		t.Fatal("cross-consumer acknowledgement accepted")
	}
	ack, _ = AcknowledgeProviderRevocation(request)
	ack.Stage = "revoked"
	if _, err := ParseProviderRevocation(encode(t, ack), request); err == nil {
		t.Fatal("Provider claimed complete runtime withdrawal")
	}
}
