import { m } from '#lib/paraglide/messages.js';
import type { Paginated } from '#lib/types/base.js';
import type {
	NodeAgentBindingRequest,
	NodeAgentReconcileResponse,
	SwarmInfo,
	SwarmInitRequest,
	SwarmInitResponse,
	SwarmJoinCandidate,
	SwarmJoinEnvironmentsRequest,
	SwarmJoinEnvironmentsResponse,
	SwarmJoinRequest,
	SwarmJoinTokensResponse,
	SwarmLeaveRequest,
	SwarmNode,
	SwarmNodeAgentDeployment,
	SwarmRotateJoinTokensRequest,
	SwarmRuntimeStatus,
	SwarmServiceCreateRequest,
	SwarmServiceCreateResponse,
	SwarmServiceInspect,
	SwarmServiceScaleRequest,
	SwarmServiceUpdateRequest,
	SwarmServiceUpdateResponse,
	SwarmStackDeployRequest,
	SwarmStackDeployResponse,
	SwarmStackInspect,
	SwarmStackPruneReport,
	SwarmStackRenderConfigRequest,
	SwarmStackRenderConfigResponse,
	SwarmStackSource,
	StackSharedInput,
	SwarmStackContinuousDeployment,
	SwarmStackDeploymentRule,
	SwarmSyncFile,
	SwarmUnlockKeyResponse,
	SwarmUnlockRequest,
	SwarmUpdateRequest
} from '#lib/types/swarm.js';
import type { SearchPaginationSortRequest } from '#lib/types/ui/pagination.js';
import type {
	SwarmKvCreateRequest,
	SwarmKvKind,
	SwarmKvSummary,
	SwarmKvUpdateRequest,
	SwarmNodeUpdate,
	SwarmNodesPaginatedResponse,
	SwarmServicesPaginatedResponse,
	SwarmStackSourceUpdate,
	SwarmStackSourceWritable,
	SwarmStacksPaginatedResponse,
	SwarmTasksPaginatedResponse
} from '#lib/types/ui/swarm.js';
import { transformPaginationParams } from '#lib/utils/tables.js';
import { tryCatch } from '#lib/utils/try-catch.js';

import BaseAPIService, { APIError, type APIRequestConfig } from './api-service';

type SwarmImageRefreshResult = {
	updated: number;
	unchanged: number;
	skipped: number;
	warnings?: string[];
};

export type StackGitImportRequest = {
	repositoryId: string;
	branch: string;
	composePath: string;
	stackName: string;
	revision?: string;
	reviewRevision?: string;
	sopsAgeIdentity?: string;
	secretReplacements?: Record<string, string>;
};

export type StackGitImportReview = {
	revision: string;
	match: 'new' | 'observed' | 'saved';
	observed: boolean;
	differences: string[];
	outstanding: string[];
	needsDeploymentKey?: string[];
};

class SwarmService extends BaseAPIService {
	async getServices(
		options: SearchPaginationSortRequest | undefined,
		environmentId: string,
		config?: APIRequestConfig
	): Promise<SwarmServicesPaginatedResponse> {
		const params = transformPaginationParams(options);
		const res = await this.api.get(`/agents/${environmentId}/swarm/services`, { ...config, params });
		return res.data;
	}

	async getService(serviceId: string, environmentId: string): Promise<SwarmServiceInspect> {
		return this.handleResponse(this.api.get(`/agents/${environmentId}/swarm/services/${serviceId}`));
	}

	async createService(request: SwarmServiceCreateRequest, environmentId: string): Promise<SwarmServiceCreateResponse> {
		return this.handleResponse(this.api.post(`/agents/${environmentId}/swarm/services`, request));
	}

	async updateService(
		serviceId: string,
		request: SwarmServiceUpdateRequest,
		environmentId: string
	): Promise<SwarmServiceUpdateResponse> {
		return this.handleResponse(this.api.put(`/agents/${environmentId}/swarm/services/${serviceId}`, request));
	}

