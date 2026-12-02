package fileaccess

import "testing"

// TEST_CASES: FILEACCESS-T-004
func TestSourceMustBeCanonicalDescendantOfTrustedRoot(t *testing.T) {
	root := "/srv/anas/userdata"
	if err := ValidateSourcePath(root+"/provider/alice/Downloads", root); err != nil {
		t.Fatal(err)
	}
	for _, source := range []string{
		root, root + "-other/alice", root + "/../secrets", root + "//alice",
		root + "/alice/", "/etc", "relative", root + "/" + "$" + "{USER}", root + "/a\\b",
		root + "/alice:/etc", root + "/alice\nother",
	} {
		if err := ValidateSourcePath(source, root); err == nil {
			t.Fatalf("accepted source %q", source)
		}
	}
	if err := ValidateSourcePath("/etc", "/"); err == nil {
		t.Fatal("host root accepted as a bounded userdata root")
	}
}
