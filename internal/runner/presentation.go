package runner

// REQUIREMENTS: CONSOLEUX-R-030 CONSOLEUX-R-031 CONSOLEUX-R-033
// Console presentation (names, help, settings group, display shape) lives in a
// presentation.yml beside each module.yml and ships in the Module package; the
// deployment's own parameters use the embedded globals.presentation.yml. Keeping
// eight-language text out of module.yml leaves the manifest about behaviour.

import (
	_ "embed"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"

	"github.com/anas-project/ANAS/internal/application"
	"github.com/anas-project/ANAS/internal/config"
	"github.com/anas-project/ANAS/internal/configschema"
	"github.com/anas-project/ANAS/internal/dns"
)

const presentationFileName = "presentation.yml"

//go:embed globals.presentation.yml
var globalPresentationYAML []byte

var globalPresentation = mustLoadGlobalPresentation()

func mustLoadGlobalPresentation() map[string]configschema.Presentation {
	presentation, err := parsePresentation(globalPresentationYAML, globalParameterNames())
	if err != nil {
		// Embedded, so only a developer error; TestGlobalPresentationParses
		// catches it before a build ships.
		panic("internal/runner/globals.presentation.yml: " + err.Error())
	}
	return presentation
}

// globalParameterNames is every settable global parameter: the typed fields of
// config.Global plus the names globals.yml declares.
func globalParameterNames() []string {
	return uniqueStrings(append(append([]string{}, config.GlobalParameters()...), globalConfig.Parameters...))
}

func parsePresentation(body []byte, declared []string) (map[string]configschema.Presentation, error) {
	file, err := parsePresentationFile(body, declared)
	if err != nil {
		return nil, err
	}
	return file.Parameters, nil
}

func parsePresentationFile(body []byte, declared []string) (configschema.PresentationFile, error) {
	file, err := configschema.ParsePresentationFile(body)
	if err != nil {
		return configschema.PresentationFile{}, err
	}
	if err := configschema.ValidatePresentationFile(file, declared); err != nil {
		return configschema.PresentationFile{}, err
	}
	if file.Parameters == nil {
		file.Parameters = map[string]configschema.Presentation{}
	}
	return file, nil
}

// loadModulePresentation reads an optional presentation.yml. A Module without
// one still loads; its parameters are shown under "other" by key.
func loadModulePresentation(dir, module string, parameters []string) (configschema.PresentationFile, error) {
	path := filepath.Join(dir, presentationFileName)
	body, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return configschema.PresentationFile{Parameters: map[string]configschema.Presentation{}}, nil
	}
	if err != nil {
		return configschema.PresentationFile{}, err
	}
	presentation, err := parsePresentationFile(body, parameters)
	if err != nil {
		return configschema.PresentationFile{}, fmt.Errorf("module %q %s: %w", module, presentationFileName, err)
	}
	return presentation, nil
}

func parameterPresentation(module, parameter string, reg map[string]Module) configschema.Presentation {
	if module == globalModuleName {
		return globalPresentation[parameter]
	}
	return reg[module].Presentation[parameter]
}

// dnsProviderParameter is the parameter through which a DNS engine Module
// (lego, ddns_go, ddns_updater) names its provider.
const dnsProviderParameter = "dns_provider"

// dnsCredentialPathPrefix names a DNS credential in the console's sensitive
// operation map; the value is stored as a shared workspace secret.
const dnsCredentialPathPrefix = "secrets."

// configFieldOptions names a parameter's choices for the console: the
// presentation's value labels for an enum, or, for a DNS engine's provider,
// every platform the DNS registry maps for that engine, by its title.
// A DNS provider option also lists the credentials it needs; secretSet
// reports whether a workspace secret is stored under an env key.
func configFieldOptions(module, parameter string, allowed []string, presentation configschema.Presentation, envPrefix string, secretSet func(string) bool) []application.ConfigOption {
	if parameter == dnsProviderParameter && slices.Contains(dns.Engines(), module) {
		registry, err := dns.Load()
		if err != nil {
			return nil
		}
		options := []application.ConfigOption{}
		for _, name := range registry.NamesFor(module) {
			platform, _ := registry.Lookup(name)
			option := application.ConfigOption{Value: name, Labels: map[string]string{"en": platform.Title}, RequiredParameters: platform.RequiredParameters(module)}
			required := platform.RequiredKeys(module)
			for _, key := range platform.AllKeys(module) {
				state := "unset"
				// The shared spelling serves every engine; the engine-prefixed
				// one serves only this engine (see dnscred.go).
				if secretSet != nil && (secretSet(key) || (envPrefix != "" && secretSet(envPrefix+"_"+key))) {
					state = "set"
				}
				option.Credentials = append(option.Credentials, application.ConfigCredential{
					Key: key, Path: dnsCredentialPathPrefix + key, Optional: !slices.Contains(required, key), State: state,
				})
			}
			options = append(options, option)
		}
		sort.SliceStable(options, func(i, j int) bool {
			return strings.ToLower(options[i].Labels["en"]) < strings.ToLower(options[j].Labels["en"])
		})
		return options
	}
	if len(allowed) == 0 || len(presentation.Values) == 0 {
		return nil
	}
	options := make([]application.ConfigOption, 0, len(allowed))
	for _, value := range allowed {
		options = append(options, application.ConfigOption{Value: value, Labels: presentation.Values[value]})
	}
	return options
}

// deploymentDNSProviderPath is where the deployment names the DNS provider
// hosting its domain (config: dynamic_dns.dns_provider).
var deploymentDNSProviderPath = []string{"dynamic_dns", "dns_provider"}

