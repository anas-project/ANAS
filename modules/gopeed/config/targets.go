package config

import "strings"

// These are container-side purpose labels, never administrator/browser supplied
// host paths. Provider authorization and the kernel mount further restrict them.
const PersonalDownloadTarget = "/downloads"
const SharedDownloadTarget = "/shared-downloads"

// MaxDownloadSubdirectoryDepth bounds the folders a user may choose below a
// writable target. The pinned engine checks its whitelist with filepath.Match,
// whose "*" never crosses "/", so every allowed depth needs its own pattern.
const MaxDownloadSubdirectoryDepth = 8

type DownloadTarget struct {
	Scope  string `json:"scope"`
	Path   string `json:"path"`
	Access string `json:"access"`
}

func (u User) DownloadTargets() []DownloadTarget {
	targets := []DownloadTarget{{Scope: "personal", Path: PersonalDownloadTarget, Access: "read_write"}}
	if u.SharedDownloads == "read_only" || u.SharedDownloads == "read_write" {
		targets = append(targets, DownloadTarget{Scope: "shared", Path: SharedDownloadTarget, Access: u.SharedDownloads})
	}
	return targets
}

// Contains reports whether a clean absolute container path is the target or
// a folder at most MaxDownloadSubdirectoryDepth levels below it. Callers must
// reject unclean paths first; this is not a filesystem or symlink check.
func (t DownloadTarget) Contains(selected string) bool {
	if selected == t.Path {
		return true
	}
	rest, ok := strings.CutPrefix(selected, t.Path+"/")
	return ok && rest != "" && strings.Count(rest, "/") < MaxDownloadSubdirectoryDepth
}

// EngineWhitelist renders the native whiteDownloadDirs patterns. Writable
// targets also accept the bounded subfolder depths that Contains allows.
func EngineWhitelist(targets []DownloadTarget) []string {
	patterns := []string{}
	for _, target := range targets {
		patterns = append(patterns, target.Path)
		if target.Access != "read_write" {
			continue
		}
		pattern := target.Path
		for range MaxDownloadSubdirectoryDepth {
			pattern += "/*"
			patterns = append(patterns, pattern)
		}
	}
	return patterns
}

func (c Config) DownloadTargets(anchor string) []DownloadTarget {
	for _, user := range c.Users {
		if user.Anchor == anchor && user.Enabled {
			return user.DownloadTargets()
		}
	}
	return nil
}
