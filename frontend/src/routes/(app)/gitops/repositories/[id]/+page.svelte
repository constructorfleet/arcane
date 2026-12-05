<script lang="ts">
	import { resolve } from '$app/paths';
	import { page } from '$app/state';

	import { DetailSection, KeyValueCard, KeyValueGrid } from '#lib/components/resource-detail/index.js';
	import { Badge } from '#lib/components/ui/badge/index.js';
	import { GitBranchIcon, OverviewIcon, RelatedIcon } from '#lib/icons/index.js';
	import { ResourceDetailLayout } from '#lib/layouts/index.js';
	import { m } from '#lib/paraglide/messages.js';
	import { useRepositoryUses } from '#lib/query/repository-uses.svelte.js';
	import { previousResourcePath, resourceDetailHref } from '#lib/utils/resource-navigation.js';

	import type { PageProps } from './$types';

	let { data }: PageProps = $props();
	const repository = $derived(data.repository);
	const uses = useRepositoryUses();
	const storage = $derived(uses.storageRepositoryIds.has(repository.id));
	const backup = $derived(uses.backupRepositoryIds.has(repository.id));
	const idQuery = $derived(new URLSearchParams({ repository: repository.id }));
	const backUrl = $derived(previousResourcePath(page.url.href, resolve('/(app)/gitops/repositories')));
	const authLabels: Record<string, () => string> = {
		none: m.none,
		http: m.git_repository_auth_http,
		ssh: m.git_repository_auth_ssh
	};
	const authentication = $derived((authLabels[repository.authType] ?? m.none)());
</script>

<ResourceDetailLayout title={repository.name} icon={GitBranchIcon} {backUrl}>
	{#snippet badges()}
		<Badge variant={repository.enabled ? 'green' : 'gray'}>{repository.enabled ? m.common_enabled() : m.common_disabled()}</Badge>
	{/snippet}

	<DetailSection title={m.common_overview()} icon={OverviewIcon}>
		<KeyValueGrid>
			<KeyValueCard label={m.git_repository_url()}>{repository.url}</KeyValueCard>
			<KeyValueCard label={m.git_repository_auth_type()} valueFormat="text">{authentication}</KeyValueCard>
			{#if repository.description}
				<KeyValueCard label={m.common_description()} valueFormat="text">{repository.description}</KeyValueCard>
			{/if}
		</KeyValueGrid>
	</DetailSection>

	{#if storage || backup}
		<DetailSection title={m.related_resources()} icon={RelatedIcon}>
			<ul class="space-y-2 text-sm">
				{#if storage}
					<li>
						<a
							class="text-primary-text hover:underline"
							href={resourceDetailHref(`${resolve('/(app)/system/managed-storage')}?${idQuery}`)}>{m.managed_storage()}</a
						>
					</li>
				{/if}
				{#if backup}
					<li>
						<a
							class="text-primary-text hover:underline"
							href={resourceDetailHref(`${resolve('/(app)/system/backups')}?source=resources&${idQuery}`)}
							>{m.system_backups_title()}</a
						>
					</li>
				{/if}
			</ul>
		</DetailSection>
	{/if}
</ResourceDetailLayout>
