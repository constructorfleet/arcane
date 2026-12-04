<script lang="ts">
	import { goto } from '$app/navigation';
	import { resolve } from '$app/paths';
	import { page } from '$app/state';
	import { createQuery, useQueryClient } from '@tanstack/svelte-query';
	import { mode } from 'mode-watcher';
	import { watch } from 'runed';
	import { onMount, tick } from 'svelte';
	import { toast } from 'svelte-sonner';
	import { parse as parseYaml } from 'yaml';

	import type { ActionButton } from '#lib/components/action-button-group/types.js';
	import ActionButtons from '#lib/components/action-buttons.svelte';
	import IconImage from '#lib/components/icon-image.svelte';
	import { DetailSection, KeyValueCard, KeyValueGrid } from '#lib/components/resource-detail/index.js';
	import RawInspect from '#lib/components/resource-detail/raw-inspect.svelte';
	import ResourceNotFound from '#lib/components/resource-not-found.svelte';
	import SwarmPlacement from '#lib/components/swarm/swarm-placement.svelte';
	import { Badge } from '#lib/components/ui/badge/index.js';
	import * as Tabs from '#lib/components/ui/tabs/index.js';
	import { useUrlTab } from '#lib/hooks/use-url-tab.svelte.js';
	import {
		VolumesIcon,
		NetworksIcon,
		ConsoleIcon,
		ContainersIcon,
		CodeIcon,
		InspectIcon,
		HealthIcon,
		LayoutListIcon,
		EditIcon,
		OverviewIcon,
		LogsIcon,
		MetricsIcon,
		ConfigurationIcon
	} from '#lib/icons/index.js';
	import TabbedPageLayout from '#lib/layouts/tabbed-page-layout.svelte';
	import { m } from '#lib/paraglide/messages.js';
	import { containerOwnershipQuery, containerDetailQuery } from '#lib/query/containers.js';
	import { projectDetailQuery } from '#lib/query/projects.js';
	import { queryKeys } from '#lib/query/query-keys.js';
	import { APIError } from '#lib/services/api-service.js';
	import { containerService } from '#lib/services/container-service.js';
	import { projectService } from '#lib/services/project-service.js';
	import { projectWorkspaceService } from '#lib/services/project-workspace-service.js';
	import { activityStore } from '#lib/stores/activity.store.svelte.js';
	import type { ContainerDetails, ContainerNetworkSettings, ContainerStats as ContainerStatsType } from '#lib/types/container.js';
	import type { ProjectIncludeFile } from '#lib/types/project.js';
	import { extractApiErrorMessage } from '#lib/utils/api.js';
	import { hasPermission, isGlobalAdmin } from '#lib/utils/auth.js';
	import { runContainerLifecycleAction, confirmAndUpdateContainer } from '#lib/utils/container-actions.js';
	import { isAutoUpdateLabelDisabled } from '#lib/utils/container-auto-update.js';
	import { createContainerUpdateActivityTracker } from '#lib/utils/container-update-activities.js';
	import { calculateMemoryUsage, getCustomHostname, getThemedIconUrl } from '#lib/utils/docker.js';
	import { environmentHref, listScopes } from '#lib/utils/environments.js';
	import { bytes } from '#lib/utils/formatting.js';
	import { blockedUpdateTitle } from '#lib/utils/image-updates.js';
	import { quadletUnitHref } from '#lib/utils/podman.js';
	import { resourceDetailHref } from '#lib/utils/resource-navigation.js';
	import { tryCatch } from '#lib/utils/try-catch.js';

	import ContainerComposePanel from '../components/container-compose-panel.svelte';
	import ContainerConfiguration from '../components/container-configuration.svelte';
	import ContainerDetailStatsSync from '../components/container-detail-stats-sync.svelte';
	import ContainerHealthcheck from '../components/container-healthcheck.svelte';
	import ContainerLogsPanel from '../components/container-logs-panel.svelte';
	import ContainerNetwork from '../components/container-network.svelte';
	import ContainerOverview from '../components/container-overview.svelte';
	import ContainerProcesses from '../components/container-processes.svelte';
	import ContainerStats from '../components/container-stats.svelte';
	import ContainerStorage from '../components/container-storage.svelte';
	import KillContainerDialog from '../components/kill-container-dialog.svelte';
	import { getContainerStatusLabel, getStateBadgeVariant } from '../container-table.helpers';
	let { data } = $props();
	const queryClient = useQueryClient();
	const containerQuery = createQuery(() => ({
		...containerDetailQuery(data.envId, data.container.id),
		initialData: data.container,
		refetchOnMount: (query) => query.state.isInvalidated
	}));
	const container = $derived(
		containerQuery.error instanceof APIError && containerQuery.error.status === 404 ? undefined : containerQuery.data
	);
	let stats = $state(null as ContainerStatsType | null);

	let autoScrollLogs = $state(true);
	let hasInitialStatsLoaded = $state(false);
	let statsError = $state(false);

	// Auto-update: the Docker label controls the state when set (not toggleable via UI).
	// The status itself comes from the container response; older agents omit it.
	const autoUpdateLabelControlled = $derived(isAutoUpdateLabelDisabled(container?.labels));
	const autoUpdateStatusAvailable = $derived(typeof container?.autoUpdateEnabled === 'boolean');
	const autoUpdateEnabled = $derived(container?.autoUpdateEnabled === true);

	async function refreshContainerDetails() {
		const [, result] = await Promise.all([
			queryClient.invalidateQueries({ queryKey: queryKeys.containers.all }),
			containerQuery.refetch()
		]);
		if (result.error) {
			toast.error(m.common_refresh_failed({ resource: m.containers() }), {
				description: extractApiErrorMessage(result.error)
			});
		}
	}

	const containerDisplayName = $derived(container?.name || m.common_not_found_title({ resource: m.containers() }));
	const containerIconUrl = $derived(getThemedIconUrl(container, mode.current));

	const calculateCPUPercent = (statsData: ContainerStatsType | null): number => {
		if (!statsData || !statsData.cpu_stats || !statsData.precpu_stats) {
			return 0;
		}

		const cpuDelta = statsData.cpu_stats.cpu_usage.total_usage - (statsData.precpu_stats.cpu_usage?.total_usage || 0);
		const systemDelta = statsData.cpu_stats.system_cpu_usage - (statsData.precpu_stats.system_cpu_usage || 0);

		if (systemDelta > 0 && cpuDelta > 0) {
			const cpuPercent = (cpuDelta / systemDelta) * 100.0;
			return Math.min(Math.max(cpuPercent, 0), 100);
		}
		return 0;
	};

	const cpuUsagePercent = $derived(calculateCPUPercent(stats));

	const cpuLimit = $derived.by(() => {
		if (container?.hostConfig?.nanoCpus) {
			return container.hostConfig.nanoCpus / 1e9;
		}
		return stats?.cpu_stats?.online_cpus || 0;
	});
	const memoryUsageBytes = $derived(calculateMemoryUsage(stats));
	const memoryLimitBytes = $derived(stats?.memory_stats?.limit || 0);
	const memoryUsageFormatted = $derived(bytes.format(memoryUsageBytes || 0) || '0 B');
	const memoryLimitFormatted = $derived(bytes.format(memoryLimitBytes || 0) || '0 B');
	const memoryUsagePercent = $derived(memoryLimitBytes > 0 ? (memoryUsageBytes / memoryLimitBytes) * 100 : 0);

	const getPrimaryIpAddress = (networkSettings: ContainerNetworkSettings | undefined | null): string => {
		if (!networkSettings?.networks) return 'N/A';

		for (const networkName in networkSettings.networks) {
			const net = networkSettings.networks[networkName];
			if (net?.ipAddress) return net.ipAddress;
		}
		return 'N/A';
	};

	const primaryIpAddress = $derived(getPrimaryIpAddress(container?.networkSettings));

	const hasEnvVars = $derived(!!(container?.config?.env && container.config.env.length > 0));
	const hasPorts = $derived(!!(container?.ports && container.ports.length > 0));
	const hasLabels = $derived(!!(container?.labels && Object.keys(container.labels).length > 0));
	const showConfiguration = $derived(hasEnvVars || hasLabels);

	const hasNetworks = $derived(
		!!(container?.networkSettings?.networks && Object.keys(container.networkSettings.networks).length > 0)
	);
	// A container with a hostname but no networks or ports still has something to show here.
	const hasCustomHostname = $derived(!!(container && getCustomHostname(container)));
	const showNetworkTab = $derived(hasNetworks || hasPorts || hasCustomHostname);
	const hasMounts = $derived(!!(container?.mounts && container.mounts.length > 0));
	const currentEnvId = $derived(data.envId);
	const canViewLogs = $derived(hasPermission('containers:logs', currentEnvId));
	const canExecShell = $derived(hasPermission('containers:exec', currentEnvId));
	const canPauseContainer = $derived(hasPermission('containers:pause', currentEnvId));
	const canKillContainer = $derived(hasPermission('containers:kill', currentEnvId));
	const containerStatus = $derived(container?.state?.status ?? '');
	const isContainerRunning = $derived(containerStatus === 'running' || !!container?.state?.running);
	const isContainerPaused = $derived(containerStatus === 'paused');

	let killDialogOpen = $state(false);
	let lifecycleStatus = $state<'pausing' | 'unpausing' | ''>('');
	const isLifecycleActionPending = $derived(lifecycleStatus !== '');

	// The details response carries the stored check for this container's current
	// policy; an older agent that omits it reports no status rather than "up to date".
	const updateInfo = $derived(hasPermission('image-updates:read', currentEnvId) ? (container?.updateInfo ?? null) : null);
	const blockedTitle = $derived(blockedUpdateTitle(updateInfo));
	let updateLoading = $state(false);
	let updateViewMounted = false;
	const updateActivities = createContainerUpdateActivityTracker(
		() => [currentEnvId],
		() => {
			void refreshAfterUpdate();
		},
		() => data.container?.id ?? ''
	);

	onMount(() => {
		updateViewMounted = true;
		const unsubscribe = activityStore.subscribeActivities(updateActivities.observe);
		return () => {
			updateViewMounted = false;
			unsubscribe();
		};
	});

	async function refreshAfterUpdate() {
		const environmentId = currentEnvId;
		const containerId = data.container?.id;
		if (!updateViewMounted || !containerId) return;
		const result = await tryCatch(containerService.getContainerForEnvironment(environmentId, containerId));
		if (!updateViewMounted || environmentId !== currentEnvId || containerId !== data.container?.id) return;
		if (result.error instanceof APIError && result.error.status === 404) {
			await Promise.all(
				listScopes([environmentId]).map((scope) =>
					queryClient.invalidateQueries({ queryKey: queryKeys.containers.listPrefix(scope) })
				)
			);
			if (!updateViewMounted || environmentId !== currentEnvId || containerId !== data.container?.id) return;
			await goto(resolve('/(app)/containers'));
			return;
		}
		if (result.error !== null) {
			toast.error(m.common_refresh_failed({ resource: m.containers() }), {
				description: extractApiErrorMessage(result.error)
			});
			return;
		}
		await Promise.all([
			...listScopes([environmentId]).flatMap((scope) => [
				queryClient.invalidateQueries({ queryKey: queryKeys.containers.listPrefix(scope) }),
				queryClient.invalidateQueries({ queryKey: queryKeys.projects.listPrefix(scope) })
			]),
			queryClient.invalidateQueries({ queryKey: queryKeys.containers.detail(environmentId, containerId) }),
			queryClient.invalidateQueries({ queryKey: queryKeys.projects.environment(environmentId) })
		]);
	}

	function handleUpdateContainer() {
		if (!container) return;
		confirmAndUpdateContainer({
			containerId: container.id,
			containerName: containerDisplayName,
			environmentId: currentEnvId,
			setLoading: (loading) => {
				updateLoading = loading;
			},
			onRefresh: refreshAfterUpdate,
			onAccepted: (activity) => {
				if (updateViewMounted) updateActivities.accept(activity);
			}
		});
	}

	async function handlePauseContainer() {
		if (!container || isLifecycleActionPending) return;
		await runContainerLifecycleAction({
			action: 'pause',
			containerId: container.id,
			environmentId: currentEnvId,
			setStatus: (status) => {
				lifecycleStatus = status === 'pausing' ? status : '';
			},
			onRefresh: refreshContainerDetails
		});
	}

	async function handleUnpauseContainer() {
		if (!container || isLifecycleActionPending) return;
		await runContainerLifecycleAction({
			action: 'unpause',
			containerId: container.id,
			environmentId: currentEnvId,
			setStatus: (status) => {
				lifecycleStatus = status === 'unpausing' ? status : '';
			},
			onRefresh: refreshContainerDetails
		});
	}
	const showStats = $derived(!!container?.state?.running);
	const showShell = $derived(!!container?.state?.running && canExecShell);
	const hasHealthcheck = $derived(
		!!(container?.config?.healthcheck?.test && container.config.healthcheck.test.length > 0) || !!container?.state?.health
	);

	const composeInfo = $derived(container?.composeInfo ?? null);
	const adoptedSource = $derived(container?.adoptedSource);
	const composeProjectName = $derived(composeInfo?.projectName ?? '');
	const projectNameRequest = $derived({ filters: { name: composeProjectName }, pagination: { page: 1, limit: 1 } });
	const projectSearchRequest = $derived({ search: composeProjectName, pagination: { page: 1, limit: 100 } });
	const projectNameQuery = createQuery(() => ({
		queryKey: queryKeys.projects.list(currentEnvId, projectNameRequest),
		queryFn: () => projectService.getProjectsForEnvironment(currentEnvId, projectNameRequest),
		enabled: !!composeProjectName
	}));
	const projectSearchQuery = createQuery(() => ({
		queryKey: queryKeys.projects.list(currentEnvId, projectSearchRequest),
		queryFn: () => projectService.getProjectsForEnvironment(currentEnvId, projectSearchRequest),
		enabled: projectNameQuery.isSuccess && !projectNameQuery.data.data.some((p) => p.name === composeProjectName)
	}));
	const matchedProjectId = $derived(
		adoptedSource?.projectId ??
			[...(projectNameQuery.data?.data ?? []), ...(projectSearchQuery.data?.data ?? [])].find(
				(p) => p.name === composeProjectName
			)?.id ??
			''
	);
	const projectQuery = createQuery(() => ({
		...projectDetailQuery(currentEnvId, matchedProjectId),
		enabled: !!matchedProjectId && hasPermission('projects:read', currentEnvId)
	}));
	const project = $derived(projectQuery.data ?? null);
	const canUpdateContainer = $derived(!!project?.composeContent && hasPermission('image-updates:apply', currentEnvId));
	const projectPending = $derived(
		(!!composeProjectName && (projectNameQuery.isPending || (projectSearchQuery.isEnabled && projectSearchQuery.isPending))) ||
			(projectQuery.isEnabled && projectQuery.isPending)
	);
	watch(
		() => projectNameQuery.error ?? projectSearchQuery.error ?? projectQuery.error,
		(error) => {
			if (error) {
				toast.error(m.common_load_failed({ resource: m.resource_project() }), {
					description: extractApiErrorMessage(error)
				});
			}
		}
	);
	const swarmServiceId = $derived(container?.labels?.['com.docker.swarm.service.id'] ?? '');
	const ownership = createQuery(() => ({
		...containerOwnershipQuery({ environmentId: currentEnvId, containerId: container?.id ?? '' }),
		enabled: !!swarmServiceId
	}));

	const quadletHref = $derived(quadletUnitHref(container?.labels, currentEnvId));
	let adoptingCompose = $state(false);
	async function adoptComposeSource() {
		if (adoptingCompose || !container) return;
		const environmentId = currentEnvId;
		adoptingCompose = true;
		const result = await tryCatch(projectService.adoptComposeContainer(environmentId, container.id));
		adoptingCompose = false;
		if (result.error !== null) {
			toast.error(extractApiErrorMessage(result.error));
			return;
		}
		await goto(
			resourceDetailHref(
				resolve(`/(app)/projects/[projectId]?tab=compose&env=${encodeURIComponent(currentEnvId)}`, {
					projectId: result.data.id
				})
			),
			{ refreshAll: true }
		);
	}

	const composeServiceName = $derived(adoptedSource?.serviceName ?? composeInfo?.serviceName ?? '');
	const rootComposeFilename = $derived.by(() => {
		const cf = composeInfo?.configFiles;
		if (!cf) return 'compose.yml';
		const first = cf.split(',')[0]?.trim() ?? '';
		return first.split('/').pop() || 'compose.yml';
	});

	// Include file content is lazy-loaded, so fetch it from Project Workspace on
	// demand and stop as soon as the service is found.
	const hasServiceInContent = (content: string, serviceName: string): boolean => {
		try {
			const parsed = parseYaml(content) as Record<string, unknown> | null;
			return !!(parsed?.['services'] && (parsed['services'] as Record<string, unknown>)[serviceName]);
		} catch {
			return false;
		}
	};

	async function resolveServiceComposeSource(
		projectId: string,
		composeContent: string | undefined,
		includeFiles: ProjectIncludeFile[] | undefined,
		svcName: string
	): Promise<{ includeFile: ProjectIncludeFile | null } | null> {
		if (!projectId || !svcName) return null;

		if (composeContent && hasServiceInContent(composeContent, svcName)) {
			return { includeFile: null };
		}

		const includes = includeFiles ?? [];
		if (includes.length === 0) return null;

		const envId = currentEnvId;

		for (const f of includes) {
			if (f.content && hasServiceInContent(f.content, svcName)) {
				return { includeFile: f };
			}
			const sourceResult = await tryCatch(
				(async () => {
					const loaded = await projectWorkspaceService.getWorkspaceFile(projectId, f.relativePath, envId);
					if (loaded?.content && hasServiceInContent(loaded.content, svcName)) {
						return { includeFile: { ...f, content: loaded.content } };
					}
				})()
			);
			if (sourceResult.error === null && sourceResult.data) return sourceResult.data;
		}
		return null;
	}

	const projectId = $derived(project?.id ?? '');
	const projectComposeContent = $derived(project?.composeContent);
	const projectIncludeFiles = $derived(project?.includeFiles);
	const serviceComposeSourcePromise = $derived(
		resolveServiceComposeSource(projectId, projectComposeContent, projectIncludeFiles, composeServiceName)
	);

	const showComposeTab = $derived(!!(composeInfo || adoptedSource) && !!project);

	const urlTab = useUrlTab({
		ready: () => !projectPending,
		tabs: () => [
			{ value: 'overview', label: m.common_overview(), icon: OverviewIcon },
			{ value: 'stats', label: m.containers_nav_metrics(), icon: MetricsIcon, visible: showStats },
			{ value: 'processes', label: m.containers_processes_title(), icon: LayoutListIcon },
			{ value: 'logs', label: m.common_logs(), icon: LogsIcon, visible: canViewLogs },
			{ value: 'shell', label: m.common_shell(), icon: ConsoleIcon, visible: showShell },
			{ value: 'healthcheck', label: m.containers_nav_healthcheck(), icon: HealthIcon, visible: hasHealthcheck },
			{ value: 'config', label: m.common_configuration(), icon: ConfigurationIcon, visible: showConfiguration },
			{ value: 'network', label: m.resource_networks_cap(), icon: NetworksIcon, visible: showNetworkTab },
			{ value: 'storage', label: m.storage(), icon: VolumesIcon, visible: hasMounts },
			{ value: 'compose', label: m.compose(), icon: CodeIcon, visible: showComposeTab },
			{ value: 'inspect', label: m.common_inspect(), icon: InspectIcon }
		],
		defaultTab: () => 'overview'
	});
	const activeTab = $derived(urlTab.value);

	function onTabChange(value: string) {
		urlTab.select(value);
	}

	async function navigateToNetworkPortMappings() {
		if (!showNetworkTab) return;

		urlTab.select('network');
		await tick();

		requestAnimationFrame(() => {
			document.getElementById('container-port-mappings')?.scrollIntoView({ behavior: 'smooth', block: 'start' });
		});
	}

	const backUrl = $derived.by(() => {
		const from = page.url.searchParams.get('from');
		const projectId = page.url.searchParams.get('projectId');

		if (from === 'project' && projectId) {
			return environmentHref(`/projects/${projectId}`, currentEnvId);
		}

		return '/containers';
	});

	const containerExtraActions = $derived.by((): ActionButton[] => {
		if (!container) return [];
		const list: ActionButton[] = [];
		if (swarmServiceId && ownership.data) {
			const manager = ownership.data.manager.id;
			if (hasPermission('swarm-services:read', manager) && hasPermission('swarm-stacks:read', manager)) {
				list.push({
					id: 'edit',
					action: 'edit',
					label: m.common_edit(),
					icon: EditIcon,
					group: 'manage',
					onclick: () =>
						goto(
							resourceDetailHref(
								environmentHref(resolve('/(app)/swarm/services/[serviceId]', { serviceId: swarmServiceId }), manager)
							),
							{
								state: { swarmServiceAction: 'edit' }
							}
						)
				});
			}
		} else if (project?.composeContent && hasPermission('projects:update', currentEnvId)) {
			list.push({
				id: 'edit',
				action: 'edit',
				label: m.common_edit(),
				icon: EditIcon,
				group: 'manage',
				onclick: () =>
					goto(
						resourceDetailHref(
							resolve(`/(app)/projects/[projectId]?tab=compose&env=${encodeURIComponent(currentEnvId)}`, {
								projectId: project.id
							})
						)
					)
			});
		} else if (
			!swarmServiceId &&
			composeInfo?.workingDir &&
			composeInfo.configFiles &&
			!project &&
			!projectPending &&
			currentEnvId === '0' &&
			isGlobalAdmin()
		) {
			list.push({
				id: 'adopt-compose-source',
				action: 'edit',
				label: m.compose_adopt_source(),
				icon: EditIcon,
				group: 'manage',
				loading: adoptingCompose,
				onclick: adoptComposeSource
			});
		} else if (
			!swarmServiceId &&
			!adoptedSource &&
			!projectPending &&
			!container.redeployDisabled &&
			hasPermission('projects:create', currentEnvId) &&
			hasPermission('containers:read', currentEnvId)
		) {
			list.push({
				id: 'adopt',
				action: 'edit',
				label: m.swarm_adopt(),
				icon: EditIcon,
				group: 'manage',
				onclick: () =>
					goto(
						resourceDetailHref(
							resolve(
								`/(app)/projects/new?fromContainers=${encodeURIComponent(container.id)}&fromEnv=${encodeURIComponent(currentEnvId)}`
							)
						)
					)
			});
		}
		if (canUpdateContainer && updateInfo?.hasUpdate) {
			list.push({
				id: 'update',
				action: 'update',
				label: m.update_container(),
				group: 'manage',
				loading: updateLoading,
				onclick: handleUpdateContainer
			});
		}
		if (canPauseContainer && (isContainerPaused || isContainerRunning)) {
			list.push({
				id: 'pause',
				action: isContainerPaused ? 'unpause' : 'pause',
				label: isContainerPaused ? m.common_unpause() : m.common_pause(),
				group: 'lifecycle',
				loading: lifecycleStatus !== '',
				disabled: isLifecycleActionPending,
				onclick: isContainerPaused ? handleUnpauseContainer : handlePauseContainer
			});
		}
		if (canKillContainer && (isContainerRunning || isContainerPaused)) {
			list.push({
				id: 'kill',
				action: 'kill',
				label: m.common_kill(),
				group: 'danger',
				destructive: true,
				disabled: isLifecycleActionPending,
				onclick: () => (killDialogOpen = true)
			});
		}
		return list;
	});
