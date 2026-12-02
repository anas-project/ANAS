package runner

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/anas-project/ANAS/internal/fileaccess"
)

// TEST_CASES: FILEACCESS-T-030
func TestFileApplicationPreparationFailureIsBounded(t *testing.T) {
	const secret = "private-plan-credential-do-not-print"
	for _, test := range []struct {
		name, output, want string
		err                error
	}{
		{"success", "\n{\"prepared\":true}\n", "", nil},
		{"deadline", secret, "deadline exceeded", fmt.Errorf(secret+": %w", context.DeadlineExceeded)},
		{"cancel", secret, "canceled", fmt.Errorf(secret+": %w", context.Canceled)},
		{"execution", secret, "execution failed", errors.New(secret)},
		{"bad-ack", secret, "acknowledgement invalid", nil},
		{"false", `{"prepared":false}`, "acknowledgement invalid", nil},
		{"extra", `{"prepared":true,"secret":"` + secret + `"}`, "acknowledgement invalid", nil},
		{"duplicate", `{"prepared":true}{"prepared":true}`, "acknowledgement invalid", nil},
	} {
		t.Run(test.name, func(t *testing.T) {
			err := fileApplicationPreparationResult([]byte(test.output), test.err)
			if test.want == "" {
				if err != nil {
					t.Fatal(err)
				}
				return
			}
			if err == nil || !strings.HasSuffix(err.Error(), test.want) || strings.Contains(err.Error(), secret) {
				t.Fatal("unsafe or inaccurate preparation diagnostic", err)
			}
		})
	}
}

func TestFileApplicationRecheckFailureIsBounded(t *testing.T) {
	const secret = "private-identity-do-not-print"
	expected := fileaccess.Result{}
	if err := fileApplicationAuthorizationRecheck(expected, expected, nil); err != nil {
		t.Fatal(err)
	}
	for _, mode := range []string{"observation", "request", "identity", "mapping", "directory", "metadata"} {
		actual := expected
		var cause error
		switch mode {
		case "observation":
			cause = errors.New(secret)
		case "request":
			actual.Context.DeploymentID = secret
		case "identity":
			actual.Identity.Anchor = secret
		case "mapping":
			actual.Mapping.UIDMap = secret
		case "directory":
			actual.Binding = &fileaccess.Binding{Source: secret}
		case "metadata":
			actual.Stage = secret
		}
		err := fileApplicationAuthorizationRecheck(expected, actual, cause)
		if err == nil || strings.Contains(err.Error(), secret) || !strings.Contains(err.Error(), mode) {
			t.Fatalf("unbounded or inaccurate %s recheck diagnostic: %v", mode, err)
		}
	}
}
