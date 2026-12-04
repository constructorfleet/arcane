package types

type SwarmStackContinuousDeployment struct {
	Enabled         bool   `json:"enabled"`
	IntervalMinutes int    `json:"intervalMinutes"`
	ResolveImage    string `json:"resolveImage"`
}
