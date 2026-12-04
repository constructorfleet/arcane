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
	import { projectService } from '#lib/services/project-service.js';
	import { swarmService } from '#lib/services/swarm-service.js';
	import { extractApiErrorMessage } from '#lib/utils/api.js';
	import { tryCatch } from '#lib/utils/try-catch.js';

	let {
		open = $bindable(false),
		environmentId,
		stackName,
		kind = 'stack',
		onImported
	}: {
		open: boolean;
		environmentId: string;
		stackName?: string;
		kind?: 'stack' | 'compose' | 'service';
		onImported?: () => Promise<void>;
	} = $props();
	let repositoryId = $state('');
	let selectedBranch = $state('');
	let composePath = $state('');
	let newStackName = $state('');
	let submitting = $state(false);
	let submitError = $state('');
	const repositories = createQuery(() => ({
		...gitRepositoryListQuery({ pagination: { page: 1, limit: 100 } }),
		enabled: open
	}));
	const repositoryOptions = $derived(
		(repositories.data?.data ?? []).filter(({ enabled }) => enabled).map(({ id, name }) => ({ value: id, label: name }))
	);
	const branches = createQuery(() => ({ ...gitRepositoryBranchesQuery(repositoryId), enabled: open && !!repositoryId }));
	const branchOptions = $derived((branches.data?.branches ?? []).map(({ name }) => ({ value: name, label: name })));
	const branch = $derived(selectedBranch || branches.data?.branches.find(({ isDefault }) => isDefault)?.name || '');
	const targetName = $derived(stackName ?? newStackName.trim());

	async function importSource(event: SubmitEvent) {
		event.preventDefault();
		if (!repositoryId || !branch || !targetName || !composePath.trim() || submitting) return;
		submitting = true;
		submitError = '';
		const env = environmentId;
		const request = { repositoryId, branch, composePath: composePath.trim() };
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
		if (onImported) {
			await onImported();
			return;
		}
		const query = new URLSearchParams({ env, tab: kind === 'compose' ? 'compose' : 'source' });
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
				<Label for="stack-source-import-name"
					>{kind === 'compose'
						? m.compose_import_project_name()
						: kind === 'service'
							? m.common_name()
							: m.swarm_stack_import_stack_name()}</Label
				>
				<Input
					id="stack-source-import-name"
					value={targetName}
					readonly={!!stackName}
					disabled={submitting}
					oninput={(event) => (newStackName = event.currentTarget.value)}
				/>
			</div>
			<div class="space-y-2">
				<Label>{m.git_sync_repository()}</Label>
				<SearchableSelect
					items={repositoryOptions}
					value={repositoryId}
					aria-label={m.git_sync_repository()}
					selectText={repositories.isPending ? m.common_loading() : m.git_sync_repository()}
					disabled={submitting}
					onSelect={(value) => {
						repositoryId = value;
						selectedBranch = '';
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
					disabled={!repositoryId || submitting}
					onSelect={(value) => (selectedBranch = value)}
				/>
			</div>
			<div class="space-y-2">
				<Label for="stack-source-import-path">{m.swarm_stack_import_compose_path()}</Label>
				<Input
					id="stack-source-import-path"
					bind:value={composePath}
					placeholder={kind === 'compose' ? 'project/compose.yaml' : 'stack/compose.yml'}
					disabled={submitting}
				/>
			</div>
			{#if repositories.isError || branches.isError || submitError}
				<p role="alert" class="text-sm text-destructive">{submitError || m.swarm_stack_import_failed()}</p>
			{/if}
			<Dialog.Footer>
				<ArcaneButton action="cancel" tone="ghost" disabled={submitting} onclick={() => (open = false)} />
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
