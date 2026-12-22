package main

import (
	"encoding/json"
	"sort"

	"github.com/anas-project/ANAS/internal/deployment"
	"github.com/anas-project/ANAS/modules/gopeed/config"
)

const gopeedImage = "anas-gopeed:0.1.0-r2"

func engineProfile(c config.Config, u config.User) deployment.InstanceOverride {
	p := u.Overrides.Apply(c.DefaultUserPolicy)
	targets := u.DownloadTargets()
	raw, _ := json.Marshal(map[string]any{"storageDir": "/state", "whiteDownloadDirs": config.EngineWhitelist(targets), "downloadConfig": map[string]any{"maxRunning": p.MaxRunningTasks, "downloadDir": config.PersonalDownloadTarget}})
	profile := deployment.InstanceOverride{Anchor: u.Anchor, Disabled: !u.Enabled, ConfigJSON: string(raw), MemoryBytes: p.MemoryLimitBytes, CPUMillis: p.CPULimitMillicores, PidsLimit: p.PidsLimit, QuotaBytes: p.StorageQuotaBytes}
	for _, t := range targets {
		profile.Files = append(profile.Files, deployment.UserInstanceFile{Scope: t.Scope, Purpose: "downloads", Access: t.Access, Target: t.Path})
	}
	return profile
}

func engineTemplate(c config.Config, registry string) (*deployment.UserInstanceTemplate, error) {
	if registry == "" {
		registry = "ghcr.io/anas-project"
	}
	p := engineProfile(c, config.User{})
	u := &deployment.UserInstanceTemplate{
		Controller: "gateway", Service: "engine", Image: registry + "/" + gopeedImage, StateTarget: "/state", Socket: "/run/gopeed/api.sock", HealthPath: "/api/v1/info", Auth: "token",
		DefaultPolicy: "background", Policies: []string{"background", "always"}, MemoryBytes: p.MemoryBytes, CPUMillis: p.CPUMillis, MaxUsers: int(c.MaxUsers), MaxRunningUsers: int(c.MaxRunningUsers), RevokeSeconds: int(c.RevocationMaxSeconds), Files: p.Files,
		Guard: &deployment.UserInstanceGuard{PreparationService: "file_prepare", FileTarget: config.PersonalDownloadTarget, MinFreeBytes: c.MinFreeBytes, PidsLimit: p.PidsLimit, QuotaBytes: p.QuotaBytes, ConfigJSON: p.ConfigJSON, TokenField: "apiToken"},
	}
	for _, user := range c.Users {
		u.Overrides = append(u.Overrides, engineProfile(c, user))
	}
	sort.Slice(u.Overrides, func(i, j int) bool { return u.Overrides[i].Anchor < u.Overrides[j].Anchor })
	return u, u.Validate()
}
