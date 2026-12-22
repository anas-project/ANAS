package fileaccess

// ApplicationQuery is the directory-free request for inspect_application.
// It cannot authorize any path, file service or mount.
type ApplicationQuery struct {
	Schema     string `json:"schema"`
	Deployment string `json:"deployment"`
	Consumer   string `json:"consumer"`
	Provider   string `json:"provider"`
	Anchor     string `json:"anchor"`
}

const ApplicationAccessSchema = "anas.application-access/v1"

// A separate schema makes older providers reject administrator queries.
const AdministratorSchema = "anas.platform-administrator/v1"

func (q ApplicationQuery) Valid() bool {
	return (q.Schema == ApplicationAccessSchema || q.Schema == AdministratorSchema) && servicePattern.MatchString(q.Deployment) && identifierPattern.MatchString(q.Consumer) && identifierPattern.MatchString(q.Provider) && q.Provider != q.Consumer && validAnchor(q.Anchor)
}
func ParseApplicationQuery(b []byte) (ApplicationQuery, error) {
	var q ApplicationQuery
	if decode(b, &q) != nil || !q.Valid() {
		return ApplicationQuery{}, ErrInvalid
	}
	return q, nil
}

type ApplicationAccess struct {
	Query   ApplicationQuery `json:"query"`
	Allowed bool             `json:"allowed"`
}

func (q ApplicationQuery) Verify(b []byte) error {
	var result ApplicationAccess
	if !q.Valid() || decode(b, &result) != nil || result.Query != q || !result.Allowed {
		return ErrUnverified
	}
	return nil
}
