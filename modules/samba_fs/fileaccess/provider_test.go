// TEST_CASES: FILEACCESS-T-013
package fileaccess

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"testing"

	access "github.com/anas-project/ANAS/internal/fileaccess"
)

func preparationCandidate() Candidate {
	return Candidate{
		Identity: access.Identity{
			Anchor: "11111111-1111-4111-8111-111111111111", Authority: "S-1-5-21-11-22-33",
			Principal: "S-1-5-21-11-22-33-1101", UID: 21101, GID: 20513, Groups: []uint32{20513},
		},
		Mapping:     access.MappingObservation{UIDMap: "0 0 4294967295", GIDMap: "0 0 4294967295"},
		AccountName: "alice", HomeRelative: "Home/alice",
	}
}

func preparationRequest(t *testing.T) access.Request {
	t.Helper()
	spec := access.Spec{Actor: preparationCandidate().Identity.Anchor, Scope: "personal", Purpose: "downloads",
		Access: "read_write", Service: "engine", Target: "/downloads", DeletionPolicy: "retain"}
	digest, _ := spec.Digest()
	request, err := access.NewRequest(access.Context{
		DeploymentID: "20261107T160000Z-preparation", Consumer: "sample_files", ResourceID: "downloads",
		Provider: "samba_fs", BindingVersion: digest,
	}, spec)
	if err != nil {
		t.Fatal(err)
	}
	return request
}

type preparationIdentity struct {
	values    []Candidate
	err       error
	calls     *[]string
	onResolve func(int)
	count     int
}

func (r *preparationIdentity) Resolve(ctx context.Context, anchor string) (Candidate, error) {
	*r.calls = append(*r.calls, "resolve:"+anchor)
	return r.next()
}

func (r *preparationIdentity) ResolveAccount(ctx context.Context, account string) (Candidate, error) {
	*r.calls = append(*r.calls, "account:"+account)
	return r.next()
}

func (r *preparationIdentity) next() (Candidate, error) {
	r.count++
	if r.onResolve != nil {
		r.onResolve(r.count)
	}
	if r.err != nil {
		return Candidate{}, r.err
	}
	index := r.count - 1
	if index >= len(r.values) {
		index = len(r.values) - 1
	}
	return r.values[index], nil
}

type preparationDirectories struct {
	observation  DirectoryObservation
	calls        *[]string
	fail         string
	afterInspect func(*DirectoryObservation)
}

func (d *preparationDirectories) operation(name string) (DirectoryObservation, error) {
	*d.calls = append(*d.calls, name)
	if d.fail == name {
		return DirectoryObservation{}, errors.New("private-directory-diagnostic")
	}
	result := d.observation
	if strings.HasPrefix(name, "inspect") && d.afterInspect != nil {
		d.afterInspect(&result)
	}
	return result, nil
}
func (d *preparationDirectories) EnsureHome(context.Context, Candidate) (DirectoryObservation, error) {
	return d.operation("ensure-home")
}
func (d *preparationDirectories) InspectHome(context.Context, Candidate) (DirectoryObservation, error) {
	return d.operation("inspect-home")
}
func (d *preparationDirectories) EnsurePersonal(_ context.Context, _ Candidate, purpose string) (DirectoryObservation, error) {
	return d.operation("ensure:" + purpose)
}
func (d *preparationDirectories) InspectPersonal(_ context.Context, _ Candidate, purpose string) (DirectoryObservation, error) {
	return d.operation("inspect:" + purpose)
}

func preparationProvider(t *testing.T) (*PreparedProvider, *preparationIdentity, *preparationDirectories, *[]string) {
	t.Helper()
	calls := &[]string{}
	identity := &preparationIdentity{values: []Candidate{preparationCandidate()}, calls: calls}
	directories := &preparationDirectories{calls: calls, observation: DirectoryObservation{
		Relative: "Home/alice/Downloads", Source: "/host/samba/Home/alice/Downloads", Device: 1, Inode: 42,
		ACLDigest: "sha256:" + strings.Repeat("a", 64),
	}}
	provider, err := NewPreparedProvider(identity, directories)
	if err != nil {
		t.Fatal(err)
	}
	return provider, identity, directories, calls
}

func TestPreparedProviderRevalidatesIdentityAndDirectoryBeforeResult(t *testing.T) {
	for _, operation := range []string{"ensure", "inspect"} {
		for _, mode := range []string{"read_only", "read_write"} {
			t.Run(operation+"/"+mode, func(t *testing.T) {
				provider, _, directories, calls := preparationProvider(t)
				request := preparationRequest(t)
				request.Spec.Access = mode
				request.Context.BindingVersion, _ = request.Spec.Digest()
				var result access.Result
				var err error
				if operation == "ensure" {
					result, err = provider.Ensure(context.Background(), request)
				} else {
					result, err = provider.Inspect(context.Background(), request)
				}
				if err != nil || result.Validate(request) != nil {
					t.Fatalf("result was rejected: %v", err)
				}
				if result.Stage != access.StagePrepared || result.Binding == nil || result.Binding.Source != directories.observation.Source || result.Binding.ReadOnly != (mode == "read_only") {
					t.Fatalf("wrong prepared result: %#v", result)
				}
				want := []string{"resolve:" + request.Spec.Actor, operation + ":downloads", "resolve:" + request.Spec.Actor, "inspect:downloads"}
				if !reflect.DeepEqual(*calls, want) {
					t.Fatalf("revalidation order: %v", *calls)
				}
			})
		}
	}
}

