<script lang="ts">
	import { afterNavigate, goto, refreshAll, replaceState } from '$app/navigation';
	import { resolve } from '$app/paths';
	import { page } from '$app/state';
	import { createQuery } from '@tanstack/svelte-query';
	import { toast } from 'svelte-sonner';

	import { ActionButtonGroup, type ActionButton } from '#lib/components/action-button-group/index.js';
	import { openConfirmDialog } from '#lib/components/confirm-dialog/index.js';
	import RawInspect from '#lib/components/resource-detail/raw-inspect.svelte';
	import ResourceHeaderIdentity from '#lib/components/resource-detail/resource-header-identity.svelte';
	import ResourceNotFound from '#lib/components/resource-not-found.svelte';
	import ScaleServiceDialog, { type ServiceScaleTarget } from '#lib/components/swarm/scale-service-dialog.svelte';
	import SwarmKvScopedPanel from '#lib/components/swarm/swarm-kv-scoped-panel.svelte';
	import SwarmPlacement from '#lib/components/swarm/swarm-placement.svelte';
	import { type TabItem } from '#lib/components/tab-bar/index.js';
	import * as Tabs from '#lib/components/ui/tabs/index.js';
	import { useUrlTab } from '#lib/hooks/use-url-tab.svelte.js';
	import {
		ServicesIcon,
		TasksIcon,
		NetworksIcon,
		VolumesIcon,
		EditIcon,
		RedeployIcon,
		PlayIcon,
		TrashIcon,
		ConfigsIcon,
		SecretsIcon,
		OverviewIcon,
		LogsIcon,
		InspectIcon
	} from '#lib/icons/index.js';
	import TabbedPageLayout from '#lib/layouts/tabbed-page-layout.svelte';
	import { m } from '#lib/paraglide/messages.js';
	import { queryKeys } from '#lib/query/query-keys.js';
	import { swarmService } from '#lib/services/swarm-service.js';
	import type {
		SwarmServiceInspect,
		SwarmResourceReference,
		SwarmServiceModeSpec,
		SwarmServiceMount,
		SwarmServiceNetworkDetail,
		SwarmServicePort
	} from '#lib/types/swarm.js';
	import type {
		RawServiceNetworkAttachment,
		RawServiceVirtualIP,
		RawSwarmServiceMount,
		RawSwarmServicePort,
		ServiceNetworkAttachment,
		ServiceVirtualIP
	} from '#lib/types/ui/swarm.js';
	import { extractApiErrorStatus, handleApiResultWithCallbacks } from '#lib/utils/api.js';
	import { hasPermission } from '#lib/utils/auth.js';
	import { getSwarmServiceModeFromSpec, isSwarmServiceModeScalable } from '#lib/utils/docker.js';
	import { contextualResourceHref, previousResourcePath } from '#lib/utils/resource-parent.js';
	import { hasStackSourceService, stackSourceOwnsService } from '#lib/utils/stack-resource-source.js';
	import { readSwarmPlacement } from '#lib/utils/swarm-placement.js';
	import { tryCatch } from '#lib/utils/try-catch.js';

	import { bringUpStack, confirmOwningStackDeploy } from '../../stacks/stack-actions.js';
	import ScopedTasksPanel from '../../tasks/components/scoped-tasks-panel.svelte';
	import ServiceLogsPanel from '../components/service-logs-panel.svelte';
	import ServiceNetwork from '../components/service-network.svelte';
	import ServiceOverview from '../components/service-overview.svelte';
	import ServiceStorage from '../components/service-storage.svelte';

	let { data } = $props();
	let service = $derived(data?.service as SwarmServiceInspect);

	const isLoading = $state({ rollback: false, remove: false, deploy: false });
	let scaleTarget = $state<ServiceScaleTarget | null>(null);

	let openingEdit = $state(false);

	type ServiceContainerSpecShape = {
		Secrets?: { SecretID: string; SecretName: string; File?: { Name: string } }[];
		Configs?: { ConfigID: string; ConfigName: string; File?: { Name: string } }[];
		Image?: string;
		Env?: string[];
		Mounts?: RawSwarmServiceMount[];
		Command?: string[];
		Args?: string[];
		Dir?: string;
		User?: string;
		Hostname?: string;
	};

	type ServiceSpecShape = {
		Name?: string;
		Labels?: Record<string, string>;
		Mode?: SwarmServiceModeSpec;
		TaskTemplate?: {
			ContainerSpec?: ServiceContainerSpecShape;
			Networks?: RawServiceNetworkAttachment[];
		};
	};

	const spec = $derived(service?.spec as ServiceSpecShape | undefined);
	const containerSpec = $derived(spec?.TaskTemplate?.ContainerSpec);
	const serviceName = $derived(spec?.Name || '');
	const serviceImage = $derived(containerSpec?.Image || '');
	const secretReferences = $derived<SwarmResourceReference[]>(
		(containerSpec?.Secrets ?? []).map((ref) => ({ id: ref.SecretID, name: ref.SecretName, target: ref.File?.Name }))
	);
	const configReferences = $derived<SwarmResourceReference[]>(
		(containerSpec?.Configs ?? []).map((ref) => ({ id: ref.ConfigID, name: ref.ConfigName, target: ref.File?.Name }))
	);

	const serviceMode = $derived(getSwarmServiceModeFromSpec(spec?.Mode));

	const desiredReplicas = $derived.by(() => {
		if (serviceMode === 'global') return 0;
		if (serviceMode === 'global-job') return 0;
		if (serviceMode === 'replicated-job') {
			return spec?.Mode?.ReplicatedJob?.TotalCompletions ?? spec?.Mode?.ReplicatedJob?.MaxConcurrent ?? 1;
		}
		return spec?.Mode?.Replicated?.Replicas ?? 1;
	});

	const labels = $derived(spec?.Labels || {});

	function normalizeMount(mount: RawSwarmServiceMount): SwarmServiceMount {
		return {
			type: mount.type ?? mount.Type ?? 'volume',
			source: mount.source ?? mount.Source ?? '',
			target: mount.target ?? mount.Target ?? '',
			readOnly: mount.readOnly ?? mount.ReadOnly ?? false,
			volumeDriver: mount.volumeDriver ?? mount.VolumeDriver,
			volumeOptions: mount.volumeOptions ?? mount.VolumeOptions,
			devicePath: mount.devicePath ?? mount.DevicePath
		};
	}

	function normalizePort(port: RawSwarmServicePort): SwarmServicePort {
		return {
			protocol: port.protocol ?? port.Protocol ?? 'tcp',
			targetPort: port.targetPort ?? port.TargetPort ?? 0,
			publishedPort: port.publishedPort ?? port.PublishedPort ?? undefined,
			publishMode: port.publishMode ?? port.PublishMode ?? undefined
		};
	}

	function normalizeNetworkAttachment(network: RawServiceNetworkAttachment): ServiceNetworkAttachment {
		return {
			target: network.target ?? network.Target ?? '',
			aliases: network.aliases ?? network.Aliases ?? []
		};
	}

	function normalizeVirtualIP(vip: RawServiceVirtualIP): ServiceVirtualIP {
		return {
			networkID: vip.networkID ?? vip.NetworkID ?? '',
			addr: vip.addr ?? vip.Addr ?? ''
		};
	}

	const mounts = $derived<SwarmServiceMount[]>(service?.mounts ?? (containerSpec?.Mounts ?? []).map(normalizeMount));

	const endpointPorts = $derived<SwarmServicePort[]>(
		((service?.endpoint?.['Ports'] as RawSwarmServicePort[] | undefined) ?? []).map(normalizePort)
	);
	const specNetworks = $derived<ServiceNetworkAttachment[]>((spec?.TaskTemplate?.Networks ?? []).map(normalizeNetworkAttachment));
	const virtualIPs = $derived<ServiceVirtualIP[]>(
		((service?.endpoint?.['VirtualIPs'] as RawServiceVirtualIP[] | undefined) ?? []).map(normalizeVirtualIP)
	);
	const networkDetails = $derived<Record<string, SwarmServiceNetworkDetail>>(service?.networkDetails ?? {});

	const placement = $derived(readSwarmPlacement(spec));
	const stackName = $derived(labels['com.docker.stack.namespace'] ?? '');
	const independent = $derived(!!labels['app.getarcane.swarm.service-source']);
	const composeService = $derived(
		stackName && serviceName.startsWith(`${stackName}_`) ? serviceName.slice(stackName.length + 1) : serviceName
	);
	const sourceStack = $derived(stackName || serviceName);
	const canReadStackSource = $derived(!!sourceStack && hasPermission('swarm-stacks:read', data.envId));

	const envId = $derived(data.envId);
	const canUpdateService = $derived(hasPermission('swarm-services:update', envId));
	const canDeleteService = $derived(hasPermission('swarm-services:delete', envId));
	const canOnboard = $derived(canUpdateService && canReadStackSource && hasPermission('swarm-stacks:create', envId));
	const canEditSource = $derived(canReadStackSource && hasPermission('swarm-stacks:update', envId));

	const sourceQuery = createQuery(() => ({
		queryKey: [...queryKeys.swarm.stackSource(envId, sourceStack), independent],
		queryFn: () =>
			stackName ? swarmService.getStackSource(sourceStack, envId) : swarmService.getIndependentServiceSource(sourceStack, envId),
		enabled: canReadStackSource,
		retry: false
	}));
	const ownsSavedSource = $derived(
		!!sourceQuery.data &&
			stackSourceOwnsService(sourceQuery.data, {
				id: service.id,
				key: composeService,
				standalone: !stackName,
				independent
			})
	);

	function deploySavedSource() {
		const options = {
			name: sourceStack,
			environmentId: envId,
			serviceSource: sourceQuery.data?.serviceSource || undefined,
			setLoading: (loading: boolean) => (isLoading.deploy = loading),
			onSuccess: refreshData
		};
		if (stackName) confirmOwningStackDeploy(stackName, () => bringUpStack(options));
		else void bringUpStack(options);
	}

	const serviceActions = $derived<ActionButton[]>([
		...(canOnboard || canEditSource
			? [
					{
						id: 'edit',
						action: 'edit' as const,
						placement: 'primary' as const,
						label: m.common_edit(),
						icon: EditIcon,
						disabled: openingEdit,
						onclick: () => openEdit()
					}
				]
			: []),
		...(ownsSavedSource && hasPermission('swarm-stacks:update', envId)
			? [
					{
						id: 'deploy-source',
						action: 'deploy' as const,
						placement: 'menu' as const,
						group: 'deploy' as const,
						label: m.deploy_saved_source(),
						icon: PlayIcon,
						loading: isLoading.deploy,
						onclick: deploySavedSource
					}
				]
			: []),
		...(canUpdateService && isSwarmServiceModeScalable(serviceMode)
			? [
					{
						id: 'scale',
						action: 'base' as const,
						placement: 'menu' as const,
						group: 'lifecycle' as const,
						label: m.swarm_service_scale(),
						icon: TasksIcon,
						onclick: () => (scaleTarget = { id: service.id, environmentId: envId, name: serviceName, replicas: desiredReplicas })
					}
				]
			: []),
		...(canUpdateService && stackName && sourceQuery.data
			? [
					{
						id: 'rollback',
						action: 'redeploy' as const,
						group: 'deploy' as const,
						label: m.swarm_service_rollback(),
						icon: RedeployIcon,
						disabled: isLoading.rollback,
						onclick: handleRollback
					}
				]
			: []),
		...(canDeleteService
			? [
					{
						id: 'delete',
						action: 'remove' as const,
						group: 'danger' as const,
						destructive: true,
						label: m.common_delete(),
						icon: TrashIcon,
						disabled: isLoading.remove,
						onclick: handleDelete
					}
				]
			: [])
	]);
	const canViewServiceLogs = $derived(hasPermission('swarm-services:logs', envId));

	const tabItems = $derived<TabItem[]>([
		{ value: 'overview', label: m.common_overview(), icon: OverviewIcon },
		...(canViewServiceLogs ? [{ value: 'logs', label: m.common_logs(), icon: LogsIcon }] : []),
		{ value: 'tasks', label: m.tasks(), icon: TasksIcon },
		{ value: 'inspect', label: m.common_inspect(), icon: InspectIcon },
		{ value: 'network', label: m.resource_networks_cap(), icon: NetworksIcon },
		{ value: 'storage', label: m.resource_volumes_cap(), icon: VolumesIcon },
		...(hasPermission('swarm-secrets:list', envId)
			? [{ value: 'secrets', label: m.swarm_secrets_title(), icon: SecretsIcon }]
			: []),
		...(hasPermission('swarm-configs:list', envId)
			? [{ value: 'configs', label: m.swarm_configs_title(), icon: ConfigsIcon }]
			: [])
	]);

	const urlTab = useUrlTab({
		history: true,
		validTabs: () => tabItems.map((tab) => tab.value),
		defaultTab: () => 'overview',
		aliases: () => ({ config: 'inspect' }),
		ready: () => !openingEdit
	});
	const selectedTab = $derived(urlTab.value);

	function composeEditHref(stack: string, environmentId: string, service: string, title: string, override = false) {
		const file = override ? '&file=override' : '';
		const sourceKind = independent ? '&serviceSource=1' : '';
		return resolve(
			`/(app)/swarm/stacks/new?fromStack=${encodeURIComponent(stack)}&env=${encodeURIComponent(environmentId)}&service=${encodeURIComponent(service)}&title=${encodeURIComponent(title)}${file}${sourceKind}`
		);
	}

	function onTabChange(value: string) {
		urlTab.select(value);
	}

	async function refreshData() {
		await refreshAll();
	}

	async function openEdit(fromShortcut = false) {
		if (!service?.id || openingEdit || !canReadStackSource) return;
		const target = {
			id: service.id,
			env: envId,
			stack: sourceStack,
			key: composeService,
			title: serviceName,
			standalone: !stackName,
			independent
		};
		const current = page.shallow?.url ?? page.url;
		const previous = fromShortcut ? previousResourcePath(current.href, '') : '';
		const origin = previous ? new URL(previous, current.href).href : current.href;
		const openWorkspace = (href: string) => goto(contextualResourceHref(href, origin), { replace: !!previous });
		openingEdit = true;
		try {
			const result = await sourceQuery.refetch();
			if (service?.id !== target.id || envId !== target.env) return;
			if (result.isSuccess && result.data) {
				if (!stackSourceOwnsService(result.data, target)) {
					toast.error(m.swarm_service_source_conflict());
					return;
				}
				if (result.data.serviceSource) {
					if (canEditSource) {
						const query = new URLSearchParams({ env: target.env, fromStack: target.stack, serviceSource: '1' });
						await openWorkspace(`${resolve('/(app)/swarm/services/source')}?${query}`);
					}
					return;
				}
				const primary = hasStackSourceService(result.data.composeContent, target.key);
				if (canEditSource && (primary || hasStackSourceService(result.data.overrideContent, target.key))) {
					await openWorkspace(composeEditHref(target.stack, target.env, target.key, target.title, !primary));
				} else {
					toast.error(m.swarm_service_source_unavailable());
				}
				return;
			}
			if (extractApiErrorStatus(result.error) === 404 && canOnboard) {
				const query = new URLSearchParams({
					env: target.env,
					adoptStack: target.stack,
					service: target.key,
					title: target.title
				});
				if (target.standalone) query.set('fromService', target.id);
				await openWorkspace(
					`${resolve(target.standalone ? '/(app)/swarm/services/source' : '/(app)/swarm/stacks/new')}?${query}`
				);
				return;
			}
			toast.error(m.failed_to_load_saved_stack_source());
		} finally {
			openingEdit = false;
		}
	}

	afterNavigate(() => {
		const { swarmServiceAction, ...state } = page.state;
		const url = new URL(page.url.href);
		if (!swarmServiceAction && url.searchParams.get('edit') !== '1') return;
		url.searchParams.delete('edit');
		void replaceState(url, state);
		if (canEditSource || canOnboard) void openEdit(true);
	});

	function handleRollback() {
		openConfirmDialog({
			title: m.swarm_service_rollback_title(),
			message: m.swarm_service_rollback_confirm({ name: serviceName }),
			confirm: {
				label: m.swarm_service_rollback(),
				destructive: false,
				action: async () => {
					isLoading.rollback = true;
					await handleApiResultWithCallbacks({
						result: await tryCatch(swarmService.rollbackService(service.id, envId)),
						message: m.swarm_service_rollback_failed({ name: serviceName }),
						setLoadingState: (v) => (isLoading.rollback = v),
						onSuccess: async () => {
							toast.success(m.swarm_service_rollback_success({ name: serviceName }));
							await refreshData();
						}
					});
				}
			}
		});
	}

	function handleDelete() {
		openConfirmDialog({
			title: m.common_delete_title({ resource: m.swarm_service() }),
			message: m.common_delete_confirm({ resource: m.swarm_service() }),
			confirm: {
				label: m.common_delete(),
				destructive: true,
				action: async () => {
					isLoading.remove = true;
					await handleApiResultWithCallbacks({
						result: await tryCatch(swarmService.removeService(service.id, envId)),
						message: m.common_delete_failed({ resource: `${m.swarm_service()} "${serviceName}"` }),
						setLoadingState: (v) => (isLoading.remove = v),
						onSuccess: async () => {
							toast.success(m.common_delete_success({ resource: `${m.swarm_service()} "${serviceName}"` }));
							goto(resolve('/(app)/swarm/services'));
						}
					});
				}
			}
		});
	}
