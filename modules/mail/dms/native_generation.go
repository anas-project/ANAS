package dms

import (
	"context"
	"encoding/json"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
)

type nativeFileIdentity struct {
	Path                  string `json:"path"`
	SHA256                string `json:"sha256"`
	Size                  int64  `json:"size"`
	Device, Inode         uint64
	ModifiedNS, ChangedNS int64
}

func nativeStaticConfiguration(ctx context.Context, run nativeCommand) (string, error) {
	raw, err := run(ctx, "/usr/sbin/postconf", "-P")
	if err != nil {
		return "", ErrNativeAdmission
	}
	overrides, err := nativeParameterMap(raw)
	if err != nil {
		return "", err
	}
	maps, err := nativeRoutingCheckFiles(ctx, run, overrides)
	if err != nil {
		return "", err
	}
	paths := append([]string{"/etc/postfix/main.cf", "/etc/postfix/master.cf"}, maps...)
	slices.Sort(paths)
	paths = slices.Compact(paths)
	files := make([]nativeFileIdentity, 0, len(paths))
	for _, path := range paths {
		bytes, identity, err := nativeProtectedFile(path, 1<<20)
		clear(bytes)
		if err != nil {
			return "", err
		}
		files = append(files, identity)
	}
	body, err := json.Marshal(files)
	if err != nil {
		return "", ErrNativeAdmission
	}
	return proofDigest(body), nil
}
func nativeAfterInstallation(process nativeProcessIdentity, seal nativeHookSeal) bool {
	tick, err := strconv.ParseUint(process.Birth, 10, 64)
	return err == nil && seal.BootTick > 0 && tick > seal.BootTick
}

// Master passes each service's overrides as argv, so a worker from an older
// service definition must not be attributed to the current postconf snapshot.
// Missing, duplicate or unsupported argv forms fail closed.
func nativeWorkerArguments(args []string) (string, map[string]string, error) {
	if len(args) == 0 || args[0] == "" {
		return "", nil, ErrNativeAdmission
	}
	name, kind := filepath.Base(args[0]), ""
	explicitName := false
	overrides := map[string]string{}
	for i := 1; i < len(args); i++ {
		flag := args[i]
		switch flag {
		case "-n", "-t", "-o":
			if i+1 == len(args) {
				return "", nil, ErrNativeAdmission
			}
			i++
			value := args[i]
			if flag == "-n" {
				if explicitName {
					return "", nil, ErrNativeAdmission
				}
				name = value
				explicitName = true
			} else if flag == "-t" {
				if kind != "" {
					return "", nil, ErrNativeAdmission
				}
				kind = value
			} else {
				key, value, ok := strings.Cut(value, "=")
				if !ok || key == "" {
					return "", nil, ErrNativeAdmission
				}
				if _, seen := overrides[key]; seen {
					return "", nil, ErrNativeAdmission
				}
				overrides[key] = value
			}
		case "-s":
			if i+1 == len(args) {
				return "", nil, ErrNativeAdmission
			}
			i++
			n, err := strconv.Atoi(args[i])
			if err != nil || n < 2 || n > 4096 {
				return "", nil, ErrNativeAdmission
			}
		case "-c", "-u", "-v", "-d", "-l", "-z":
		default:
			return "", nil, ErrNativeAdmission
		}
	}
	service := name + "/" + kind
	if !nativeServiceID.MatchString(service) {
		return "", nil, ErrNativeAdmission
	}
	return service, overrides, nil
}
func nativeWorkerOverrides(service string, actual, configured map[string]string) bool {
	want := map[string]string{}
	prefix := service + "/"
	for key, value := range configured {
		if strings.HasPrefix(key, prefix) {
			want[strings.TrimPrefix(key, prefix)] = value
		}
	}
	for key, value := range actual {
		expected, ok := want[key]
		if !ok && key == "stress" && (value == "" || value == "yes") {
			continue
		} // master_spawn's bounded per-worker load mode.
		if !ok || value != expected {
			return false
		}
	}
	for key := range want {
		if _, ok := actual[key]; !ok {
			return false
		}
	}
	return true
}
