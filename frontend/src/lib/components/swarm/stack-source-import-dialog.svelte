<script lang="ts">
	import { goto } from '$app/navigation';
	import { resolve } from '$app/paths';
	import { createQuery } from '@tanstack/svelte-query';

	import { ArcaneButton } from '#lib/components/arcane-button/index.js';
	import SearchableSelect from '#lib/components/form/searchable-select.svelte';
	import * as Dialog from '#lib/components/ui/dialog/index.js';
	import { Input } from '#lib/components/ui/input/index.js';
	import { Label } from '#lib/components/ui/label/index.js';
	import { m } from '#lib/paraglide/messages.js';
	import { gitRepositoryBranchesQuery, gitRepositoryListQuery } from '#lib/query/git-repositories.js';
	import { gitRepositoryService } from '#lib/services/git-repository-service.js';
	import { projectService } from '#lib/services/project-service.js';
	import { swarmService } from '#lib/services/swarm-service.js';
	import type { FileTreeNode } from '#lib/types/gitops.js';
	import { extractApiErrorMessage } from '#lib/utils/api.js';
	import { resourceDetailHref } from '#lib/utils/resource-navigation.js';
	import { tryCatch } from '#lib/utils/try-catch.js';

	let {
		open = $bindable(false),
		environmentId,
		kind = 'stack'
	}: {
		open: boolean;
		environmentId: string;
		kind?: 'stack' | 'compose' | 'service';
	} = $props();
	let repositoryId = $state('');
	let selectedBranch = $state('');
	let composePath = $state('');
	let candidates = $state<FileTreeNode[]>([]);
	let revision = $state<string>();
	let scanned = $state(false);
	let scanning = $state(false);
	let newStackName = $state('');
	let submitting = $state(false);
	let submitError = $state('');
	const repositories = createQuery(() => ({
		...gitRepositoryListQuery({ pagination: { page: 1, limit: 100 } }),
		enabled: open
	}));
	const repositoryOptions = $derived(
		(repositories.data?.data ?? [])
			.filter(({ enabled, uses }) => enabled && (uses?.includes('import') ?? true))
			.map(({ id, name }) => ({ value: id, label: name }))
	);
	const branches = createQuery(() => ({ ...gitRepositoryBranchesQuery(repositoryId), enabled: open && !!repositoryId }));
	const branchOptions = $derived((branches.data?.branches ?? []).map(({ name }) => ({ value: name, label: name })));
	const branch = $derived(selectedBranch || branches.data?.branches.find(({ isDefault }) => isDefault)?.name || '');
	const targetName = $derived(newStackName.trim());

	function resetScan() {
		candidates = [];
		composePath = '';
		newStackName = '';
		revision = undefined;
		scanned = false;
		submitError = '';
	}

	async function scanRepository() {
		resetScan();
		scanning = true;
		const result = await tryCatch(gitRepositoryService.browseFiles(repositoryId, branch, undefined, true));
		scanning = false;
		if (!result.data) {
			submitError = extractApiErrorMessage(result.error);
			return;
		}
		scanned = true;
		candidates = result.data.files;
		revision = result.data.revision;
	}

	function selectComposeFile(file: FileTreeNode) {
		composePath = file.path;
		const directories = file.path.split('/').slice(0, -1);
		if (directories.at(-1)?.toLowerCase() === 'compose') directories.pop();
		const suggested = directories.at(-1) || repositoryOptions.find(({ value }) => value === repositoryId)?.label || '';
		newStackName = suggested
			.toLowerCase()
			.replace(/[^a-z0-9_-]+/g, '-')
			.replace(/^[^a-z0-9]+/, '')
			.slice(0, 128);
	}

	async function importSource(event: SubmitEvent) {
		event.preventDefault();
		if (!repositoryId || !branch || !targetName || !composePath.trim() || submitting) return;
		submitting = true;
		submitError = '';
		const env = environmentId;
		const request = { repositoryId, branch, composePath: composePath.trim(), ...(revision ? { revision } : {}) };
		const result = await tryCatch(
			kind === 'compose'
				? projectService.importGitSource(env, { ...request, projectName: targetName })
				: swarmService
						.importStackSource(env, { ...request, stackName: targetName, serviceSource: kind === 'service' || undefined })
						.then(({ name }) => ({ id: name, name }))
		);
		submitting = false;
		if (result.error) {
			submitError = extractApiErrorMessage(result.error);
			return;
		}

		open = false;
		const query = new URLSearchParams({ env });
		if (kind !== 'service') query.set('tab', 'compose');
		if (kind === 'service') {
			query.set('fromStack', result.data.name);
			query.set('serviceSource', '1');
		}
		const target =
			kind === 'compose'
				? resolve('/(app)/projects/[projectId]', { projectId: result.data.id })
				: kind === 'service'
					? resolve('/(app)/swarm/services/source')
					: resolve('/(app)/swarm/stacks/[name]', { name: encodeURIComponent(result.data.name) });
		await goto(`${target}?${query}`, {
			refreshAll: true
		});
	}