</script>

{#snippet containerHeader(container: ContainerDetails)}
	<div class="flex min-h-9 min-w-0 items-center gap-2">
		<IconImage
			src={containerIconUrl}
			alt={containerDisplayName}
			fallback={ContainersIcon}
			class="size-5"
			containerClass="size-9 shrink-0"
		/>
		<h1 class="min-w-0 truncate font-semibold" title={containerDisplayName}>{containerDisplayName}</h1>
		{#if container?.state}
			<Badge variant={getStateBadgeVariant(container.state.status)} minWidth="20"
				>{getContainerStatusLabel(container.state.status)}</Badge
			>
		{/if}
		{#if blockedTitle}
			<Badge variant="amber" minWidth="20" title={blockedTitle}>{m.blocked()}</Badge>
		{:else if updateInfo?.hasUpdate}
			<Badge variant="amber" minWidth="20">{m.sidebar_update_available()}</Badge>
		{/if}
	</div>
{/snippet}

{#snippet containerComposeTab()}
	{#await serviceComposeSourcePromise then serviceComposeSource}
		{#if project && serviceComposeSource}
			<Tabs.Content value="compose" class="h-full min-h-0">
				{#key `${currentEnvId}:${project?.id}-${serviceComposeSource?.includeFile?.relativePath ?? 'root'}`}
					<ContainerComposePanel
						{project}
						environmentId={currentEnvId}
						includeFile={serviceComposeSource.includeFile}
						rootFilename={rootComposeFilename}
					/>
				{/key}
			</Tabs.Content>
		{/if}
	{/await}
{/snippet}

{#snippet containerOwnership()}
	{#if swarmServiceId}<DetailSection title={m.stack_resources()}
			><KeyValueGrid>
				<KeyValueCard label={m.swarm_service()} valueFormat="custom"
					>{#if ownership.data}{#if hasPermission('swarm-services:read', ownership.data.manager.id)}<a
								class="text-primary-text hover:underline"
								href={resourceDetailHref(
									environmentHref(
										`${resolve('/(app)/swarm/services/[serviceId]', { serviceId: swarmServiceId })}?cluster=${encodeURIComponent(ownership.data.manager.clusterId)}`,
										ownership.data.manager.id
									)
								)}>{ownership.data.serviceName}</a
							>{:else}<span>{ownership.data.serviceName}</span>{/if}{:else}<span role="status"
							>{ownership.isFetching ? m.common_loading() : m.common_unavailable()}</span
						>{/if}</KeyValueCard
				>
				{#if ownership.data?.stackName}<KeyValueCard label={m.swarm_stack()} valueFormat="custom"
						>{#if hasPermission('swarm-stacks:read', ownership.data.manager.id)}<a
								class="text-primary-text hover:underline"
								href={resourceDetailHref(
									environmentHref(
										`${resolve('/(app)/swarm/stacks/[name]', { name: ownership.data.stackName })}?cluster=${encodeURIComponent(ownership.data.manager.clusterId)}`,
										ownership.data.manager.id
									)
								)}>{ownership.data.stackName}</a
							>{:else}<span>{ownership.data.stackName}</span>{/if}</KeyValueCard
					>{/if}
			</KeyValueGrid>
			{#if ownership.data?.placement.constraints?.length || ownership.data?.placement.max_replicas_per_node !== undefined}
				<SwarmPlacement value={ownership.data.placement} />
			{/if}
		</DetailSection>{/if}
	{#if project || quadletHref}<DetailSection title={m.linked_resources()}
			><KeyValueGrid
				>{#if project}<KeyValueCard label={m.projects_title()} valueFormat="custom"
						><a
							class="text-primary-text hover:underline"
							href={resourceDetailHref(environmentHref(`/projects/${project.id}`, currentEnvId))}>{project.name}</a
						></KeyValueCard
					>{/if}{#if quadletHref}<KeyValueCard label={m.podman_managed_by_quadlet()} valueFormat="custom"
						><a class="text-primary-text hover:underline" href={quadletHref}>{m.podman_managed_by_quadlet()}</a></KeyValueCard
					>{/if}</KeyValueGrid
			></DetailSection
		>{/if}
{/snippet}

{#snippet containerTabs(container: ContainerDetails, activeTab: string)}
	<Tabs.Content value="overview" layout="panel">
		<ContainerOverview
			{container}
			linkedResources={containerOwnership}
			environmentId={currentEnvId}
			{primaryIpAddress}
			{autoUpdateEnabled}
			{autoUpdateLabelControlled}
			{autoUpdateStatusAvailable}
			onAutoUpdateChange={refreshContainerDetails}
			onViewPortMappings={showNetworkTab ? navigateToNetworkPortMappings : undefined}
			onViewStorage={hasMounts ? () => onTabChange('storage') : undefined}
			onViewNetworks={showNetworkTab ? () => onTabChange('network') : undefined}
		/>
	</Tabs.Content>

	{#if showStats}
		<Tabs.Content value="stats" layout="panel">
			{#if activeTab === 'stats'}
				<ContainerStats
					{container}
					{stats}
					{cpuUsagePercent}
					{cpuLimit}
					{memoryUsageFormatted}
					{memoryLimitFormatted}
					{memoryUsagePercent}
					loading={!hasInitialStatsLoaded}
					streamError={statsError}
				/>
			{/if}
		</Tabs.Content>
	{/if}

	<Tabs.Content value="processes" layout="table">
		{#if activeTab === 'processes'}
			<ContainerProcesses containerId={container.id} environmentId={currentEnvId} status={containerStatus} />
		{/if}
	</Tabs.Content>

	<Tabs.Content value="logs" class="h-full">
		{#if activeTab === 'logs'}
			{#key `${currentEnvId}:${container?.id}`}
				<ContainerLogsPanel containerId={container?.id} environmentId={currentEnvId} bind:autoScroll={autoScrollLogs} />
			{/key}
		{/if}
	</Tabs.Content>

	{#if showShell}
		<Tabs.Content value="shell" class="h-full">
			{#if activeTab === 'shell'}
				{#await import('../components/container-shell.svelte') then { default: ContainerShell }}
					<ContainerShell
						containerId={container?.id}
						environmentId={currentEnvId}
						labels={container?.labels}
						name={container?.name}
					/>
				{/await}
			{/if}
		</Tabs.Content>
	{/if}

	{#if hasHealthcheck}
		<Tabs.Content value="healthcheck">
			<ContainerHealthcheck {container} />
		</Tabs.Content>
	{/if}

	{#if showConfiguration}
		<Tabs.Content value="config">
			<ContainerConfiguration {container} {hasEnvVars} {hasLabels} />
		</Tabs.Content>
	{/if}

	{#if showNetworkTab}
		<Tabs.Content value="network">
			<ContainerNetwork {container} environmentId={currentEnvId} />
		</Tabs.Content>
	{/if}

	{#if hasMounts}
		<Tabs.Content value="storage">
			<ContainerStorage {container} environmentId={currentEnvId} />
		</Tabs.Content>
	{/if}

	{@render containerComposeTab()}

	<Tabs.Content value="inspect" class="h-full">
		<RawInspect data={container} description={m.containers_inspect_description()} />
	</Tabs.Content>
{/snippet}

{#if container}
	{#key `${currentEnvId}:${container.id}`}
		<ContainerDetailStatsSync
			containerId={container.id}
			environmentId={currentEnvId}
			enabled={activeTab === 'stats' && !!container.state?.running}
			bind:stats
			bind:hasInitialStatsLoaded
			bind:statsError
		/>
	{/key}

	<TabbedPageLayout {backUrl} backLabel={m.common_back()} tabItems={urlTab.items} selectedTab={activeTab} {onTabChange}>
		{#snippet headerInfo()}
			{@render containerHeader(container)}
		{/snippet}

		{#snippet headerActions()}
			<ActionButtons
				id={container.id}
				environmentId={currentEnvId}
				name={containerDisplayName}
				type="container"
				itemState={container.state?.running ? 'running' : 'stopped'}
				disableRedeploy={!!container.redeployDisabled}
				extraActions={containerExtraActions}
				onActionComplete={refreshContainerDetails}
			/>
		{/snippet}

		{#snippet tabContent(activeTab)}
			{@render containerTabs(container, activeTab)}
		{/snippet}
	</TabbedPageLayout>

	{#if killDialogOpen && canKillContainer && (isContainerRunning || isContainerPaused)}
		<KillContainerDialog
			containerId={container.id}
			containerName={containerDisplayName}
			environmentId={currentEnvId}
			onClose={() => (killDialogOpen = false)}
			onComplete={() => {
				killDialogOpen = false;
				return refreshContainerDetails();
			}}
		/>
	{/if}
{:else}
	<ResourceNotFound
		resource={m.container()}
		resourceListTitle={m.containers()}
		backHref="/containers"
		onRetry={refreshContainerDetails}
	/>
{/if}
