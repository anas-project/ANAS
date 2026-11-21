package main

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"strings"
)

// forgejoPermissions trusts any external authentication source (source_id >
// 0). ANAS configures Forgejo automatically with exactly one external source,
// the IAM OIDC login, so an external account's login name is that source's
// sub, the directory anchor. Local accounts (source_id 0: the Forgejo
// administrator and the agent accounts) are never trusted, and account linking
// by login name is forbidden. Adding a second external source by hand would
// break this premise without notice.
type forgejoPermissions struct {
	*forgejoClient
}

func NewPermissionReader(baseURL, username, password string, redactor *Redactor) PermissionReader {
	return forgejoPermissions{forgejoClient: &forgejoClient{
		baseURL: strings.TrimRight(baseURL, "/"), username: username, password: password,
		redactor: redactor, http: defaultHTTPClient(),
	}}
}

// Validate the fixed ID and authentication binding in the same response as
// repository access, avoiding a username-reuse race between separate lookups.
// There is no Sudo or team-membership request.
func (p forgejoPermissions) Access(ctx context.Context, repo Repo, userID int64, login string) (Principal, RepoPermission, error) {
	if userID <= 0 || login == "" {
		return Principal{}, PermissionNone, fmt.Errorf("a fixed user ID and login are required")
	}
	var answer struct {
		Permission RepoPermission `json:"permission"`
		User       struct {
			ID            int64  `json:"id"`
			SourceID      int64  `json:"source_id"`
			LoginName     string `json:"login_name"`
			Active        bool   `json:"active"`
			ProhibitLogin bool   `json:"prohibit_login"`
		} `json:"user"`
	}
	path := "/api/v1/repos/" + url.PathEscape(repo.Owner) + "/" + url.PathEscape(repo.Name) +
		"/collaborators/" + url.PathEscape(login) + "/permission"
	if err := p.do(ctx, http.MethodGet, path, nil, &answer, nil, http.StatusOK); err != nil {
		return Principal{}, PermissionNone, fmt.Errorf("read identity and repository access: %w", err)
	}
	u := answer.User
	if u.ID != userID || u.SourceID <= 0 || !u.Active || u.ProhibitLogin || !anchorPattern.MatchString(u.LoginName) {
		return Principal{}, PermissionNone, fmt.Errorf("Forgejo user does not have the expected active authentication binding")
	}
	return Principal{ForgejoUserID: u.ID, AuthSourceID: u.SourceID, DirectoryAnchor: u.LoginName}, answer.Permission, nil
}
