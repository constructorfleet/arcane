package swarm

import (
	"net/http"
	"testing"

	"github.com/danielgtaylor/huma/v2"
	"github.com/stretchr/testify/require"

	"getarcane.dev/arcane/v3/internal/common"
)

func TestSwarmDeployPreservesSafeValidationResponse(t *testing.T) {
	for _, detail := range []string{
		"The saved Compose references an undeclared network. Check the service network key and its environment variables.",
		"The saved bundle is missing a config file or its path leaves the bundle. Add the file and correct the Compose path.",
	} {
		err := common.NewAPIError(detail, common.APIErrorCodeBadRequest, http.StatusBadRequest)
		response := mapSwarmServiceError(err, "Failed to bring up swarm stack")
		var status huma.StatusError
		require.ErrorAs(t, response, &status)
		require.Equal(t, http.StatusBadRequest, status.GetStatus())
		require.ErrorContains(t, response, detail)
	}
}