	async getServiceTasks(
		serviceId: string,
		options: SearchPaginationSortRequest | undefined,
		environmentId: string
	): Promise<SwarmTasksPaginatedResponse> {
		const params = transformPaginationParams(options);
		const res = await this.api.get(`/agents/${environmentId}/swarm/services/${serviceId}/tasks`, { params });
		return res.data;
	}

	async rollbackService(serviceId: string, environmentId: string): Promise<SwarmServiceUpdateResponse> {
		return this.handleResponse(
			this.api.post(`/agents/${environmentId}/swarm/services/${serviceId}`, undefined, { params: { action: 'rollback' } })
		);
	}

	async updateServiceImage(id: string, environmentId: string): Promise<SwarmImageRefreshResult> {
		return this.handleResponse(this.api.post(`/agents/${environmentId}/swarm/services/${encodeURIComponent(id)}/update-image`));
	}

	async updateStackImages(name: string, environmentId: string): Promise<SwarmImageRefreshResult> {
		return this.handleResponse(this.api.post(`/agents/${environmentId}/swarm/stacks/${encodeURIComponent(name)}/update-images`));
	}

	async forceUpdateService(serviceId: string, environmentId: string): Promise<SwarmServiceUpdateResponse> {
		return this.handleResponse(
			this.api.post(`/agents/${environmentId}/swarm/services/${serviceId}`, undefined, { params: { action: 'force-update' } })
		);
	}

	async scaleService(
		serviceId: string,
		request: SwarmServiceScaleRequest,
		environmentId: string
	): Promise<SwarmServiceUpdateResponse> {
		return this.handleResponse(this.api.patch(`/agents/${environmentId}/swarm/services/${serviceId}`, request));
	}

	async removeService(serviceId: string, environmentId: string): Promise<void> {
		await this.handleResponse(this.api.delete(`/agents/${environmentId}/swarm/services/${serviceId}`));
	}

	async getNodes(
		options: SearchPaginationSortRequest | undefined,
		environmentId: string,
		config?: APIRequestConfig
	): Promise<SwarmNodesPaginatedResponse> {
		const params = transformPaginationParams(options);
		const res = await this.api.get(`/agents/${environmentId}/swarm/nodes`, { ...config, params });
		return res.data;
	}

	async getNode(nodeId: string, environmentId: string, config?: APIRequestConfig): Promise<SwarmNode> {
		return this.handleResponse(
			this.api.get(`/agents/${environmentId}/swarm/nodes/${encodeURIComponent(nodeId)}`, { timeout: 15_000, ...config })
		);
	}

	async createNodeAgentDeployment(nodeId: string, environmentId: string): Promise<SwarmNodeAgentDeployment> {
		return this.handleResponse(this.api.post(`/agents/${environmentId}/swarm/nodes/${nodeId}/agent/deployment`));
	}

	async reconcileNodeAgents(environmentId: string): Promise<NodeAgentReconcileResponse> {
		return this.handleResponse(this.api.post(`/agents/${environmentId}/swarm/nodes/agents/reconcile`, {}));
	}

	async bindNodeAgent(nodeId: string, request: NodeAgentBindingRequest, environmentId: string): Promise<SwarmNode> {
		return this.handleResponse(this.api.put(`/agents/${environmentId}/swarm/nodes/${nodeId}/agent/binding`, request));
	}

	async detachNodeAgent(nodeId: string, environmentId: string): Promise<void> {
		await this.handleResponse(this.api.delete(`/agents/${environmentId}/swarm/nodes/${nodeId}/agent/binding`));
	}

	async removeNodeAgentDeployment(nodeId: string, environmentId: string): Promise<void> {
		await this.handleResponse(this.api.delete(`/agents/${environmentId}/swarm/nodes/${nodeId}/agent/deployment`));
	}

