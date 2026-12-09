package types

import "time"

type (
	SwarmStackContinuousDeployment struct {
		ResolveImage    string `json:"resolveImage"`
		IntervalMinutes int    `json:"intervalMinutes"`
		Enabled         bool   `json:"enabled"`
		Configured      bool   `json:"configured,omitempty"`
	}

	SwarmStackDeploymentRule struct {
		LastRun   *SwarmStackDeploymentResult `json:"lastRun,omitempty"`
		StackName string                      `json:"stackName"`
		SwarmStackContinuousDeployment
	}

	SwarmStackDeploymentResult struct {
		CompletedAt time.Time `json:"completedAt"`
		Status      RunStatus `json:"status"`
	}
)
