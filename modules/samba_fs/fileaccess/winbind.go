package fileaccess

import (
	"bytes"
	"context"
	"errors"
	"io"
	"os/exec"
	"slices"
	"strconv"
	"strings"
	"time"

	access "github.com/anas-project/ANAS/internal/fileaccess"
)

type wbinfoCommand func(context.Context, ...string) (string, error)

type winbindDirectory struct {
	workgroup string
	run       wbinfoCommand
}

func (w *winbindDirectory) lookup(ctx context.Context, person directoryIdentity) (access.Identity, error) {
	query := func(option, value string) (string, error) {
		if err := ctx.Err(); err != nil {
			return "", err
		}
		out, err := w.run(ctx, option+"="+value)
		if err != nil || len(out) > 65536 || strings.ContainsRune(out, '\x00') {
			return "", errors.New("file identity Winbind query failed")
		}
		return strings.TrimSpace(out), nil
	}
	domain, err := query("--domain-info", w.workgroup)
	if err != nil || !matchesDomainInfo(domain, w.workgroup, person.domainSID) {
		return access.Identity{}, errors.New("file identity Winbind authority does not match AD")
	}
	uidRaw, err := query("--sid-to-uid", person.accountSID)
	if err != nil {
		return access.Identity{}, err
	}
	uid, err := unixID(uidRaw)
	if err != nil {
		return access.Identity{}, err
	}
	sid, err := query("--uid-to-sid", uidRaw)
	if err != nil || sid != person.accountSID {
		return access.Identity{}, errors.New("file identity UID reverse mapping does not match AD")
	}
	gidRaw, err := query("--sid-to-gid", person.primarySID)
	if err != nil {
		return access.Identity{}, err
	}
	gid, err := unixID(gidRaw)
	if err != nil {
		return access.Identity{}, err
	}
	sid, err = query("--gid-to-sid", gidRaw)
	if err != nil || sid != person.primarySID {
		return access.Identity{}, errors.New("file identity primary GID reverse mapping does not match AD")
	}
	name := w.workgroup + "+" + person.accountName
	info, err := query("--user-info", name)
	if err != nil {
		return access.Identity{}, err
	}
	fields := strings.Split(info, ":")
	if len(fields) != 7 || !matchesWinbindName(fields[0], w.workgroup, person.accountName) {
		return access.Identity{}, errors.New("file identity Winbind user record is invalid")
	}
	infoUID, uidErr := unixID(fields[2])
	infoGID, gidErr := unixID(fields[3])
	if uidErr != nil || gidErr != nil || infoUID != uid || infoGID != gid {
		return access.Identity{}, errors.New("file identity Winbind user record does not match SID mappings")
	}
	rawGroups, err := query("--user-groups", name)
	if err != nil {
		return access.Identity{}, err
	}
	parts := strings.Fields(rawGroups)
	if len(parts) == 0 || len(parts) > maxGroups {
		return access.Identity{}, errors.New("file identity Winbind groups are incomplete")
	}
	allowedSIDs := map[string]bool{person.primarySID: true}
	for _, groupSID := range person.groupSIDs {
		allowedSIDs[groupSID] = true
	}
	groups := make([]uint32, 0, len(parts))
	seen := make(map[uint32]bool, len(parts))
	for _, groupRaw := range parts {
		group, err := unixID(groupRaw)
		if err != nil || seen[group] {
			return access.Identity{}, errors.New("file identity Winbind group is invalid or duplicated")
		}
		seen[group] = true
		groupSID, err := query("--gid-to-sid", groupRaw)
		if err != nil || (!allowedSIDs[groupSID] && groupSID != person.accountSID) {
			return access.Identity{}, errors.New("file identity Winbind group is not confirmed by AD")
		}
		mapped, err := query("--sid-to-gid", groupSID)
		if err != nil || mapped != groupRaw {
			return access.Identity{}, errors.New("file identity group round trip does not match")
		}
		// idmap_rid may expose the person's own SID in the Unix group list.
		// It is not an AD group membership and must not become a group grant.
		// Recognize only this exact already-verified principal, still require
		// its numeric round trip, and pass only AD-confirmed groups onward.
		if groupSID == person.accountSID {
			continue
		}
		groups = append(groups, group)
	}
	if !slices.Contains(groups, gid) {
		return access.Identity{}, errors.New("file identity Winbind groups omit the primary group")
	}
	slices.Sort(groups)
	return access.Identity{
		Anchor: person.anchor, Authority: person.domainSID, Principal: person.accountSID,
		UID: uid, GID: gid, Groups: groups,
	}, nil
}

func matchesDomainInfo(value, workgroup, sid string) bool {
	found := map[string]string{}
	for _, line := range strings.Split(value, "\n") {
		key, field, ok := strings.Cut(line, ":")
		if !ok {
			continue
		}
		key, field = strings.TrimSpace(key), strings.TrimSpace(field)
		if key != "Name" && key != "SID" && key != "Primary" && key != "Active Directory" {
			continue
		}
		if _, exists := found[key]; exists {
			return false
		}
		found[key] = field
	}
	return strings.EqualFold(found["Name"], workgroup) && found["SID"] == sid &&
		found["Primary"] == "Yes" && found["Active Directory"] == "Yes"
}

func matchesWinbindName(value, workgroup, account string) bool {
	return strings.EqualFold(value, account) ||
		strings.EqualFold(value, workgroup+"+"+account) ||
		strings.EqualFold(value, workgroup+"\\"+account)
}

func unixID(value string) (uint32, error) {
	parsed, err := strconv.ParseUint(value, 10, 32)
	if err != nil || parsed == 0 || parsed == 4294967295 || strconv.FormatUint(parsed, 10) != value {
		return 0, errors.New("file identity Unix ID is invalid")
	}
	return uint32(parsed), nil
}

type boundedOutput struct {
	buffer   bytes.Buffer
	exceeded bool
}

func (b *boundedOutput) Write(data []byte) (int, error) {
	if len(data) > 65536-b.buffer.Len() {
		b.exceeded = true
		return 0, errors.New("Winbind output exceeds the limit")
	}
	return b.buffer.Write(data)
}

func (b *boundedOutput) String() string { return b.buffer.String() }

func runWBInfo(ctx context.Context, args ...string) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	// Only the fixed option/value calls above reach this runner. No shell and
	// no caller-selected binary, config path, environment or operation.
	// Resolve the installed tool from the member image's PATH. The resource
	// request cannot change PATH; tests use an isolated executable fixture.
	cmd := exec.CommandContext(ctx, "wbinfo", args...)
	cmd.Env = []string{"LC_ALL=C", "LANG=C", "PATH=/usr/sbin:/usr/bin:/sbin:/bin"}
	cmd.Stderr = io.Discard
	cmd.WaitDelay = time.Second
	var output boundedOutput
	cmd.Stdout = &output
	if err := cmd.Run(); err != nil || output.exceeded {
		if err := ctx.Err(); err != nil {
			return "", err
		}
		return "", errors.New("file identity Winbind command failed")
	}
	return output.String(), nil
}
