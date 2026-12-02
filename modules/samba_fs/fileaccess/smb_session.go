package fileaccess

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"strings"
	"unicode/utf8"
)

// SMBSession is passed by the in-process Samba VFS adapter, not by an SMB
// pathname, a shell substitution, or a Consumer. SID and Unix IDs are taken
// from the authenticated connection's tokens. Account and Domain retain the
// original spelling, including punctuation which Samba's %U/%u may replace.
type SMBSession struct {
	UID, GID             uint32
	SID, Account, Domain string
}

const SMBSessionMaxBytes = 2048

// The private adapter protocol is bounded and length-prefixed, so neither
// quotes nor newlines can become shell syntax or delimiters. It is not a
// public file_access Resource API. C and Go encode integers little-endian.
func ParseSMBSession(body []byte) (SMBSession, error) {
	if len(body) < 28 || len(body) > SMBSessionMaxBytes || string(body[:8]) != "ANASSMB1" {
		return SMBSession{}, errors.New("invalid Samba session frame")
	}
	s := SMBSession{UID: binary.LittleEndian.Uint32(body[8:12]), GID: binary.LittleEndian.Uint32(body[12:16])}
	offset := 28
	for i, dst := range []*string{&s.SID, &s.Account, &s.Domain} {
		n := binary.LittleEndian.Uint32(body[16+i*4 : 20+i*4])
		if n == 0 || uint64(n) > uint64(len(body)-offset) {
			return SMBSession{}, errors.New("invalid Samba session length")
		}
		*dst = string(body[offset : offset+int(n)])
		offset += int(n)
		if !utf8.ValidString(*dst) || strings.ContainsRune(*dst, 0) {
			return SMBSession{}, errors.New("invalid Samba session text")
		}
	}
	if offset != len(body) || s.UID == 0 || s.GID == 0 || s.UID == ^uint32(0) || s.GID == ^uint32(0) || !canonicalAccount(s.Account) || !workgroupPattern.MatchString(s.Domain) {
		return SMBSession{}, errors.New("invalid Samba session identity")
	}
	return s, nil
}

func (p *PreparedProvider) EnsureSMBSession(ctx context.Context, workgroup string, session SMBSession) (DirectoryObservation, error) {
	if !workgroupPattern.MatchString(workgroup) || !strings.EqualFold(workgroup, session.Domain) || !canonicalAccount(session.Account) || session.UID == 0 || session.GID == 0 {
		return DirectoryObservation{}, errors.New("Samba session is outside the managed authority")
	}
	return p.ensureSMBHome(ctx, session.Account, func(candidate Candidate) error {
		id := candidate.Identity
		if session.SID != id.Principal || session.UID != id.UID || session.GID != id.GID {
			return errors.New("authenticated Samba token differs from current file identity")
		}
		return nil
	})
}

// EncodeSMBHome returns only the already inspected local Home object. The
// native adapter checks it again before installing the connection path.
func EncodeSMBHome(session SMBSession, observed DirectoryObservation) ([]byte, error) {
	if observed.Relative != "Home/"+session.Account || observed.Inode == 0 || !canonicalAccount(session.Account) {
		return nil, errors.New("invalid Samba Home observation")
	}
	name := "/userdata/" + observed.Relative
	var out bytes.Buffer
	out.WriteString("ANASHM01")
	for _, value := range []any{session.UID, session.GID, observed.Device, observed.Inode, uint32(len(name))} {
		if err := binary.Write(&out, binary.LittleEndian, value); err != nil {
			return nil, err
		}
	}
	out.WriteString(name)
	return out.Bytes(), nil
}