	async updateNode(nodeId: string, request: SwarmNodeUpdate, environmentId: string): Promise<void> {
		await this.handleResponse(this.api.patch(`/agents/${environmentId}/swarm/nodes/${nodeId}`, request));
	}

	async removeNode(nodeId: string, force = false, environmentId: string): Promise<void> {
		await this.handleResponse(this.api.delete(`/agents/${environmentId}/swarm/nodes/${nodeId}`, { params: { force } }));
	}

	async promoteNode(nodeId: string, environmentId: string): Promise<void> {
		await this.handleResponse(
			this.api.post(`/agents/${environmentId}/swarm/nodes/${nodeId}`, undefined, { params: { action: 'promote' } })
		);
	}

	async demoteNode(nodeId: string, environmentId: string): Promise<void> {
		await this.handleResponse(
			this.api.post(`/agents/${environmentId}/swarm/nodes/${nodeId}`, undefined, { params: { action: 'demote' } })
		);
	}

	async getNodeTasks(
		nodeId: string,
		options: SearchPaginationSortRequest | undefined,
		environmentId: string,
		config?: APIRequestConfig
	): Promise<SwarmTasksPaginatedResponse> {
		const params = transformPaginationParams(options);
		const res = await this.api.get(`/agents/${environmentId}/swarm/nodes/${nodeId}/tasks`, { ...config, params });
		return res.data;
	}

	async getTasks(
		options: SearchPaginationSortRequest | undefined,
		environmentId: string,
		config?: APIRequestConfig
	): Promise<SwarmTasksPaginatedResponse> {
		const params = transformPaginationParams(options);
		const res = await this.api.get(`/agents/${environmentId}/swarm/tasks`, { ...config, params });
		return res.data;
	}

	async getStacks(
		options: SearchPaginationSortRequest | undefined,
		environmentId: string,
		config?: APIRequestConfig
	): Promise<SwarmStacksPaginatedResponse> {
		const params = transformPaginationParams(options);
		const res = await this.api.get(`/agents/${environmentId}/swarm/stacks`, { ...config, params });
		return res.data;
	}

	async deployStack(request: SwarmStackDeployRequest, environmentId: string): Promise<SwarmStackDeployResponse> {
		return this.handleResponse(this.api.post(`/agents/${environmentId}/swarm/stacks`, request));
	}

	async getStack(name: string, environmentId: string): Promise<SwarmStackInspect> {
		return this.handleResponse(this.api.get(`/agents/${environmentId}/swarm/stacks/${name}`));
	}

	async listIndependentSources(environmentId: string): Promise<string[]> {
		return this.handleResponse(this.api.get(`/agents/${environmentId}/swarm/service-sources`));
	}

	async pruneStackFileVersions(name: string, environmentId: string): Promise<SwarmStackPruneReport> {
		return this.handleResponse(
			this.api.post(`/agents/${environmentId}/swarm/stacks/${encodeURIComponent(name)}/prune-file-versions`)
		);
	}

	async getContinuousDeployment(name: string, environmentId: string): Promise<SwarmStackContinuousDeployment> {
		return this.handleResponse(
			this.api.get(`/agents/${environmentId}/swarm/stacks/${encodeURIComponent(name)}/continuous-deployment`)
		);
	}

	async setContinuousDeployment(
		name: string,
		environmentId: string,
		policy: SwarmStackContinuousDeployment
	): Promise<SwarmStackContinuousDeployment> {
		return this.handleResponse(
			this.api.put(`/agents/${environmentId}/swarm/stacks/${encodeURIComponent(name)}/continuous-deployment`, policy)
		);
	}

	async listContinuousDeployments(environmentId: string): Promise<SwarmStackDeploymentRule[]> {
		return this.handleResponse(this.api.get(`/agents/${environmentId}/swarm/continuous-deployments`));
	}

	async removeContinuousDeployment(name: string, environmentId: string): Promise<void> {
		await this.handleResponse(
			this.api.delete(`/agents/${environmentId}/swarm/stacks/${encodeURIComponent(name)}/continuous-deployment`)
		);
	}