</script>

{#if service}
	<TabbedPageLayout backUrl="/swarm/services" backLabel={m.common_back()} {tabItems} {selectedTab} {onTabChange}>
		{#snippet headerInfo()}
			<ResourceHeaderIdentity icon={ServicesIcon} title={serviceName} appearance="badge" />
		{/snippet}

		{#snippet headerActions()}
			{#if serviceActions.length > 0}
				<ActionButtonGroup buttons={serviceActions} />
			{/if}
		{/snippet}

		{#snippet tabContent(_activeTab)}
			<Tabs.Content value="overview">
				<ServiceOverview {service} {serviceName} {serviceImage} {serviceMode} {desiredReplicas} {labels} environmentId={envId} />
				{#if placement.constraints?.length || placement.max_replicas_per_node !== undefined}
					<SwarmPlacement value={placement} />
				{/if}
			</Tabs.Content>

			<Tabs.Content value="logs" class="h-full">
				{#if selectedTab === 'logs'}
					<ServiceLogsPanel environmentId={envId} serviceId={service.id} />
				{/if}
			</Tabs.Content>

			<Tabs.Content value="tasks" layout="table">
				{#if selectedTab === 'tasks'}
					{#key JSON.stringify([envId, service.id])}
						<ScopedTasksPanel environmentId={envId} resourceId={service.id} scope="service" />
					{/key}
				{/if}
			</Tabs.Content>

			<Tabs.Content value="inspect">
				{#key service.id}<RawInspect data={service} />{/key}
			</Tabs.Content>

			<Tabs.Content value="network" layout="table">
				<ServiceNetwork ports={endpointPorts} networks={specNetworks} {virtualIPs} {networkDetails} environmentId={envId} />
			</Tabs.Content>

			<Tabs.Content value="storage" layout="table">
				<ServiceStorage {mounts} environmentId={envId} serviceId={service.id} />
			</Tabs.Content>
			<Tabs.Content value="secrets" layout="table"
				>{#if selectedTab === 'secrets'}<SwarmKvScopedPanel
						kind="secrets"
						environmentId={envId}
						references={secretReferences}
					/>{/if}</Tabs.Content
			>
			<Tabs.Content value="configs" layout="table"
				>{#if selectedTab === 'configs'}<SwarmKvScopedPanel
						kind="configs"
						environmentId={envId}
						references={configReferences}
					/>{/if}</Tabs.Content
			>
		{/snippet}
	</TabbedPageLayout>
{:else}
	<ResourceNotFound
		resource={m.swarm_service()}
		resourceListTitle={m.services()}
		backHref="/swarm/services"
		onRetry={refreshData}
	/>
{/if}

{#if scaleTarget}
	<ScaleServiceDialog target={scaleTarget} onClose={() => (scaleTarget = null)} onScaled={refreshData} />
{/if}
