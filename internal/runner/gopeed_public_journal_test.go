package runner

// TEST_CASES: GPD-T-036
import (
	"encoding/json"
	"errors"
	"reflect"
	"strings"
	"testing"
)

type publicJournalObject struct {
	Device uint64 `json:"device"`
	Inode  uint64 `json:"inode"`
}

// A first shared-purpose ensure must append its authority to the same existing
// journal. That authorized append is not a rewrite of personal ownership.
// Preserve every previous field and admit exactly the observed shared object.
func verifyPublicJournalAppend(before, after []byte, authority string, writers uint32, root, purpose publicJournalObject) error {
	var a, b map[string]json.RawMessage
	invalid := errors.New("public preparation changed prior ownership or unexpected shared object")
	if json.Unmarshal(before, &a) != nil || json.Unmarshal(after, &b) != nil || root.Inode == 0 || purpose.Inode == 0 || authority == "" || writers == 0 {
		return invalid
	}
	var prior map[string]json.RawMessage
	if value := a["shares"]; len(value) != 0 && (json.Unmarshal(value, &prior) != nil || len(prior) != 0) {
		return invalid
	}
	var shares map[string]struct {
		Authority, WritersSID, AdministratorsSID string
		DomainUsers, Writers, Administrators     uint32
		Root                                     publicJournalObject
		Purposes                                 map[string]publicJournalObject
		Pending                                  map[string]json.RawMessage
	}
	if json.Unmarshal(b["shares"], &shares) != nil || len(shares) != 1 {
		return invalid
	}
	share, ok := shares["CollectiveDownloads"]
	if !ok || share.Authority != authority || share.Writers != writers || share.Root != root ||
		len(share.Purposes) != 1 || share.Purposes["Downloads"] != purpose || share.Pending == nil || len(share.Pending) != 0 ||
		!strings.HasPrefix(share.WritersSID, authority+"-") || !strings.HasPrefix(share.AdministratorsSID, authority+"-") ||
		share.WritersSID == share.AdministratorsSID || share.DomainUsers == 0 || share.Administrators == 0 ||
		share.DomainUsers == writers || share.Administrators == writers || share.Administrators == share.DomainUsers {
		return invalid
	}
	delete(a, "shares")
	delete(b, "shares")
	if len(a) != 2 || string(a["version"]) != "1" || len(a["homes"]) == 0 || !reflect.DeepEqual(a, b) {
		return invalid
	}
	return nil
}

func TestPublicJournalAppendPreservesAllPriorHomeClaims(t *testing.T) {
	before := []byte(`{"version":1,"homes":{"person":{"claim":{"inode":17}}}}`)
	authority := "S-1-5-21-1-2-3"
	root, purpose := publicJournalObject{1, 21}, publicJournalObject{1, 22}
	after := map[string]any{"version": 1, "homes": map[string]any{"person": map[string]any{"claim": map[string]any{"inode": 17}}},
		"shares": map[string]any{"CollectiveDownloads": map[string]any{
			"Authority": authority, "WritersSID": authority + "-2000", "AdministratorsSID": authority + "-2001",
			"DomainUsers": 10513, "Writers": 12000, "Administrators": 12001, "Root": root, "Purposes": map[string]any{"Downloads": purpose}, "Pending": map[string]any{},
		}}}
	encoded, _ := json.Marshal(after)
	if err := verifyPublicJournalAppend(before, encoded, authority, 12000, root, purpose); err != nil {
		t.Fatal("authorized append refused", err)
	}
	for _, kind := range []string{"home", "extra-top", "extra-share", "authority", "root", "purpose", "pending", "writer"} {
		t.Run(kind, func(t *testing.T) {
			var changed map[string]any
			_ = json.Unmarshal(encoded, &changed)
			shares := changed["shares"].(map[string]any)
			s := shares["CollectiveDownloads"].(map[string]any)
			switch kind {
			case "home":
				changed["homes"] = map[string]any{}
			case "extra-top":
				changed["other"] = true
			case "extra-share":
				shares["Other"] = s
			case "authority":
				s["Authority"] = "other"
			case "root":
				s["Root"] = publicJournalObject{1, 23}
			case "purpose":
				s["Purposes"] = map[string]any{"Downloads": publicJournalObject{1, 24}}
			case "pending":
				s["Pending"] = map[string]any{"Downloads": true}
			case "writer":
				s["Writers"] = 12002
			}
			body, _ := json.Marshal(changed)
			if verifyPublicJournalAppend(before, body, authority, 12000, root, purpose) == nil {
				t.Fatal("corrupted ownership transition accepted")
			}
		})
	}
}