	async listStackInputs(environmentId: string): Promise<StackSharedInput[]> {
		return this.handleResponse(this.api.get(`/agents/${environmentId}/swarm/stack-inputs`));
	}

	async saveStackInput(
		environmentId: string,
		request: { key: string; content: string; secret: boolean }
	): Promise<StackSharedInput[]> {
		return this.handleResponse(this.api.put(`/agents/${environmentId}/swarm/stack-inputs`, request));
	}

	async saveStackInputBinding(
		environmentId: string,
		stack: string,
		request: { key: string; path?: string; externalKey?: string; override?: string; detach?: boolean },
		serviceSource?: boolean
	): Promise<void> {
		await this.handleResponse(
			this.api.put(`/agents/${environmentId}/swarm/stacks/${encodeURIComponent(stack)}/source/input`, request, {
				params: { serviceSource }
			})
		);
	}

	async getStackSource(
		name: string,
		environmentId: string,
		serviceSource?: boolean,
		options?: Pick<APIRequestConfig, 'timeout'>
	): Promise<SwarmStackSource> {
		return this.handleResponse(
			this.api.get(`/agents/${environmentId}/swarm/stacks/${encodeURIComponent(name)}/source`, {
				...options,
				params: { serviceSource }
			})
		);
	}

	async getIndependentServiceSource(name: string, environmentId: string): Promise<SwarmStackSource> {
		try {
			return await this.getStackSource(name, environmentId, true);
		} catch (error) {
			if (!(error instanceof APIError) || error.response?.status !== 404) throw error;
			const legacy = await this.getStackSource(name, environmentId);
			if (!legacy.composeContent.includes('adopted-service:')) throw error;
			return legacy;
		}
	}

	async revealStackSourceSecret(
		name: string,
		environmentId: string,
		file: string,
		serviceSource?: boolean
	): Promise<SwarmSyncFile> {
		return this.handleResponse(
			this.api.get(`/agents/${environmentId}/swarm/stacks/${encodeURIComponent(name)}/source/secret`, {
				params: { file, serviceSource }
			})
		);
	}

	async getObservedStackCompose(
		name: string,
		environmentId: string,
		options?: { serviceId?: string; adoptConfigs?: boolean; recoverConfigs?: boolean; serviceSource?: boolean }
	): Promise<{ composeContent: string; ownedConfigs?: Record<string, SwarmSyncFile> }> {
		return this.handleResponse(
			this.api.get(`/agents/${environmentId}/swarm/stacks/${encodeURIComponent(name)}/observed-compose`, {
				params: options
			})
		);
	}

	async getManagedStorage(environmentId: string): Promise<{
		backend: 'filesystem' | 'git';
		directory: string;
		stackDirectory: string;
		serviceDirectory: string;
		branch?: string;
		repositoryId?: string;
		stacks: string[];
		services: string[];
	}> {
		return this.handleResponse(this.api.get(`/agents/${environmentId}/swarm/managed-storage`));
	}

	async listClusterSopsKeys(environmentId: string): Promise<string[]> {
		return this.handleResponse(this.api.get(`/agents/${environmentId}/swarm/sops-keys`));
	}

	async addClusterSopsKey(environmentId: string, identity: string): Promise<string[]> {
		return this.handleResponse(this.api.post(`/agents/${environmentId}/swarm/sops-keys`, { identity }));
	}

	async reviewImportedStack(environmentId: string, request: StackGitImportRequest): Promise<StackGitImportReview> {
		return this.handleResponse(this.api.post(`/agents/${environmentId}/gitops/stack-source/review`, request));
	}

	async importStackSource(environmentId: string, request: StackGitImportRequest): Promise<SwarmStackSource> {
		return this.handleResponse(this.api.post(`/agents/${environmentId}/gitops/stack-source`, request));
	}

