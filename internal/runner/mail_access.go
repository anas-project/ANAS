package runner

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"gopkg.in/yaml.v3"
)

type mailAccessCredential struct {
	ApplicationID string `json:"application_id"`
	Secret        string `json:"application_secret"`
}

func generateMailAccessCredential() (string, error) {
	b := make([]byte, 48)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	b[6] = (b[6] & 15) | 64
	b[8] = (b[8] & 63) | 128
	id := fmt.Sprintf("%x-%x-%x-%x-%x", b[:4], b[4:6], b[6:8], b[8:10], b[10:16])
	raw, err := json.Marshal(mailAccessCredential{id, "mwa_" + hex.EncodeToString(b[16:])})
	return string(raw), err
}
func parseMailAccessCredential(value string) (mailAccessCredential, error) {
	var c mailAccessCredential
	if json.Unmarshal([]byte(value), &c) != nil || !regexp.MustCompile(`^[a-f0-9]{8}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{12}$`).MatchString(c.ApplicationID) || len(c.Secret) != 68 || !strings.HasPrefix(c.Secret, "mwa_") {
		return c, errors.New("invalid mail access installation credential")
	}
	if _, err := hex.DecodeString(c.Secret[4:]); err != nil {
		return c, errors.New("invalid mail access installation credential")
	}
	return c, nil
}
func mailAccessResourcePrefix(consumer, id string) string {
	return "ANAS_MAIL_ACCESS_RESOURCE__" + defaultEnvPrefix(consumer) + "__" + defaultEnvPrefix(id) + "__"
}
func mailAccessOrigin(raw string) bool {
	u, e := url.Parse(raw)
	return e == nil && u.Scheme == "https" && u.Hostname() != "" && u.User == nil && u.Path == "" && u.RawQuery == "" && !u.ForceQuery && u.Fragment == "" && !strings.ContainsAny(raw, "\x00\r\n")
}
func validateMailAccessSpec(spec map[string]any) error {
	for _, key := range []string{"webhook_path", "configuration_path"} {
		p := stringSpec(spec, key)
		u, e := url.Parse(p)
		if e != nil || !strings.HasPrefix(p, "/") || strings.HasPrefix(p, "//") || u.Host != "" || u.RawQuery != "" || u.ForceQuery || u.Fragment != "" || u.RawPath != "" || strings.ContainsAny(p, "\\\x00\r\n") {
			return fmt.Errorf("mail access %s must be a fixed absolute path", key)
		}
	}
	if stringSpec(spec, "display_name") == "" || stringSpec(spec, "event_version") != "anas.mail.event/v1" {
		return errors.New("mail access declaration requires display name and supported event version")
	}
	return nil
}

func (a *app) mailAccessModuleEnv(name string) (map[string]string, error) {
	if !a.useFrozenHooks {
		return a.env, nil
	}
	mod, ok := a.reg[name]
	if !ok {
		return nil, errors.New("mail access frozen module is unavailable")
	}
	dir := mod.SourceDir
	if dir == "" {
		dir = filepath.Join(a.artifactRoot, name)
	}
	env, err := parseEnvFile(filepath.Join(dir, ".env"))
	if err != nil {
		return nil, errors.New("mail access frozen module environment is unavailable")
	}
	return a.relocateDeploymentEnv(env), nil
}