// inheritedGlobalParameters names the global parameter behind a Module
// parameter declared with default_source: inherited. Module manifests declare
// that a value is inherited but not where from; a parameter that is not listed
// (samba_dc.realm, samba_dc.mail_domain) derives its value some other way.
var inheritedGlobalParameters = map[string]string{
	"domain":   "base_domain",
	"language": "default_language",
	"locale":   "default_locale",
}

// configInheritsFrom returns the config path a parameter falls back to when it
// has no value of its own, or "" when there is none. It depends only on the
// schema, so the console can show a value that is still an unsaved draft
// (CONSOLEUX-R-061).
func configInheritsFrom(module, parameter string, hasDefault bool, defaultSource string) string {
	if module == globalModuleName || hasDefault {
		return ""
	}
	// A DNS engine's provider falls back to the domain DNS provider; see
	// materializeEngineCredentials.
	if parameter == dnsProviderParameter && slices.Contains(dns.Engines(), module) {
		return strings.Join(deploymentDNSProviderPath, ".")
	}
	if defaultSource == string(configschema.DefaultSourceInherited) {
		if source, ok := inheritedGlobalParameters[parameter]; ok {
			return globalModuleName + "." + source
		}
	}
	return ""
}

// deploymentDNSProviderField offers the deployment's domain DNS provider on
// the global settings: set once, certificate issuance (lego) and dynamic DNS
// use it unless a Module names its own, and its credentials are entered here
// once (CONSOLEUX-R-061).
func deploymentDNSProviderField(secretSet func(string) bool) application.ConfigField {
	field := application.ConfigField{
		Path: strings.Join(deploymentDNSProviderPath, "."), DocumentPath: append([]string{}, deploymentDNSProviderPath...),
		Module: globalModuleName, Parameter: "dns_provider", Type: "string", AllowedValues: []string{},
		DefaultSource: "none", Editable: true, Effect: "reconcile", Group: "integration",
		Labels: map[string]string{
			"zh-CN": "域名 DNS 服务商", "zh-TW": "網域 DNS 服務商", "en": "Domain DNS provider", "ja": "ドメインの DNS 事業者",
			"ko": "도메인 DNS 제공업체", "fr": "Fournisseur DNS du domaine", "de": "DNS-Anbieter der Domäne", "es": "Proveedor DNS del dominio",
		},
		Helps: map[string]string{
			"zh-CN": "托管应用基础域名解析的服务商。证书签发和动态 DNS 默认都用它，凭据在这里填一次即可；某个 Module 另设服务商时以它自己的为准。",
			"zh-TW": "託管應用基礎網域解析的服務商。憑證簽發與動態 DNS 預設都使用它，憑據在這裡填一次即可；某個 Module 另設服務商時以其自身為準。",
			"en": "The provider hosting the base domain's DNS. Certificate issuance and dynamic DNS use it by default, so its credentials are entered once here; a Module that names its own provider uses that instead.",
			"ja": "アプリのベースドメインの DNS をホストする事業者です。証明書の発行と動的 DNS は既定でこれを使うため、資格情報はここで一度入力するだけです。Module 側で別の事業者を指定した場合はそちらが優先されます。",
			"ko": "애플리케이션 기본 도메인의 DNS를 호스팅하는 제공업체입니다. 인증서 발급과 동적 DNS가 기본으로 사용하므로 자격 증명은 여기서 한 번만 입력합니다. Module이 자체 제공업체를 지정하면 그것이 우선합니다.",
			"fr": "Le fournisseur qui héberge le DNS du domaine de base. L’émission de certificats et le DNS dynamique l’utilisent par défaut ; ses identifiants se saisissent une seule fois ici. Un Module qui indique son propre fournisseur utilise le sien.",
			"de": "Der Anbieter, der das DNS der Basisdomäne hostet. Zertifikatsausstellung und dynamisches DNS verwenden ihn standardmäßig, die Zugangsdaten werden hier einmal eingetragen; ein Module mit eigenem Anbieter verwendet seinen.",
			"es": "El proveedor que aloja el DNS del dominio base. La emisión de certificados y el DNS dinámico lo usan por defecto, así que sus credenciales se introducen una sola vez aquí; un Module con su propio proveedor usa el suyo.",
		},
	}
	registry, err := dns.Load()
	if err != nil {
		return field
	}
	for _, name := range registry.Names() {
		platform, _ := registry.Lookup(name)
		option := application.ConfigOption{Value: name, Labels: map[string]string{"en": platform.Title}}
		// One input per credential key any engine reads for this provider;
		// engines that need the same key share it.
		seen := map[string]bool{}
		for _, engine := range dns.Engines() {
			if !platform.Supports(engine) {
				continue
			}
			required := platform.RequiredKeys(engine)
			for _, key := range platform.AllKeys(engine) {
				if seen[key] {
					continue
				}
				seen[key] = true
				state := "unset"
				if secretSet != nil && secretSet(key) {
					state = "set"
				}
				option.Credentials = append(option.Credentials, application.ConfigCredential{
					Key: key, Path: dnsCredentialPathPrefix + key, Optional: !slices.Contains(required, key), State: state,
				})
			}
		}
		field.Options = append(field.Options, option)
	}
	sort.SliceStable(field.Options, func(i, j int) bool {
		return strings.ToLower(field.Options[i].Labels["en"]) < strings.ToLower(field.Options[j].Labels["en"])
	})
	return field
}
