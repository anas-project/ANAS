package fileaccess

import (
	"context"
	"errors"
	"io"
	"os/exec"
	"path"
	"reflect"
	"strings"
	"time"

	"github.com/anas-project/ANAS/internal/actionabi"
)

// Read only a fixed subset through the installed Samba parser, not a second
// smb.conf parser. The interpreter/library already belongs to the member image.
// Neither executable, config path, code nor parameter names come from requests.
const sharedSMBQuery = `import json, sys
from samba.param import LoadParm
p = LoadParm()
p.load('/etc/samba/smb.conf')
n = sys.argv[1]
if n not in p.services():
    raise SystemExit(2)
def get(k):
    return p.get(k, n)
print(json.dumps({
 'path': get('path'), 'read_only': get('read only'),
 'guest_ok': get('guest ok'), 'guest_only': get('guest only'),
 'valid_users': get('valid users') or [], 'write_list': get('write list') or [],
 'read_list': get('read list') or [], 'invalid_users': get('invalid users') or [],
 'admin_users': get('admin users') or [],
 'force_user': get('force user') or '', 'force_group': get('force group') or '',
 'vfs': get('vfs objects') or [], 'guest_account': p.get('guest account'),
 'ignore_system_acls': str(get('acl_xattr:ignore system acls') or 'no').lower()
}))
`

type sharedSMBProfile struct {
	Path             string   `json:"path"`
	ReadOnly         bool     `json:"read_only"`
	GuestOK          bool     `json:"guest_ok"`
	GuestOnly        bool     `json:"guest_only"`
	ValidUsers       []string `json:"valid_users"`
	WriteList        []string `json:"write_list"`
	ReadList         []string `json:"read_list"`
	InvalidUsers     []string `json:"invalid_users"`
	AdminUsers       []string `json:"admin_users"`
	ForceUser        string   `json:"force_user"`
	ForceGroup       string   `json:"force_group"`
	VFS              []string `json:"vfs"`
	GuestAccount     string   `json:"guest_account"`
	IgnoreSystemACLs string   `json:"ignore_system_acls"`
}

func (p sharedSMBProfile) validate(settings SharedSettings, workgroup string) error {
	invalid := errors.New("installed Samba share differs from the supported policy")
	if settings.validate() != nil || p.Path != path.Join("/userdata", settings.Directory) ||
		!p.ReadOnly || p.GuestOK != (settings.Guest == "Yes") || p.GuestOnly ||
		p.ForceUser != "" || p.ForceGroup != "" || p.GuestAccount != "nobody" ||
		len(p.ReadList) != 0 || len(p.InvalidUsers) != 0 ||
		(p.IgnoreSystemACLs != "no" && p.IgnoreSystemACLs != "false" && p.IgnoreSystemACLs != "0") {
		return invalid
	}
	// Samba's parsed list removes quoting. Accept its actual qualified or
	// default-domain spelling, but no extra users/groups or duplicate aliases.
	match := func(actual, expected []string) bool {
		if len(actual) != len(expected) {
			return false
		}
		seen := map[int]bool{}
		for _, v := range actual {
			found := -1
			for i, w := range expected {
				if strings.EqualFold(v, w) || strings.HasPrefix(w, "@") && matchesWinbindName(strings.TrimPrefix(v, "@"), workgroup, strings.TrimPrefix(w, "@")) && strings.HasPrefix(v, "@") {
					found = i
					break
				}
			}
			if found < 0 || seen[found] {
				return false
			}
			seen[found] = true
		}
		return true
	}
	writers := []string{"@" + settings.Writers, "@" + settings.Administrators}
	if settings.Mode == "all_rw" {
		writers = append(writers, "@Domain Users")
	}
	if !match(p.ValidUsers, []string{"nobody", "@Domain Users", "@" + settings.Writers, "@" + settings.Administrators}) ||
		!match(p.WriteList, writers) || !match(p.AdminUsers, []string{"@" + settings.Administrators}) {
		return invalid
	}
	seen := map[string]bool{}
	for _, v := range p.VFS {
		if (v != "acl_xattr" && v != "recycle") || seen[v] {
			return invalid
		}
		seen[v] = true
	}
	if !seen["acl_xattr"] {
		return invalid
	}
	return nil
}

func readSharedSMB(ctx context.Context, settings SharedSettings, workgroup string) (sharedSMBProfile, error) {
	if settings.validate() != nil {
		return sharedSMBProfile{}, errors.New("invalid shared settings")
	}
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "/usr/bin/python3", "-c", sharedSMBQuery, settings.Directory)
	cmd.Env = []string{"LC_ALL=C.UTF-8", "LANG=C.UTF-8", "PATH=/usr/sbin:/usr/bin:/sbin:/bin"}
	cmd.Stderr = io.Discard
	cmd.WaitDelay = time.Second
	var output boundedOutput
	cmd.Stdout = &output
	if err := cmd.Run(); err != nil || output.exceeded {
		return sharedSMBProfile{}, errors.New("installed Samba policy observation failed")
	}
	var observed sharedSMBProfile
	if actionabi.DecodeTypedObject([]byte(output.String()), &observed) != nil {
		return sharedSMBProfile{}, errors.New("installed Samba policy observation is invalid")
	}
	return observed, observed.validate(settings, workgroup)
}

func sameSharedSMB(a, b sharedSMBProfile) bool { return reflect.DeepEqual(a, b) }
