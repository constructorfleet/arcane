package types

type SwarmStackContinuousDeployment struct {
	ResolveImage    string `json:"resolveImage"`
	IntervalMinutes int    `json:"intervalMinutes"`
	Enabled         bool   `json:"enabled"`
}
