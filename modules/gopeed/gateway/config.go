package gateway

import (
	"bytes"
	"encoding/json"
	"errors"
	"path/filepath"
	"regexp"

	"github.com/anas-project/ANAS/internal/deployment"
	"github.com/anas-project/ANAS/internal/iamoidc"
	"github.com/anas-project/ANAS/modules/gopeed/config"
)

var ErrConfig = errors.New("invalid Gopeed gateway configuration")
var opaqueID = regexp.MustCompile(`^u-[0-9a-f]{32}$`)
var tokenPattern = regexp.MustCompile(`^[0-9a-f]{64}$`)

type Instance struct {
	Anchor            string `json:"anchor"`
	ID                string `json:"id"`
	Socket            string `json:"socket"`
	Token             string `json:"token"`
	BindingDeployment string `json:"binding_deployment,omitempty"`
}
type Config struct {
	Origin         string             `json:"origin"`
	Policy         config.Config      `json:"policy"`
	OIDC           iamoidc.OIDCConfig `json:"oidc"`
	StateDirectory string             `json:"state_directory"`
	CAFile         string             `json:"ca_file"`
	ServiceOrigin  string             `json:"service_origin"`
	Workspace      string             `json:"workspace"`
	DeploymentID   string             `json:"deployment_id"`
	DeploymentFile string             `json:"deployment_file"`
	TokenFile      string             `json:"token_file"`
	Instances      []Instance         `json:"instances"`
}

func Decode(raw []byte) (Config, error) {
	var c Config
	if len(raw) > 2<<20 || json.Unmarshal(raw, &c) != nil || c.Policy.Validate() != nil || c.OIDC.Callback != c.Origin+"/oidc/callback" || c.StateDirectory != "/state/auth" || c.TokenFile != "/run/anas/service/token" || c.DeploymentFile != "/run/anas/gopeed/controller/deployment-id" || !filepath.IsAbs(c.CAFile) || len(c.Instances) != len(c.Policy.Users) {
		return Config{}, ErrConfig
	}
	canonical, err := json.Marshal(c)
	if err != nil || !bytes.Equal(raw, canonical) {
		return Config{}, ErrConfig
	}
	ids, anchors := map[string]bool{}, map[string]bool{}
	for _, v := range c.Instances {
		if v.BindingDeployment != "" && deployment.ValidateID(v.BindingDeployment) != nil {
			return Config{}, ErrConfig
		}
		_, _, exists := c.Policy.EffectivePolicy(v.Anchor)
		if !exists || !opaqueID.MatchString(v.ID) || !tokenPattern.MatchString(v.Token) || v.Socket != "/run/anas/engines/"+v.ID+"/api.sock" || ids[v.ID] || anchors[v.Anchor] {
			return Config{}, ErrConfig
		}
		ids[v.ID] = true
		anchors[v.Anchor] = true
	}
	return c, nil
}
