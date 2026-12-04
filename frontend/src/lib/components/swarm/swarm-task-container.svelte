<script module lang="ts">
	type VerifiedContainer = { containerId: string; environmentId: string; name: string };
	const MAX_AUTOMATIC_VERIFICATIONS = 512;
	const automaticVerifications = new Map<string, Promise<VerifiedContainer>>();
	let activeVerifications = 0;
	const verificationQueue: Array<() => void> = [];

	async function withVerificationLimit<T>(operation: () => Promise<T>): Promise<T> {
		if (activeVerifications >= 4) await new Promise<void>((resume) => verificationQueue.push(resume));
		activeVerifications += 1;
		try {
			return await operation();
		} finally {
			activeVerifications -= 1;
			verificationQueue.shift()?.();
		}
	}
</script>

<script lang="ts">
	import { goto } from '$app/navigation';
	import { resolve } from '$app/paths';
	import type { Snippet } from 'svelte';
	import type { HTMLAttributes } from 'svelte/elements';

	import ResourceNameLink from '#lib/components/arcane-table/resource-name-link.svelte';
	import TableIdentityCell from '#lib/components/arcane-table/table-identity-cell.svelte';
	import * as DropdownMenu from '#lib/components/ui/dropdown-menu/index.js';
	import { TasksIcon, ViewDetailsIcon } from '#lib/icons/index.js';
	import { m } from '#lib/paraglide/messages.js';
	import { containerService } from '#lib/services/container-service.js';
	import { swarmService } from '#lib/services/swarm-service.js';
	import { systemService } from '#lib/services/system-service.js';
	import { environmentStore } from '#lib/stores/environment.store.svelte.js';
	import type { SwarmTaskSummary } from '#lib/types/swarm.js';
	import { extractApiErrorMessage, handleApiResultWithCallbacks } from '#lib/utils/api.js';
	import { hasPermission } from '#lib/utils/auth.js';
	import { resourceTableHref } from '#lib/utils/resource-navigation.js';
	import { getSwarmTaskContainerTarget, getSwarmTaskStateVariant, isSwarmTaskContainerRunning } from '#lib/utils/swarm-tasks.js';
	import { tryCatch } from '#lib/utils/try-catch.js';

	let {
		task,
		environmentId,
		tablePage,
		verified = false,
		verifiedName = '',
		verifiedEnvironmentId = '',
		onVerified,
		onUnavailable,
		unavailable = '',
		menu = false,
		children
	}: {
		task: SwarmTaskSummary;
		environmentId: string;
		tablePage?: number;
		verified?: boolean;
		verifiedName?: string;
		verifiedEnvironmentId?: string;
		onVerified?: (verified: boolean, name?: string, targetEnvironmentId?: string) => void;
		onUnavailable?: (error: string) => void;
		unavailable?: string;
		menu?: boolean;
		children?: Snippet;
	} = $props();
	const key = $derived(
		`${environmentId}:${task.id}:${task.nodeId}:${task.containerId ?? ''}:${task.currentState}:${task.updatedAt}`
	);
	let operation = $state({ key: '', loading: false, error: '' });
	let attemptedKey = $state('');
	let navigateAfterCheck = '';
	let resolvedName = $state('');
	let resolvedTargetEnvironmentId = $state('');
	const loading = $derived(operation.key === key && operation.loading);
	const error = $derived((operation.key === key ? operation.error : '') || unavailable);
	const canResolve = $derived(hasPermission('swarm-nodes:read', environmentId));
	const eligible = $derived(!!task.nodeId && !!task.containerId && task.currentState === 'running' && canResolve);
	const containerHref = $derived.by(() => {
		const targetEnvironment = verifiedEnvironmentId || resolvedTargetEnvironmentId;
		if (!task.containerId || !targetEnvironment) return undefined;
		const path = resolve('/(app)/containers/[containerId]', { containerId: task.containerId });
		const params = new URLSearchParams({
			env: targetEnvironment,
			tab: 'overview'
		});
		return resourceTableHref(`${path}?${params}`, tablePage);
	});

	function observeVisible(node: HTMLElement) {
		if (typeof IntersectionObserver === 'undefined') return;
		const observer = new IntersectionObserver(
			(entries) => {
				if (!entries.some((entry) => entry.isIntersecting)) return;
				observer.disconnect();
				void verifyContainer();
			},
			{ rootMargin: '120px' }
		);
		observer.observe(node);
		return () => observer.disconnect();
	}

	async function verifyContainer(navigate = false) {
		if (!eligible || (attemptedKey === key && !navigate)) return;
		if (loading) {
			if (navigate) navigateAfterCheck = key;
			return;
		}
		const requestedKey = key;
		const selected = { ...task };
		const source = environmentId;
		attemptedKey = requestedKey;
		onUnavailable?.('');
		operation = { key: requestedKey, loading: true, error: '' };
		const inspect = () =>
			withVerificationLimit(async () => {
				await environmentStore.ready;
				const node = await swarmService.getNode(selected.nodeId, source);
				let target = getSwarmTaskContainerTarget(selected, node);
				if (!target && source === '0' && selected.containerId && hasPermission('system:read', source)) {
					const info = await systemService.getDockerInfoForEnvironment(source);
					if (info.Swarm?.NodeID === selected.nodeId) {
						target = { environmentId: source, containerId: selected.containerId };
					}
				}
				if (!target) throw new Error(m.task_node_agent_unavailable());
				if (!hasPermission('containers:read', target.environmentId)) throw new Error(m.common_access_denied());
				const container = await containerService.getContainerForEnvironment(target.environmentId, target.containerId, {
					timeout: 15_000
				});
				if (!isSwarmTaskContainerRunning(selected, container)) throw new Error(m.task_container_not_running());
				return {
					containerId: target.containerId,
					environmentId: target.environmentId,
					name: container.name?.replace(/^\//, '') || selected.containerId || selected.id
				};
			});
		let verification: Promise<VerifiedContainer>;
		if (navigate) {
			verification = inspect();
		} else {
			verification = automaticVerifications.get(requestedKey) ?? inspect();
			if (!automaticVerifications.has(requestedKey) && automaticVerifications.size >= MAX_AUTOMATIC_VERIFICATIONS) {
				const oldestKey = automaticVerifications.keys().next().value;
				if (oldestKey) automaticVerifications.delete(oldestKey);
			}
			automaticVerifications.set(requestedKey, verification);
		}
		const result = await tryCatch(verification);
		if (result.error !== null && !navigate && automaticVerifications.get(requestedKey) === verification) {
			automaticVerifications.delete(requestedKey);
		}
		if (requestedKey !== key) return;
		await handleApiResultWithCallbacks({
			result,
			message: m.common_load_failed({ resource: m.container() }),
			setLoadingState: (value) => {
				if (requestedKey === key) operation = { ...operation, loading: value };
			},
			onSuccess: async ({ containerId, environmentId: targetEnvironmentId, name }) => {
				resolvedName = name;
				resolvedTargetEnvironmentId = targetEnvironmentId;
				onVerified?.(true, name, targetEnvironmentId);
				if (navigate) {
					const path = resolve('/(app)/containers/[containerId]', { containerId });
					await goto(resourceTableHref(`${path}?env=${encodeURIComponent(targetEnvironmentId)}&tab=overview`, tablePage));
				}
			},
			onError: (failure) => {
				if (requestedKey === key) {
					resolvedName = '';
					resolvedTargetEnvironmentId = '';
					onVerified?.(false, '', '');
					onUnavailable?.(extractApiErrorMessage(failure));
					operation = { key: requestedKey, loading: false, error: extractApiErrorMessage(failure) };
				}
			}
		});
		if (navigateAfterCheck === requestedKey) {
			navigateAfterCheck = '';
			if (!navigate && key === requestedKey) await verifyContainer(true);
		}
	}
</script>

{#if menu}
	{#if verified && containerHref}
		<DropdownMenu.Item disabled={loading}>
			{#snippet child({ props }: { props: HTMLAttributes<HTMLAnchorElement> })}
				<a
					{...props}
					href={containerHref}
					onclick={(event) => {
						event.preventDefault();
						void verifyContainer(true);
					}}><ViewDetailsIcon class="size-4" />{m.common_view_details()}</a
				>
			{/snippet}
		</DropdownMenu.Item>
	{:else}
		<DropdownMenu.Item disabled={!eligible || loading} onclick={() => verifyContainer(true)}>
			<ViewDetailsIcon class="size-4" />{m.common_view_details()}
		</DropdownMenu.Item>
	{/if}
{:else}
	<div class="min-w-0" {@attach observeVisible}>
		<TableIdentityCell
			icon={TasksIcon}
			kind="task"
			status={task.currentState && task.currentState !== 'unknown' ? getSwarmTaskStateVariant(task.currentState) : undefined}
		>
			{#if verified && containerHref}
				<ResourceNameLink
					href={containerHref}
					hitArea="cell"
					onclick={(event) => {
						event.preventDefault();
						void verifyContainer(true);
					}}
				>
					<span class="truncate">{task.name || task.id}</span>
				</ResourceNameLink>
			{:else if eligible}
				<ResourceNameLink
					hitArea="cell"
					onclick={() => verifyContainer(true)}
					title={task.name || task.id}
					class={error ? 'text-warning/75' : undefined}
				>
					<span class="truncate">{task.name || task.id}</span>
				</ResourceNameLink>
			{:else}
				<span class="truncate font-medium {error ? 'text-warning/75' : 'text-primary-text'}" title={task.name || task.id}>
					{task.name || task.id}
				</span>
			{/if}
			{#snippet secondary()}
				{#if verified}
					<span class="truncate text-xs text-foreground" title={resolvedName || verifiedName}>{resolvedName || verifiedName}</span
					>
				{:else if loading}
					<span class="text-xs text-muted-foreground">{m.common_loading()}</span>
				{:else if error}
					<span class="max-w-72 truncate text-xs text-warning/75" role="status" title={error}
						>{m.task_container_unavailable({ error })}</span
					>
				{:else if !eligible}
					<span class="text-xs text-muted-foreground"
						>{task.containerId ? m.task_container_not_running() : m.task_has_no_container()}</span
					>
				{:else}
					<span class="text-xs text-muted-foreground">{m.common_unverified()}</span>
				{/if}
				{@render children?.()}
			{/snippet}
		</TableIdentityCell>
	</div>
{/if}