	async createStackSource(
		name: string,
		request: Pick<SwarmStackSource, SwarmStackSourceWritable>,
		environmentId: string,
		serviceSource?: boolean
	): Promise<SwarmStackSource> {
		try {
			return await this.handleResponse(
				this.api.post(`/agents/${environmentId}/swarm/stacks/${encodeURIComponent(name)}/source`, request, {
					suppressAccessDeniedToast: true,
					params: { serviceSource }
				})
			);
		} catch (error) {
			if (!(error instanceof APIError)) throw error;
			const status = error.response?.status;
			if (status !== 403 && status !== 404 && status !== 405) throw error;
			// Older managers deny methods absent from their proxy permission map.
			const { data: operation } = await tryCatch(
				(async () => {
					const response = await fetch('/api/openapi.json', { signal: AbortSignal.timeout(2500) });
					if (!response.ok) return undefined;
					const schema = (await response.json()) as {
						paths?: Record<string, { get?: unknown; patch?: unknown; post?: unknown }>;
					};
					return schema.paths?.['/agents/{id}/swarm/stacks/{name}/source'];
				})()
			);
			if (operation?.get && operation.patch && !operation.post) {
				throw new Error(m.swarm_stack_save_backend_unsupported(), { cause: error });
			}
			// Let the form report a genuine permission rejection once.
			if (status === 403) throw new Error(error.message, { cause: error });
			throw error;
		}
	}

	async updateStackSource(
		name: string,
		request: SwarmStackSourceUpdate,
		environmentId: string,
		serviceSource?: boolean
	): Promise<SwarmStackSource> {
		return this.handleResponse(
			this.api.patch(`/agents/${environmentId}/swarm/stacks/${encodeURIComponent(name)}/source`, request, {
				params: { serviceSource }
			})
		);
	}

	async removeStack(name: string, environmentId: string, serviceSource?: boolean): Promise<void> {
		await this.handleResponse(
			this.api.delete(`/agents/${environmentId}/swarm/stacks/${encodeURIComponent(name)}`, { params: { serviceSource } })
		);
	}

	async upStack(name: string, environmentId: string, serviceSource?: boolean): Promise<void> {
		await this.handleResponse(
			this.api.post(`/agents/${environmentId}/swarm/stacks/${encodeURIComponent(name)}/up`, undefined, {
				params: { serviceSource }
			})
		);
	}

	async downStack(name: string, environmentId: string, serviceSource?: boolean): Promise<void> {
		await this.handleResponse(
			this.api.post(`/agents/${environmentId}/swarm/stacks/${encodeURIComponent(name)}/down`, undefined, {
				params: { serviceSource }
			})
		);
	}

	async getStackServices(
		name: string,
		options: SearchPaginationSortRequest | undefined,
		environmentId: string,
		config?: APIRequestConfig
	): Promise<SwarmServicesPaginatedResponse> {
		const params = transformPaginationParams(options);
		const res = await this.api.get(`/agents/${environmentId}/swarm/stacks/${name}/services`, { ...config, params });
		return res.data;
	}

	async getStackTasks(
		name: string,
		options: SearchPaginationSortRequest | undefined,
		environmentId: string,
		config?: APIRequestConfig
	): Promise<SwarmTasksPaginatedResponse> {
		const params = transformPaginationParams(options);
		const res = await this.api.get(`/agents/${environmentId}/swarm/stacks/${name}/tasks`, { ...config, params });
		return res.data;
	}

	async renderStackConfig(
		request: SwarmStackRenderConfigRequest,
		environmentId: string
	): Promise<SwarmStackRenderConfigResponse> {
		return this.handleResponse(this.api.post(`/agents/${environmentId}/swarm/stacks/config/render`, request));
	}

	async getSwarmInfo(environmentId: string): Promise<SwarmInfo> {
		return this.handleResponse(this.api.get(`/agents/${environmentId}/swarm/info`));
	}

