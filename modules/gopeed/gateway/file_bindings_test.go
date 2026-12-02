package gateway

// TEST_CASES: GPD-T-034
import (
	"os"
	"strings"
	"testing"

	"github.com/anas-project/ANAS/internal/fileaccess"
	"github.com/anas-project/ANAS/modules/gopeed/config"
)

func TestPublicReceiptMatchesExactConfiguredPurposeSet(t *testing.T) {
	raw, err := os.ReadFile("../testdata/config.json")
	if err != nil {
		t.Fatal(err)
	}
	policy, err := config.Decode(raw)
	if err != nil {
		t.Fatal(err)
	}
	u := policy.Users["record_a"]
	u.SharedDownloads = "read_only"
	policy.Users["record_a"] = u
	instance := Instance{ID: "u-" + strings.Repeat("a", 32), Anchor: u.Anchor}
	c := Config{Policy: policy, DeploymentID: "dep-test", Instances: []Instance{instance}}
	makeSet := func() fileaccess.RuntimeSet {
		set := fileaccess.RuntimeSet{Schema: fileaccess.RuntimeSchema, DeploymentID: c.DeploymentID, Consumer: "gopeed", Service: "engine_" + strings.Repeat("a", 32), ControllerUID: 1000}
		for i, target := range u.DownloadTargets() {
			spec := fileaccess.Spec{Actor: u.Anchor, Scope: target.Scope, Purpose: "downloads", Access: target.Access, Service: set.Service, Target: target.Path, DeletionPolicy: "retain"}
			digest, _ := spec.Digest()
			request, _ := fileaccess.NewRequest(fileaccess.Context{DeploymentID: set.DeploymentID, Consumer: "gopeed", Provider: "samba_fs", ResourceID: "resource_" + target.Scope, BindingVersion: digest}, spec)
			result := fileaccess.Result{APIVersion: fileaccess.APIVersion, Stage: fileaccess.StagePrepared, SpecDigest: digest, Context: request.Context,
				Identity: fileaccess.Identity{Anchor: u.Anchor, Authority: "test-domain", Principal: "test-person", UID: 12000, GID: 12001, Groups: []uint32{12001}},
				Mapping:  fileaccess.MappingObservation{UIDMap: "0 0 4294967295", GIDMap: "0 0 4294967295"},
				Binding:  &fileaccess.Binding{Source: "/userdata/" + target.Scope + "/Downloads", ReadOnly: target.Access == "read_only", Device: 1, Inode: uint64(i + 10), ACLProfile: "posix_basic", ACLDigest: "sha256:" + strings.Repeat("b", 64)}}
			set.Bindings = append(set.Bindings, fileaccess.RuntimeBinding{Request: request, Result: result})
		}
		return set
	}
	good := makeSet()
	if err := c.VerifyFileBindings(instance, good, 1000); err != nil {
		t.Fatal("exact personal/shared binding refused", err, good.Validate())
	}
	for _, kind := range []string{"missing", "extra", "order", "actor", "writable", "foreign-target", "controller", "deployment"} {
		t.Run(kind, func(t *testing.T) {
			set := makeSet()
			switch kind {
			case "missing":
				set.Bindings = set.Bindings[:1]
			case "extra":
				set.Bindings = append(set.Bindings, set.Bindings[1])
			case "order":
				set.Bindings[0], set.Bindings[1] = set.Bindings[1], set.Bindings[0]
			case "actor":
				set.Bindings[1].Request.Spec.Actor = policy.Users["record_b"].Anchor
			case "writable":
				set.Bindings[1].Request.Spec.Access = "read_write"
				set.Bindings[1].Result.Binding.ReadOnly = false
			case "foreign-target":
				set.Bindings[1].Request.Spec.Target = "/state"
			case "controller":
				set.ControllerUID = 1001
			case "deployment":
				set.DeploymentID = "another-deployment"
			}
			for i := range set.Bindings {
				b := &set.Bindings[i]
				digest, _ := b.Request.Spec.Digest()
				b.Request.Context.BindingVersion = digest
				b.Result.Context, b.Result.SpecDigest = b.Request.Context, digest
			}
			if c.VerifyFileBindings(instance, set, 1000) == nil {
				t.Fatal("unapproved mount accepted")
			}
		})
	}
}
