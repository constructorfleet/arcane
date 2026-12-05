package types

type ManagedSwarmStorage struct {
	Backend          string   `json:"backend"`
	Directory        string   `json:"directory"`
	StackDirectory   string   `json:"stackDirectory"`
	ServiceDirectory string   `json:"serviceDirectory"`
	Branch           string   `json:"branch,omitempty"`
	RepositoryID     string   `json:"repositoryId,omitempty"`
	Stacks           []string `json:"stacks"`
	Services         []string `json:"services"`
}
