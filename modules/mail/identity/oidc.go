// Package identity verifies personnel identities. Protocol authentication and
// directory/mailbox authorization remain separate decisions.
package identity

import (
	"context"
	"net/http"
	"regexp"

	"github.com/anas-project/ANAS/internal/iamoidc"
)

var ErrAuthentication = iamoidc.ErrAuthentication
var anchorPattern = regexp.MustCompile(`^[a-f0-9]{8}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{12}$`)

type OIDCConfig = iamoidc.OIDCConfig
type Flow = iamoidc.Flow
type Authentication = iamoidc.Authentication
type Logout = iamoidc.Logout

// Keep the Mail API while sharing protocol verification with other consumers.
type OIDC struct {
	*iamoidc.OIDC
	config OIDCConfig
}

func NewFlow() (Flow, error) { return iamoidc.NewFlow() }
func NewOIDC(ctx context.Context, cfg OIDCConfig, client *http.Client) (*OIDC, error) {
	o, err := iamoidc.NewOIDC(ctx, cfg, client)
	if err != nil {
		return nil, err
	}
	return &OIDC{OIDC: o, config: cfg}, nil
}
