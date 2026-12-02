// TEST_CASES: FILEACCESS-T-027
package fileaccess

import (
	"encoding/binary"
	"reflect"
	"strings"
	"testing"
)

func sessionFrame(s SMBSession) []byte {
	frame := make([]byte, 28)
	copy(frame, "ANASSMB1")
	binary.LittleEndian.PutUint32(frame[8:12], s.UID)
	binary.LittleEndian.PutUint32(frame[12:16], s.GID)
	for i, value := range []string{s.SID, s.Account, s.Domain} {
		binary.LittleEndian.PutUint32(frame[16+i*4:20+i*4], uint32(len(value)))
		frame = append(frame, []byte(value)...)
	}
	return frame
}

func TestSMBSessionFramePreservesNamesAndRejectsMalformedInput(t *testing.T) {
	for _, name := range []string{"alice", "jane doe", "o'brien", "o_brien", "中文"} {
		s := SMBSession{UID: 21101, GID: 20513, SID: preparationCandidate().Identity.Principal, Account: name, Domain: "EXAMPLE"}
		body := sessionFrame(s)
		got, err := ParseSMBSession(body)
		if err != nil || got != s {
			t.Fatal("session spelling changed", got, err)
		}
		for label, mutate := range map[string]func([]byte) []byte{
			"truncated":    func(b []byte) []byte { return b[:len(b)-1] },
			"trailing":     func(b []byte) []byte { return append(b, 0) },
			"wrong schema": func(b []byte) []byte { b[7] = '2'; return b },
			"root UID":     func(b []byte) []byte { clear(b[8:12]); return b },
			"root GID":     func(b []byte) []byte { clear(b[12:16]); return b },
			"huge length":  func(b []byte) []byte { binary.LittleEndian.PutUint32(b[16:20], ^uint32(0)); return b },
			"empty name":   func(b []byte) []byte { clear(b[20:24]); return b },
		} {
			t.Run(name+"/"+label, func(t *testing.T) {
				if _, err := ParseSMBSession(mutate(append([]byte{}, body...))); err == nil {
					t.Fatal("malformed frame accepted")
				}
			})
		}
	}
	for _, name := range []string{"../alice", "EXAMPLE+alice", "alice\x00x", "alice\n", "alice\xff", " alice", "alice."} {
		if _, err := ParseSMBSession(sessionFrame(SMBSession{UID: 1, GID: 1, SID: "S-1-5-21-1-2-3-1001", Account: name, Domain: "EXAMPLE"})); err == nil {
			t.Fatal("unsafe label accepted", name)
		}
	}
}

func TestSMBSessionChecksOriginalTokenBeforeDirectoryPreparation(t *testing.T) {
	for _, mode := range []string{"valid", "wrong SID", "wrong UID", "wrong GID", "foreign domain", "sanitized name", "changed after prepare"} {
		t.Run(mode, func(t *testing.T) {
			p, id, dirs, calls := preparationProvider(t)
			candidate := preparationCandidate()
			candidate.AccountName = "o'brien"
			candidate.HomeRelative = "Home/o'brien"
			id.values = []Candidate{candidate, candidate}
			dirs.observation.Relative = candidate.HomeRelative
			dirs.observation.Source = "/host/samba/" + candidate.HomeRelative
			s := SMBSession{UID: candidate.Identity.UID, GID: candidate.Identity.GID, SID: candidate.Identity.Principal, Account: candidate.AccountName, Domain: "EXAMPLE"}
			switch mode {
			case "wrong SID":
				s.SID = "S-1-5-21-11-22-33-1102"
			case "wrong UID":
				s.UID++
			case "wrong GID":
				s.GID++
			case "foreign domain":
				s.Domain = "OTHER"
			case "sanitized name":
				s.Account = "o_brien"
			case "changed after prepare":
				id.values[1].Identity.UID++
			}
			observed, err := p.EnsureSMBSession(t.Context(), "EXAMPLE", s)
			if mode == "valid" {
				if err != nil || observed != dirs.observation || !reflect.DeepEqual(*calls, []string{"account:o'brien", "ensure-home", "account:o'brien", "inspect-home"}) {
					t.Fatal("not the common Home implementation", err, *calls)
				}
				body, err := EncodeSMBHome(s, observed)
				if err != nil || string(body[:8]) != "ANASHM01" || binary.LittleEndian.Uint32(body[8:12]) != s.UID || binary.LittleEndian.Uint64(body[24:32]) != observed.Inode || string(body[36:]) != "/userdata/Home/o'brien" {
					t.Fatal("invalid native reply", err)
				}
				return
			}
			if err == nil || observed.Source != "" {
				t.Fatal("unverified session received a Home")
			}
			if mode != "changed after prepare" {
				for _, call := range *calls {
					if strings.Contains(call, "home") {
						t.Fatal("token failure reached the filesystem", *calls)
					}
				}
			}
		})
	}
}
