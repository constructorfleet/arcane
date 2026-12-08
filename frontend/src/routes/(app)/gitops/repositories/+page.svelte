<script lang="ts">
	import { goto } from '$app/navigation';
	import { resolve } from '$app/paths';
	import { createQuery } from '@tanstack/svelte-query';
	import { untrack } from 'svelte';
	import { toast } from 'svelte-sonner';

	import { ResourcePageLayout, type ActionButton } from '#lib/layouts/index.js';
	import { m } from '#lib/paraglide/messages.js';
	import { gitRepositoryListQuery } from '#lib/query/git-repositories.js';
	import { useRepositoryUses } from '#lib/query/repository-uses.svelte.js';
	import { handleApiResultWithCallbacks } from '#lib/utils/api.js';
	import { hasShownPermission } from '#lib/utils/environments.js';
	import { ResourceListPageState } from '#lib/utils/resource-list-page.svelte.js';
	import { resourceDetailHref } from '#lib/utils/resource-navigation.js';
	import { tryCatch } from '#lib/utils/try-catch.js';

	import RepositoryTable from './components/repository-table.svelte';

	let { data } = $props();

	const pageState = new ResourceListPageState(untrack(() => data.repositoryRequestOptions));
	let isRefreshing = $state(false);
	const repositoriesQuery = createQuery(() => ({
		...gitRepositoryListQuery(pageState.requestOptions),
		placeholderData: (previous) => previous
	}));
	const repositories = $derived(repositoriesQuery.data ?? data.repositories);

	const repositoryUses = useRepositoryUses();

	async function refreshRepositories() {
		isRefreshing = true;
		await handleApiResultWithCallbacks({
			result: await tryCatch(repositoriesQuery.refetch({ throwOnError: true })),
			message: m.common_refresh_failed({ resource: m.git_repositories_title() }),
			setLoadingState: (value) => (isRefreshing = value),
			onSuccess: () => {
				toast.success(m.common_refresh_success({ resource: m.git_repositories_title() }));
			}
		});
	}

	const canCreateRepository = $derived(hasShownPermission('git-repositories:create'));

	const actionButtons: ActionButton[] = $derived.by(() => {
		const buttons: ActionButton[] = [];
		if (canCreateRepository) {
			buttons.push({
				id: 'create',
				action: 'create',
				placement: 'primary',
				label: m.common_add_button({ resource: m.resource_repository_cap() }),
				onclick: () => goto(resourceDetailHref(resolve('/(app)/gitops/repositories/new')))
			});
		}
		buttons.push({
			id: 'refresh',
			action: 'refresh',
			placement: 'secondary',
			iconOnly: true,
			label: m.common_refresh(),
			onclick: refreshRepositories,
			loading: isRefreshing,
			disabled: isRefreshing
		});
		return buttons;
	});
</script>

<ResourcePageLayout title={m.git_repositories_title()} subtitle={m.git_repositories_subtitle()} {actionButtons}>
	{#snippet mainContent()}
		<RepositoryTable
			{repositories}
			bind:selectedIds={pageState.selectedIds}
			bind:requestOptions={pageState.requestOptions}
			storageRepositoryIds={repositoryUses.storageRepositoryIds}
			backupRepositoryIds={repositoryUses.backupRepositoryIds}
			checkingRepositoryUses={repositoryUses.pending}
		/>
	{/snippet}
</ResourcePageLayout>
