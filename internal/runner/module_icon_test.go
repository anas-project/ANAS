package runner

import (
	"bytes"
	"testing"

	"github.com/anas-project/ANAS/internal/application"
	"github.com/anas-project/ANAS/internal/appcatalog"
)

// The console shows the portal theme's logo for a Module's application, so
// the two surfaces agree even when the package ships no icon.
func TestModuleIconUsesThePortalThemeFirst(t *testing.T) {
	module := Module{Name: "nextcloud", Applications: []appcatalog.Declaration{{Metadata: appcatalog.Metadata{Name: "nextcloud"}}}}
	icon, ok := renderedThemeIcon(module, "original")
	if !ok || !bytes.HasPrefix(icon, []byte("\x89PNG")) {
		t.Fatalf("theme icon = %v %d bytes", ok, len(icon))
	}
	if _, ok := renderedThemeIcon(Module{Name: "lam"}, "original"); !ok {
		t.Fatal("a package without application entries finds the theme icon by Module name")
	}
	if _, ok := renderedThemeIcon(Module{Name: "lego"}, "original"); ok {
		t.Fatal("a Module without themed applications has no theme icon")
	}
	if got := workspaceIconTheme(application.ConfigDocument{"application_catalog": map[string]any{"icon_theme": "soft"}}); got != "soft" {
		t.Fatalf("theme = %q", got)
	}
	if got := workspaceIconTheme(application.ConfigDocument{"application_catalog": map[string]any{"icon_theme": "custom"}}); got != "original" {
		t.Fatalf("custom theme = %q, want original", got)
	}
	var state application.ModuleState
	describeModule(&state, module, "original")
	if !state.HasIcon {
		t.Fatal("themed Module reports no icon")
	}
}
