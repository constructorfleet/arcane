package stacks

import (
	"errors"
	"net/http"
	"testing"

	"github.com/stretchr/testify/require"

	"getarcane.dev/arcane/v3/internal/common"
	"getarcane.dev/arcane/v3/pkg/agent"
)

func TestStackExecutionErrorPreservesIngressPortConflict(t *testing.T) {
	err := errors.New("failed to create swarm service stacktemplate_web: Error response from daemon: rpc error: " +
		"code = InvalidArgument desc = port '8080' is already in use by service 'stacktemplatenew_web' (wackx1n277ixh42hub8ton9gx) as an ingress port")
	detail := ingressPortConflictDetail(err)
	require.Equal(t, "Swarm ingress port 8080 is already in use by service stacktemplatenew_web.", detail)

	remote := &agent.StatusError{
		StatusCode: http.StatusConflict,
		Body:       []byte(`{"type":"urn:hivemind:swarm:ingress-port-conflict","detail":"Swarm ingress port 8080 is already in use by service stacktemplatenew_web."}`),
	}
	var problem *common.APIError
	require.ErrorAs(t, stackExecutionError(remote), &problem)
	require.Equal(t, http.StatusConflict, problem.HTTPStatus())
	require.Equal(t, detail, problem.Message)
	require.Empty(t, ingressPortConflictDetail(errors.New("unrelated Docker failure")))
}

func TestStackExecutionErrorPreservesDependencyDetails(t *testing.T) {
	pending := &agent.StatusError{
		StatusCode: http.StatusConflict,
		Body:       []byte(`{"type":"urn:hivemind:swarm:dependency-pending","detail":"Waiting for base_db: service is unavailable"}`),
	}
	var problem *common.APIError
	require.ErrorAs(t, stackExecutionError(pending), &problem)
	require.Equal(t, http.StatusConflict, problem.HTTPStatus())
	require.Equal(t, "Waiting for base_db: service is unavailable", problem.Message)

	other := &agent.StatusError{
		StatusCode: http.StatusConflict,
		Body:       []byte(`{"detail":"an unrelated agent diagnostic"}`),
	}
	require.Same(t, other, stackExecutionError(other))
	require.NoError(t, stackExecutionError(nil))
}

func TestStackExecutionErrorReportsAnOfflineAgent(t *testing.T) {
	var problem *common.APIError
	err := stackExecutionError(&agent.TransportError{Err: agent.ErrEnvironmentUnavailable})
	require.ErrorAs(t, err, &problem)
	require.Equal(t, http.StatusServiceUnavailable, problem.HTTPStatus())
	require.ErrorContains(t, err, "deployment agent is unavailable")
}

func TestWorkerReadinessRequestDecodesOnlyTheExecutionProblem(t *testing.T) {
	pending := &agent.StatusError{
		StatusCode: http.StatusConflict,
		Body: []byte(`{
			"type":"urn:hivemind:swarm:verify-worker-health",
			"errors":[{"location":"replicas","value":[{"service":"base_db","nodeId":"worker-1","containerId":"task-container-1"}]}]
		}`),
	}
	require.Equal(t, []readinessReplica{{Service: "base_db", NodeID: "worker-1", ContainerID: "task-container-1"}}, workerReadinessRequest(pending))
	require.Empty(t, workerReadinessRequest(&agent.StatusError{StatusCode: http.StatusBadRequest, Body: pending.Body}))
	require.Empty(t, workerReadinessRequest(nil))
}
