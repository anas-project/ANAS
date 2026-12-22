package userinstance

type AdminRequest struct {
	ConfirmInstance string `json:"confirm_instance,omitempty"`
	Action          string `json:"action"`
	Module          string `json:"module,omitempty"`
	Instance        string `json:"instance,omitempty"`
	Deployment      string `json:"deployment,omitempty"`
	Generation      string `json:"generation,omitempty"`
}

func (q AdminRequest) Valid() bool {
	if q.Action == "list" {
		return q == (AdminRequest{Action: "list"})
	}
	if q.Action == "delete" {
		if q.ConfirmInstance != q.Instance {
			return false
		}
	} else if q.ConfirmInstance != "" {
		return false
	}
	return (q.Action == "delete" || q.Action == "stop" || q.Action == "disable" || q.Action == "enable" || q.Action == "restrict" || q.Action == "unrestrict") && q.Module != "" && ValidID(q.Instance) && q.Deployment != "" && digestPattern.MatchString(q.Generation)
}

type AdminEntry struct {
	DefaultOnly bool   `json:"default_only"`
	Module      string `json:"module"`
	Owner       string `json:"owner"`
	Instance    string `json:"instance"`
	Deployment  string `json:"deployment"`
	Generation  string `json:"generation"`
	State       string `json:"state"`
	Access      string `json:"access"`
	Disabled    bool   `json:"disabled"`
	Policy      string `json:"policy"`
	ManualStop  bool   `json:"manual_stop"`
	LastVisit   int64  `json:"last_visit"`
	Memory      string `json:"memory"`
}