func TestPreparedProviderRejectsUnsafeRequestsBeforePreparation(t *testing.T) {
	for _, mode := range []string{"shared", "state", "wrong_actor", "namespace", "canceled"} {
		t.Run(mode, func(t *testing.T) {
			provider, identity, _, calls := preparationProvider(t)
			request := preparationRequest(t)
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			switch mode {
			case "shared":
				request.Spec.Scope = "shared"
			case "state":
				request.Spec.Purpose = "state"
			case "wrong_actor":
				identity.values[0].Identity.Anchor = "22222222-2222-4222-8222-222222222222"
			case "namespace":
				identity.values[0].Mapping.UIDMap = "0 100000 65536"
			case "canceled":
				cancel()
			}
			result, err := provider.Ensure(ctx, request)
			if err == nil || result.Binding != nil {
				t.Fatal("unverified request produced a binding")
			}
			for _, call := range *calls {
				if strings.HasPrefix(call, "ensure") || strings.HasPrefix(call, "inspect") {
					t.Fatalf("rejected request reached filesystem: %v", *calls)
				}
			}
		})
	}
}

func TestPreparedProviderRejectsChangesAndPreparationFailures(t *testing.T) {
	for _, mode := range []string{"uid", "groups", "name", "prepare_failure", "inspect_failure", "inode", "acl", "source", "canceled_after_prepare"} {
		t.Run(mode, func(t *testing.T) {
			provider, identity, directories, _ := preparationProvider(t)
			request := preparationRequest(t)
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			first, second := preparationCandidate(), preparationCandidate()
			identity.values = []Candidate{first, second}
			switch mode {
			case "uid":
				identity.values[1].Identity.UID++
			case "groups":
				identity.values[1].Identity.Groups = []uint32{20513, 22000}
			case "name":
				identity.values[1].AccountName = "alice-new"
				identity.values[1].HomeRelative = "Home/alice-new"
			case "prepare_failure":
				directories.fail = "ensure:downloads"
			case "inspect_failure":
				directories.fail = "inspect:downloads"
			case "inode":
				directories.afterInspect = func(o *DirectoryObservation) { o.Inode++ }
			case "acl":
				directories.afterInspect = func(o *DirectoryObservation) { o.ACLDigest = "sha256:" + strings.Repeat("b", 64) }
			case "source":
				directories.afterInspect = func(o *DirectoryObservation) { o.Source = "/other/Downloads" }
			case "canceled_after_prepare":
				identity.onResolve = func(n int) {
					if n == 2 {
						cancel()
					}
				}
			}
			result, err := provider.Ensure(ctx, request)
			if err == nil || result.Binding != nil {
				t.Fatalf("%s published a stale result", mode)
			}
		})
	}
}

func TestSMBAdapterUsesHomeOnlyAndRejectsIdentityChanges(t *testing.T) {
	provider, identity, directories, calls := preparationProvider(t)
	directories.observation.Relative = "Home/alice"
	directories.observation.Source = "/host/samba/Home/alice"
	observed, err := provider.ensureSMBHome(context.Background(), "alice", nil)
	if err != nil || observed != directories.observation {
		t.Fatalf("Home adapter failed: %v", err)
	}
	want := []string{"account:alice", "ensure-home", "account:alice", "inspect-home"}
	if !reflect.DeepEqual(*calls, want) {
		t.Fatalf("SMB prepared an application purpose: %v", *calls)
	}
	*calls = nil
	identity.count = 0
	identity.values = []Candidate{preparationCandidate(), preparationCandidate()}
	identity.values[1].Identity.Principal += "-1"
	if _, err := provider.ensureSMBHome(context.Background(), "alice", nil); err == nil {
		t.Fatal("SMB accepted changed stable identity")
	}
	identity.count = 0
	identity.values = []Candidate{preparationCandidate()}
	*calls = nil
	if _, err := provider.ensureSMBHome(context.Background(), "bob", nil); err == nil {
		t.Fatal("SMB accepted a different account label")
	}
	if !reflect.DeepEqual(*calls, []string{"account:bob"}) {
		t.Fatal("mismatched SMB label reached directories")
	}
}

func TestPreparedProviderRejectsInvalidDirectoryEvidence(t *testing.T) {
	for _, operation := range []string{"ensure", "inspect", "home"} {
		for _, mode := range []string{"empty", "wrong_purpose", "wrong_source", "noncanonical_source", "zero_inode", "invalid_digest", "uppercase_digest"} {
			t.Run(operation+"/"+mode, func(t *testing.T) {
				provider, _, directories, _ := preparationProvider(t)
				if operation == "home" {
					directories.observation.Relative = "Home/alice"
					directories.observation.Source = "/host/samba/Home/alice"
				}
				switch mode {
				case "empty":
					directories.observation = DirectoryObservation{}
				case "wrong_purpose":
					directories.observation.Relative = "Home/alice/Documents"
				case "wrong_source":
					directories.observation.Source = "/host/samba/Home/bob/Downloads"
				case "noncanonical_source":
					directories.observation.Source = "/host/../samba/" + directories.observation.Relative
				case "zero_inode":
					directories.observation.Inode = 0
				case "invalid_digest":
					directories.observation.ACLDigest = "sha256:" + strings.Repeat("z", 64)
				case "uppercase_digest":
					directories.observation.ACLDigest = "sha256:" + strings.Repeat("A", 64)
				}
				var err error
				switch operation {
				case "ensure":
					_, err = provider.Ensure(context.Background(), preparationRequest(t))
				case "inspect":
					_, err = provider.Inspect(context.Background(), preparationRequest(t))
				case "home":
					_, err = provider.ensureSMBHome(context.Background(), "alice", nil)
				}
				if err == nil {
					t.Fatal("invalid backend evidence was accepted")
				}
			})
		}
	}
}