func (a *app) mailAccessValues(r ResourceRequest) (map[string]string, error) {
	c, e := parseMailAccessCredential(r.Credential)
	if e != nil {
		return nil, e
	}
	env, err := a.mailAccessModuleEnv(r.Provider)
	if err != nil {
		return nil, err
	}
	origin := env[defaultEnvPrefix(r.Provider)+"_URL"]
	domain := env["ANAS_MAIL_ACCESS_WEBHOOK_IDENTITY_DOMAIN"]
	if !mailAccessOrigin(origin) || !strings.HasPrefix(domain, "ldap-dn:") || len(domain) <= 8 {
		return nil, errors.New("mail access provider has no trusted HTTPS/identity binding")
	}
	return map[string]string{"INTERFACE": r.Interface, "BASE_URL": origin + "/api/mail/v1", "IDENTITY_DOMAIN": domain, "APPLICATION_ID": c.ApplicationID, "APPLICATION_SECRET": c.Secret}, nil
}
func (a *app) projectMailAccessProviderEnv(env map[string]string, r ResourceRequest) error {
	if err := validateMailAccessSpec(r.Spec); err != nil {
		return err
	}
	c, err := parseMailAccessCredential(r.Credential)
	if err != nil {
		return err
	}
	v, err := a.mailAccessValues(r)
	if err != nil {
		return err
	}
	consumer, err := a.mailAccessModuleEnv(r.Consumer)
	if err != nil {
		return err
	}
	origin := consumer[defaultEnvPrefix(r.Consumer)+"_URL"]
	if !mailAccessOrigin(origin) {
		return errors.New("mail access consumer must publish its fixed HTTPS origin before ensure")
	}
	declaration := cloneAnyMap(r.Spec)
	delete(declaration, "credential")
	delete(declaration, "deletion_policy")
	delete(declaration, "webhook_path")
	delete(declaration, "configuration_path")
	declaration["instance_key"] = "anas/" + c.ApplicationID
	declaration["identity_domain"] = v["IDENTITY_DOMAIN"]
	declaration["webhook_uri"] = origin + stringSpec(r.Spec, "webhook_path")
	declaration["configuration_entry_uri"] = origin + stringSpec(r.Spec, "configuration_path")
	raw, err := json.Marshal(map[string]any{"application_id": c.ApplicationID, "application_secret": c.Secret, "declaration": declaration})
	if err != nil {
		return err
	}
	env["ANAS_MAIL_ACCESS_REQUEST"] = string(raw)
	a.markSensitive("ANAS_MAIL_ACCESS_REQUEST")
	return nil
}
func (a *app) validateMailAccessBinding(r ResourceRequest) error {
	body, err := os.ReadFile(filepath.Join(a.base, "state", "resources", r.Consumer+"."+r.ID+".yml"))
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return err
	}
	var state resourceState
	if yaml.Unmarshal(body, &state) != nil {
		return errors.New("mail access resource state invalid")
	}
	if state.Status == "retained" || state.Revocation != "" || state.Provider != r.Provider || state.Interface != r.Interface || state.Contract != "mail_access" {
		return errors.New("mail access registration was removed or changed provider; a fresh resource identity and user subscription are required")
	}
	return nil
}

// Revocation happens while the old Provider and database are still running.
// Failed revocation blocks removal, including --allow-risky: it cannot grant consent.
func revokeRemovedMailApplications(previous *app, current, target *deploymentManifest) (map[string]string, error) {
	outcomes := map[string]string{}
	if previous == nil || current == nil {
		return outcomes, nil
	}
	kept := map[string]bool{}
	if target != nil {
		for _, r := range target.Resources {
			kept[r.Consumer+"."+r.ID+"/"+r.Contract+"/"+r.Provider+"/"+r.Interface] = true
		}
	}
	for _, r := range previous.resourceRequests {
		identity := r.Consumer + "." + r.ID
		if r.Contract != "mail_access" || kept[identity+"/"+r.Contract+"/"+r.Provider+"/"+r.Interface] {
			continue
		}
		mod := previous.reg[r.Provider]
		p, ok := mod.providedContract(r.Contract, r.Interface)
		op, exists := p.Operations["revoke"]
		if !ok || !exists || op.Runtime != "compose_run" {
			return outcomes, errors.New("mail access provider has no supported revoke operation")
		}
		dir := filepath.Join(previous.artifactRoot, r.Provider)
		if previous.useFrozenHooks && mod.SourceDir != "" {
			dir = mod.SourceDir
		}
		env := cloneMap(previous.moduleEnv(dir))
		if err := previous.projectMailAccessProviderEnv(env, r); err != nil {
			return outcomes, err
		}
		if err := previous.runCompose(dir, r.Provider, mod.ComposeFile, env, resourceEnsureComposeArgs(op.Service, op.Command)...); err != nil {
			return outcomes, fmt.Errorf("revoke mail access resource %s: %w", identity, err)
		}
		outcomes[identity] = resourceRevocationConfirmed
	}
	return outcomes, nil
}
