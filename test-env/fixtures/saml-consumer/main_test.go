// TEST_CASES: LLNG-READY-T-010
package main

import (
	"bytes"
	"compress/flate"
	"encoding/base64"
	"encoding/json"
	"encoding/xml"
	"io"
	"os"
	"path/filepath"
	"testing"
)

// Verify the wire request, since an explicitly empty Format is rejected by
// native Lasso before any authentication or assertion signature verification.
func TestRequestUsesPersistentNameIDPolicy(t *testing.T) {
	metadata := filepath.Join(t.TempDir(), "metadata.xml")
	if err := os.WriteFile(metadata, []byte(`<EntityDescriptor xmlns="urn:oasis:names:tc:SAML:2.0:metadata" entityID="https://auth.test/saml/metadata"><IDPSSODescriptor protocolSupportEnumeration="urn:oasis:names:tc:SAML:2.0:protocol"><SingleSignOnService Binding="urn:oasis:names:tc:SAML:2.0:bindings:HTTP-Redirect" Location="https://auth.test/saml/singleSignOn"/></IDPSSODescriptor></EntityDescriptor>`), 0600); err != nil {
		t.Fatal(err)
	}
	output, err := os.CreateTemp(t.TempDir(), "request")
	if err != nil {
		t.Fatal(err)
	}
	defer output.Close()
	original := os.Stdout
	os.Stdout = output
	err = makeRequest([]string{"--metadata", metadata, "--entity-id", "urn:anas:test:sp", "--acs-url", "https://sp.test/acs", "--sso-url", "https://auth.test/saml/singleSignOn"})
	os.Stdout = original
	if err != nil {
		t.Fatal(err)
	}
	if _, err := output.Seek(0, 0); err != nil {
		t.Fatal(err)
	}
	var result requestOutput
	if err := json.NewDecoder(output).Decode(&result); err != nil {
		t.Fatal(err)
	}
	compressed, err := base64.StdEncoding.DecodeString(result.Request)
	if err != nil {
		t.Fatal(err)
	}
	reader := flate.NewReader(bytes.NewReader(compressed))
	defer reader.Close()
	raw, err := io.ReadAll(reader)
	if err != nil {
		t.Fatal(err)
	}
	var request struct {
		XMLName        xml.Name
		ID             string  `xml:"ID,attr"`
		ACSIndex       *string `xml:"AssertionConsumerServiceIndex,attr"`
		AttributeIndex *string `xml:"AttributeConsumingServiceIndex,attr"`
		ACS            string  `xml:"AssertionConsumerServiceURL,attr"`
		Policy         struct {
			Format string `xml:"Format,attr"`
		} `xml:"urn:oasis:names:tc:SAML:2.0:protocol NameIDPolicy"`
	}
	if err := xml.Unmarshal(raw, &request); err != nil {
		t.Fatal(err)
	}
	if request.XMLName.Space != "urn:oasis:names:tc:SAML:2.0:protocol" || request.XMLName.Local != "AuthnRequest" || request.ID != result.ID || request.Policy.Format != "urn:oasis:names:tc:SAML:2.0:nameid-format:persistent" || request.ACS != "https://sp.test/acs" || request.ACSIndex != nil || request.AttributeIndex != nil {
		t.Fatalf("invalid wire AuthnRequest: %s", raw)
	}
}