</script>

<Dialog.Root bind:open>
	<Dialog.Content>
		<Dialog.Header>
			<Dialog.Title>{m.swarm_stack_import_git()}</Dialog.Title>
			<Dialog.Description
				>{kind === 'compose' ? m.compose_import_git_description() : m.swarm_stack_import_git_description()}</Dialog.Description
			>
		</Dialog.Header>
		<form class="space-y-4" onsubmit={importSource}>
			<div class="space-y-2">
				<Label>{m.git_sync_repository()}</Label>
				<SearchableSelect
					items={repositoryOptions}
					value={repositoryId}
					aria-label={m.git_sync_repository()}
					selectText={repositories.isPending ? m.common_loading() : m.git_sync_repository()}
					disabled={submitting || scanning}
					onSelect={(value) => {
						repositoryId = value;
						selectedBranch = '';
						resetScan();
					}}
				/>
			</div>
			<div class="space-y-2">
				<Label>{m.git_sync_branch()}</Label>
				<SearchableSelect
					items={branchOptions}
					value={branch}
					aria-label={m.git_sync_branch()}
					selectText={repositoryId && branches.isPending ? m.common_loading() : m.git_sync_branch()}
					disabled={!repositoryId || submitting || scanning}
					onSelect={(value) => {
						selectedBranch = value;
						resetScan();
					}}
				/>
			</div>
			<ArcaneButton
				action="base"
				customLabel={m.find_compose_files()}
				onclick={scanRepository}
				disabled={!repositoryId || !branch || submitting || scanning}
				loading={scanning}
			/>
			{#if scanned}
				<div class="max-h-52 space-y-1 overflow-auto">
					{#each candidates as candidate (candidate.path)}
						<button
							type="button"
							aria-pressed={composePath === candidate.path}
							class="block w-full truncate rounded border px-2 py-1 text-left aria-pressed:border-primary"
							onclick={() => selectComposeFile(candidate)}>{candidate.path}</button
						>
					{:else}
						<p>{m.no_compose_files_found()}</p>
					{/each}
				</div>
			{/if}
			{#if composePath}
				<div class="space-y-2">
					<Label for="stack-source-import-name"
						>{kind === 'compose'
							? m.compose_import_project_name()
							: kind === 'service'
								? m.swarm_service_import_name()
								: m.swarm_stack_import_stack_name()}</Label
					>
					<Input
						id="stack-source-import-name"
						value={targetName}
						disabled={submitting}
						oninput={(event) => (newStackName = event.currentTarget.value)}
					/>
				</div>
			{/if}
			{#if repositories.isError || branches.isError || submitError}
				<p role="alert" class="text-sm text-destructive">{submitError || m.swarm_stack_import_failed()}</p>
			{/if}
			{#if kind === 'stack' && repositoryId}
				<a
					class="text-primary underline"
					href={resourceDetailHref(
						`${resolve('/(app)/gitops/repositories/[id]/stacks', { id: repositoryId })}?${new URLSearchParams({ branch, env: environmentId })}`
					)}>{m.browse_stacks()}</a
				>
			{/if}

			<Dialog.Footer>
				<ArcaneButton action="cancel" tone="ghost" disabled={submitting || scanning} onclick={() => (open = false)} />
				<ArcaneButton
					action="save"
					type="submit"
					customLabel={m.swarm_stack_import_git()}
					loading={submitting}
					disabled={!repositoryId || !branch || !targetName || !composePath.trim() || submitting}
				/>
			</Dialog.Footer>
		</form>
	</Dialog.Content>
</Dialog.Root>
