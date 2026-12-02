package fileaccess

import "testing"

// TEST_CASES: FILEACCESS-T-010
func TestHomeClaimRejectsIdentityReuseRenameAndObjectReplacement(t *testing.T) {
	id := identityFixture()
	candidate := Candidate{Identity: id, AccountName: "alice", HomeRelative: "Home/alice"}
	claim := HomeClaim{Anchor: id.Anchor, Authority: id.Authority, Principal: id.Principal,
		UID: id.UID, GID: id.GID, Relative: candidate.HomeRelative, Device: 8, Inode: 123}
	if err := CheckHomeClaim(candidate, claim, 8, 123); err != nil {
		t.Fatal(err)
	}
	tests := map[string]func(*Candidate, *HomeClaim, *uint64, *uint64){
		"renamed": func(c *Candidate, _ *HomeClaim, _, _ *uint64) { c.AccountName = "bob"; c.HomeRelative = "Home/bob" },
		"reused name": func(c *Candidate, _ *HomeClaim, _, _ *uint64) {
			c.Identity.Anchor = "22222222-2222-4222-8222-222222222222"
		},
		"changed SID": func(c *Candidate, _ *HomeClaim, _, _ *uint64) { c.Identity.Principal += "-99" },
		"changed domain": func(c *Candidate, _ *HomeClaim, _, _ *uint64) {
			c.Identity.Authority += "-99"
			c.Identity.Principal = c.Identity.Authority + "-1101"
		},
		"changed UID":    func(c *Candidate, _ *HomeClaim, _, _ *uint64) { c.Identity.UID++ },
		"changed GID":    func(c *Candidate, _ *HomeClaim, _, _ *uint64) { c.Identity.GID++ },
		"swapped inode":  func(_ *Candidate, _ *HomeClaim, _, inode *uint64) { *inode++ },
		"swapped device": func(_ *Candidate, _ *HomeClaim, device, _ *uint64) { *device++ },
		"no claim":       func(_ *Candidate, h *HomeClaim, _, _ *uint64) { *h = HomeClaim{} },
		"path escape": func(c *Candidate, _ *HomeClaim, _, _ *uint64) {
			c.AccountName = "../bob"
			c.HomeRelative = "Home/../bob"
		},
		"path separator": func(c *Candidate, _ *HomeClaim, _, _ *uint64) {
			c.AccountName = "alice\\evil"
			c.HomeRelative = "Home/alice\\evil"
		},
		"untrusted relative": func(c *Candidate, _ *HomeClaim, _, _ *uint64) { c.HomeRelative = "Home/other" },
	}
	for name, mutate := range tests {
		t.Run(name, func(t *testing.T) {
			c, h, device, inode := candidate, claim, uint64(8), uint64(123)
			mutate(&c, &h, &device, &inode)
			if err := CheckHomeClaim(c, h, device, inode); err == nil {
				t.Fatal("stale or mismatched home claim was accepted")
			}
		})
	}
}

// TEST_CASES: FILEACCESS-T-010
func TestHomeClaimAllowsObservedDeviceZeroButRequiresAnObject(t *testing.T) {
	id := identityFixture()
	candidate := Candidate{Identity: id, AccountName: "alice", HomeRelative: "Home/alice"}
	claim := HomeClaim{Anchor: id.Anchor, Authority: id.Authority, Principal: id.Principal,
		UID: id.UID, GID: id.GID, Relative: candidate.HomeRelative, Device: 0, Inode: 123}
	// st_dev is an observation, and zero is not a universal missing-value
	// sentinel. The durable store separately requires its JSON field to exist.
	if err := CheckHomeClaim(candidate, claim, 0, 123); err != nil {
		t.Fatal(err)
	}
	claim.Inode = 0
	if err := CheckHomeClaim(candidate, claim, 0, 0); err == nil {
		t.Fatal("missing object identity was accepted")
	}
}
