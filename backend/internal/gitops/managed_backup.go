package gitops

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"strings"

	"getarcane.dev/arcane/v3/internal/gitops/children/backup"
	projectpkg "getarcane.dev/arcane/v3/internal/project"
	"getarcane.dev/arcane/v3/pkg/handlerutil"
	"getarcane.dev/arcane/v3/pkg/httpx"
	"getarcane.dev/arcane/v3/pkg/pagination"
	"getarcane.dev/types/v3"
)

const resourceBackupsPath = "/gitops/syncs"

func (s *GitOpsSyncService) OwnsBackupRoute(ctx context.Context, environmentID, method, suffix string) (bool, error) {
	if s == nil || !s.controlPlane {
		return false, nil
	}
	if suffix == resourceBackupsPath {
		return method == http.MethodGet || method == http.MethodPost, nil
	}
	rest, ok := strings.CutPrefix(suffix, resourceBackupsPath+"/")
	if !ok {
		return false, nil
	}
	id, _, _ := strings.Cut(rest, "/")
	var count int64
	err := s.db.WithContext(ctx).Model(&projectpkg.GitOpsSync{}).
		Where("environment_id = ? AND id = ? AND mode = ? AND target_type IN ?",
			environmentID, id, types.GitOpsSyncModeBackup, []string{backup.SwarmStackTarget, backup.SwarmServiceTarget}).
		Count(&count).Error
	return count != 0, err
}

func (s *GitOpsSyncService) createHostProjectBackup(ctx context.Context, environmentID string, payload []byte, response *types.ApiResponse[types.GitOpsSync]) error {
	if err := s.projectImportTransport.SyncRepositoriesToEnvironment(ctx, environmentID); err != nil {
		return fmt.Errorf("send registered backup destinations to the deploy host: %w", err)
	}
	return s.projectImportTransport.ProxyJSONRequest(ctx, environmentID, http.MethodPost, "/api/agents/0"+resourceBackupsPath, payload, response)
}

func (s *GitOpsSyncService) listControlPlaneBackups(
	ctx context.Context, environmentID string, params pagination.QueryParams,
) (types.PaginatedWithCounts[types.GitOpsSync, types.GitOpsSyncCounts], error) {
	unpaged := params
	unpaged.Start, unpaged.Limit = 0, -1
	items, page, counts, err := s.GetSyncsPaginated(ctx, environmentID, unpaged)
	if err != nil {
		return types.PaginatedWithCounts[types.GitOpsSync, types.GitOpsSyncCounts]{}, err
	}

	ref := types.EnvironmentRef{ID: environmentID, Name: environmentID}
	collection := httpx.EnvironmentCollection[types.PaginatedWithCounts[types.GitOpsSync, types.GitOpsSyncCounts]]{
		Results: []httpx.EnvironmentResult[types.PaginatedWithCounts[types.GitOpsSync, types.GitOpsSyncCounts]]{
			{Environment: ref, Value: types.PaginatedWithCounts[types.GitOpsSync, types.GitOpsSyncCounts]{
				Success: true, Data: items, Counts: counts, Pagination: handlerutil.PaginationResponse(page),
			}},
		},
	}
	query := url.Values{"start": {"0"}, "limit": {"-1"}, "search": {params.Search}}
	for key, value := range params.Filters {
		if value != "" {
			query.Set(key, value)
		}
	}
	var remote types.PaginatedWithCounts[types.GitOpsSync, types.GitOpsSyncCounts]
	if proxyErr := s.projectImportTransport.ProxyJSONRequest(ctx, environmentID, http.MethodGet, "/api/agents/0"+resourceBackupsPath+"?"+query.Encode(), nil, &remote); proxyErr != nil {
		collection.Failures = []types.EnvironmentFailure{{Environment: ref, Message: "Could not load Project backups from the deploy host"}}
	} else {
		collection.Results = append(collection.Results, httpx.EnvironmentResult[types.PaginatedWithCounts[types.GitOpsSync, types.GitOpsSyncCounts]]{
			Environment: ref,
			Value:       remote,
		})
	}
	return mergeBackupLists(collection, params), nil
}