	async getSwarmStatus(environmentId: string, config?: APIRequestConfig): Promise<SwarmRuntimeStatus> {
		return this.handleResponse(this.api.get(`/agents/${environmentId}/swarm/status`, config));
	}

	async initSwarm(request: SwarmInitRequest, environmentId: string): Promise<SwarmInitResponse> {
		return this.handleResponse(this.api.post(`/agents/${environmentId}/swarm/init`, request));
	}

	async joinSwarm(request: SwarmJoinRequest, environmentId: string): Promise<void> {
		await this.handleResponse(this.api.post(`/agents/${environmentId}/swarm/join`, request));
	}

	async getSwarmJoinCandidates(environmentId: string, config?: APIRequestConfig): Promise<SwarmJoinCandidate[]> {
		return this.handleResponse(this.api.get(`/agents/${environmentId}/swarm/join/candidates`, config));
	}

	async joinEnvironments(request: SwarmJoinEnvironmentsRequest, environmentId: string): Promise<SwarmJoinEnvironmentsResponse> {
		return this.handleResponse(this.api.post(`/agents/${environmentId}/swarm/join/agents`, request));
	}

	async leaveSwarm(request: SwarmLeaveRequest, environmentId: string): Promise<void> {
		await this.handleResponse(this.api.post(`/agents/${environmentId}/swarm/leave`, request));
	}

	async unlockSwarm(request: SwarmUnlockRequest, environmentId: string): Promise<void> {
		await this.handleResponse(this.api.post(`/agents/${environmentId}/swarm/unlock`, request));
	}

	async getSwarmUnlockKey(environmentId: string): Promise<SwarmUnlockKeyResponse> {
		return this.handleResponse(this.api.get(`/agents/${environmentId}/swarm/unlock/key`));
	}

	async getSwarmJoinTokens(environmentId: string): Promise<SwarmJoinTokensResponse> {
		return this.handleResponse(this.api.get(`/agents/${environmentId}/swarm/join/tokens`));
	}

	async rotateSwarmJoinTokens(request: SwarmRotateJoinTokensRequest = {}, environmentId: string): Promise<void> {
		await this.handleResponse(
			this.api.post(`/agents/${environmentId}/swarm/join/tokens`, request, { params: { action: 'rotate' } })
		);
	}

	async updateSwarmSpec(request: SwarmUpdateRequest, environmentId: string): Promise<void> {
		await this.handleResponse(this.api.put(`/agents/${environmentId}/swarm/spec`, request));
	}

	async getKvItems(
		kind: SwarmKvKind,
		options: SearchPaginationSortRequest | undefined,
		environmentId: string,
		config?: APIRequestConfig
	): Promise<Paginated<SwarmKvSummary>> {
		const res = await this.api.get(`/agents/${environmentId}/swarm/${kind}`, {
			...config,
			params: transformPaginationParams(options)
		});
		return res.data;
	}

	async getKvItem(kind: SwarmKvKind, id: string, environmentId: string): Promise<SwarmKvSummary> {
		return this.handleResponse(this.api.get(`/agents/${environmentId}/swarm/${kind}/${encodeURIComponent(id)}`));
	}

	async createKvItem(kind: SwarmKvKind, request: SwarmKvCreateRequest, environmentId: string): Promise<SwarmKvSummary> {
		return this.handleResponse(this.api.post(`/agents/${environmentId}/swarm/${kind}`, request));
	}

	async updateKvItem(
		kind: SwarmKvKind,
		id: string,
		request: SwarmKvUpdateRequest,
		environmentId: string
	): Promise<SwarmKvSummary> {
		return this.handleResponse(this.api.put(`/agents/${environmentId}/swarm/${kind}/${encodeURIComponent(id)}`, request));
	}

	async removeKvItem(kind: SwarmKvKind, id: string, environmentId: string): Promise<void> {
		await this.handleResponse(this.api.delete(`/agents/${environmentId}/swarm/${kind}/${encodeURIComponent(id)}`));
	}
}

export const swarmService = new SwarmService();
