<script lang="ts">
	import { goto } from '$app/navigation';
	import { resolve } from '$app/paths';
	import { page } from '$app/state';
	import { createQuery } from '@tanstack/svelte-query';
	import { untrack } from 'svelte';

	import { TabBar, type TabItem } from '#lib/components/tab-bar/index.js';
	import * as Tabs from '#lib/components/ui/tabs/index.js';
	import { useUrlTab } from '#lib/hooks/use-url-tab.svelte.js';
	import { ProjectsIcon, StacksIcon } from '#lib/icons/index.js';
	import { ResourcePageLayout, type ActionButton } from '#lib/layouts/index.js';
	import { m } from '#lib/paraglide/messages.js';
	import { templateListQuery, templateRequestForKind } from '#lib/query/templates.js';
	import { hasShownPermission } from '#lib/utils/environments.js';
	import { ResourceListPageState } from '#lib/utils/resource-list-page.svelte.js';
	import { templateKindFromQuery } from '#lib/utils/typed-template.js';

	import TemplateGallery from './components/template-gallery.svelte';

	let { data } = $props();
	const tabItems: TabItem[] = [
		{ value: 'stack', label: m.swarm_stacks_title(), icon: StacksIcon },
		{ value: 'compose', label: m.projects_title(), icon: ProjectsIcon }
	];
	const urlTab = useUrlTab({
		validTabs: () => tabItems.map((tab) => tab.value),
		defaultTab: () => 'stack'
	});
	const picker = $derived(page.url.searchParams.get('pick') === '1');
	const environmentId = $derived(page.url.searchParams.get('env') ?? '');
	const kind = $derived(templateKindFromQuery(picker ? page.url.searchParams.get('tab') : urlTab.value, 'stack'));
	const pageState = new ResourceListPageState(
		untrack(() => data.templateRequestOptions),
		() => kind,
		() => ({
			...data.templateRequestOptions,
			pagination: { page: 1, limit: data.templateRequestOptions.pagination?.limit ?? 20 }
		})
	);
	const templatesQuery = createQuery(() => templateListQuery(templateRequestForKind(pageState.requestOptions, kind)));
	const templates = $derived(
		templatesQuery.data ??
			(data.kind === kind
				? data.templates
				: { data: [], pagination: { currentPage: 1, totalPages: 0, totalItems: 0, itemsPerPage: 20 } })
	);
	const createHref = $derived(resolve(`/(app)/projects/templates/create?kind=${kind}`));

	const actionButtons: ActionButton[] = $derived.by(() => {
		const buttons: ActionButton[] = [];
		if (picker) return buttons;
		if (hasShownPermission('templates:create')) {
			buttons.push({
				id: 'create',
				action: 'create',
				placement: 'primary',
				label: m.new_template(),
				onclick: () => goto(createHref)
			});
		}
		if (hasShownPermission('templates:update')) {
			buttons.push({
				id: 'default',
				action: 'edit',
				label: m.templates_edit_default(),
				onclick: () => goto(resolve('/(app)/projects/templates/default'))
			});
		}
		buttons.push({
			id: 'refresh',
			action: 'refresh',
			iconOnly: true,
			label: m.common_refresh(),
			onclick: () => void templatesQuery.refetch()
		});
		return buttons;
	});
</script>

<ResourcePageLayout title={m.templates_title()} subtitle={m.templates_subtitle()} {actionButtons}>
	{#snippet mainContent()}
		<Tabs.Root value={kind}>
			{#if !picker}<TabBar items={tabItems} onValueChange={urlTab.select} />{/if}
			<Tabs.Content value={kind} class="mt-6">
				<TemplateGallery {templates} {createHref} {picker} {environmentId} bind:requestOptions={pageState.requestOptions} />
			</Tabs.Content>
		</Tabs.Root>
	{/snippet}
</ResourcePageLayout>
