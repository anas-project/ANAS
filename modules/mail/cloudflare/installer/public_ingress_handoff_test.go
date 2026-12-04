// TEST_CASES: MAILMOD-T-126
package installer

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"testing"

	"github.com/anas-project/ANAS/modules/mail/ingress"
)

func TestObservationPreflightReadsZoneAndScripts(t *testing.T) {
	account, zone, token := strings.Repeat("a", 32), strings.Repeat("1", 32), strings.Repeat("O", 40)
	zoneOK := `{"success":true,"result":{"id":"` + zone + `"}}`
	scriptsOK := `{"success":true,"result":[]}`
	for _, test := range []struct {
		name            string
		zone, scripts   string
		zoneStatus      int
		scriptsStatus   int
		want            error
		wantScriptsRead bool
	}{
		{"accessible", zoneOK, scriptsOK, 200, 200, nil, true},
		{"zone-denied", `{}`, scriptsOK, 403, 200, ErrObservationDenied, false},
		{"scripts-denied", zoneOK, `{}`, 200, 403, ErrObservationDenied, true},
		{"other-zone", `{"success":true,"result":{"id":"` + strings.Repeat("2", 32) + `"}}`, scriptsOK, 200, 200, ErrUnknown, false},
		{"null-scripts", zoneOK, `{"success":true,"result":null}`, 200, 200, ErrUnknown, true},
	} {
		t.Run(test.name, func(t *testing.T) {
			scriptsRead := false
			client := cloudFixture(t, func(r *http.Request) (*http.Response, error) {
				if r.Method != http.MethodGet || r.Header.Get("Authorization") != "Bearer "+token {
					t.Fatal("wrong observation preflight request")
				}
				switch r.URL.Path {
				case "/client/v4/zones/" + zone:
					return responseWith(test.zoneStatus, test.zone), nil
				case "/client/v4/accounts/" + account + "/workers/scripts":
					scriptsRead = true
					return responseWith(test.scriptsStatus, test.scripts), nil
				}
				t.Fatal("unexpected observation preflight path", r.URL.Path)
				return nil, nil
			})
			err := client.preflightObservation(context.Background(), account, zone, token, "")
			if test.want == nil && err != nil || test.want != nil && !errors.Is(err, test.want) || scriptsRead != test.wantScriptsRead {
				t.Fatal("wrong observation preflight result", err, scriptsRead)
			}
		})
	}
	// The write-capable deployment token must never become the stored observation token.
	client := cloudFixture(t, func(*http.Request) (*http.Response, error) {
		t.Fatal("deployment token used for observation")
		return nil, nil
	})
	if err := client.preflightObservation(context.Background(), account, zone, "synthetic-token-value", ""); !errors.Is(err, ErrJournal) {
		t.Fatal("deployment token accepted as observation token", err)
	}
}

func TestRuntimeHandoffRecordsPublicIngressAndObservation(t *testing.T) {
	j, cloud, req := handoffFixture(t)
	prepared, err := j.prepareRuntime(t.Context(), cloud, req)
	if err != nil {
		t.Fatal(err)
	}
	spec := prepared.Specification()
	want := ingress.PublicIngressSpec{AccountID: j.state.Spec.AccountID, WorkerID: j.state.WorkerID, Bucket: j.state.Spec.Bucket}
	if spec.PublicIngress == nil || *spec.PublicIngress != want || j.state.WorkerID == strings.Repeat("0", 32) {
		t.Fatalf("public ingress not recorded: %+v", spec.PublicIngress)
	}
	if cloud.observationReads != 1 {
		t.Fatal("observation token was not checked before provisioning")
	}
	var private bytes.Buffer
	if err = prepared.WriteCredentials(&private); err != nil {
		t.Fatal(err)
	}
	descriptions, err := json.Marshal([]ingress.SourceSpec{spec})
	if err != nil {
		t.Fatal(err)
	}
	// The stored form must load back as a source Mail can observe.
	sources, err := ingress.ParseSources(string(descriptions), private.String(), req.AllowedDomains)
	if err != nil || len(sources) != 1 || sources[0].Credentials.Observation != req.ObservationToken || sources[0].PublicIngress == nil {
		t.Fatal("stored source lost public ingress observation", err)
	}
	if _, err := ingress.NewPublicIngressObserver(sources[0], "https://mail.example.com"); err != nil {
		t.Fatal("stored source cannot be observed", err)
	}
	// The commit request rebuilds the source from the journal; it must carry
	// the same Worker ID, not the pre-provisioning placeholder.
	committed, err := j.preparedFromJournal(req)
	if err != nil || committed.Specification().PublicIngress == nil || *committed.Specification().PublicIngress != want {
		t.Fatal("committed source lost the Worker ID", err)
	}
	// A copy must not share the description with the prepared source.
	spec.PublicIngress.Bucket = "changed"
	if prepared.Specification().PublicIngress.Bucket != want.Bucket {
		t.Fatal("specification exposed shared public ingress")
	}
}

func TestObservationDenialCreatesNoResources(t *testing.T) {
	j, cloud, req := handoffFixture(t)
	cloud.observationErr = ErrObservationDenied
	if _, err := j.prepareRuntime(t.Context(), cloud, req); !errors.Is(err, ErrObservationDenied) {
		t.Fatal("observation denial accepted", err)
	}
	if j.state.Stage != "prepared" || cloud.workerCreates != 0 || cloud.bucketCreates != 0 || cloud.creates != 0 || cloud.writes != 0 {
		t.Fatal("observation denial created resources")
	}
	req.ObservationToken = ""
	cloud.observationErr = nil
	if _, err := j.prepareRuntime(t.Context(), cloud, req); !errors.Is(err, ErrJournal) {
		t.Fatal("source without observation token accepted", err)
	}
}
