package runner

import (
	"io"
	"os"

	"github.com/anas-project/ANAS/internal/actionabi"
	"github.com/anas-project/ANAS/internal/deployment"
)

// Only the staged Hook output is read. The manifest carries the validated
// value so that first access never executes the Hook or rereads its inputs.
func readInstanceTemplate(mod Module, dir string) (*deployment.UserInstanceTemplate, error) {
	name, err := normalizeInstancesFile(mod.RuntimeType, mod.UserInstanceFile)
	if err != nil || name == "" || !mod.IdentityAppGroup || mod.UserInstance != nil {
		return nil, deployment.ErrUserInstance
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		return nil, deployment.ErrUserInstance
	}
	defer root.Close()
	info, err := root.Lstat(name)
	if err != nil || !info.Mode().IsRegular() || info.Size() > 64<<10 {
		return nil, deployment.ErrUserInstance
	}
	file, err := root.Open(name)
	if err != nil {
		return nil, deployment.ErrUserInstance
	}
	defer file.Close()
	raw, err := io.ReadAll(io.LimitReader(file, 65537))
	var u deployment.UserInstanceTemplate
	if err != nil || len(raw) > 65536 || actionabi.DecodeTypedObject(raw, &u) != nil || u.Validate() != nil || u.OIDC == nil && (u.Guard == nil || u.Guard.TokenField == "") {
		return nil, deployment.ErrUserInstance
	}
	return &u, nil
}
