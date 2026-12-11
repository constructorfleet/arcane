<script lang="ts">
	import { goto } from '$app/navigation';
	import { resolve } from '$app/paths';
	import { useQueryClient } from '@tanstack/svelte-query';
	import { mode } from 'mode-watcher';
	import { toast } from 'svelte-sonner';

	import ArcaneTable from '#lib/components/arcane-table/arcane-table.svelte';
	import type { ColumnSpec, TableViewMode } from '#lib/components/arcane-table/arcane-table.types.svelte.js';
	import { templateTypeFilters } from '#lib/components/arcane-table/data.js';
	import DetailLinksMenu from '#lib/components/arcane-table/detail-links-menu.svelte';
	import ResourceNameLink from '#lib/components/arcane-table/resource-name-link.svelte';
	import RowActionsMenu from '#lib/components/arcane-table/row-actions-menu.svelte';
	import TableIdentityCell from '#lib/components/arcane-table/table-identity-cell.svelte';
	import { openConfirmDialog } from '#lib/components/confirm-dialog/index.js';
	import IfPermitted from '#lib/components/if-permitted.svelte';
	import EmptyState from '#lib/components/states/empty-state.svelte';
	import { Badge } from '#lib/components/ui/badge/index.js';
	import * as DropdownMenu from '#lib/components/ui/dropdown-menu/index.js';
	import { Spinner } from '#lib/components/ui/spinner/index.js';
	import { TemplateIcon, EditIcon, TrashIcon, DownloadIcon, MoveToFolderIcon, OverviewIcon } from '#lib/icons/index.js';
	import { m } from '#lib/paraglide/messages.js';
	import { queryKeys } from '#lib/query/query-keys.js';
	import { templateService } from '#lib/services/template-service.js';
	import type { Paginated } from '#lib/types/base.js';
	import type { Template } from '#lib/types/template.js';
	import type { SearchPaginationSortRequest } from '#lib/types/ui/pagination.js';
	import { handleApiResultWithCallbacks } from '#lib/utils/api.js';
	import { hasPermission } from '#lib/utils/auth.js';
	import { getThemedIconUrl } from '#lib/utils/docker.js';
	import { hasShownPermission } from '#lib/utils/environments.js';
	import { withOccurrenceKeys } from '#lib/utils/formatting.js';
	import { resourceDetailHref } from '#lib/utils/resource-navigation.js';
	import { tryCatch } from '#lib/utils/try-catch.js';
	import { templateAuthoringHref, templateCreatePermission, templateKindLabel } from '#lib/utils/typed-template.js';

	import TemplateCard from './template-card.svelte';

	let {
		templates,
		createHref,
		picker = false,
		environmentId = '',
		requestOptions = $bindable()
	}: {
		templates: Paginated<Template>;
		createHref: string;
		picker?: boolean;
		environmentId?: string;
		requestOptions: SearchPaginationSortRequest;
	} = $props();

	const queryClient = useQueryClient();

	let deletingId = $state<string | null>(null);
	let downloadingId = $state<string | null>(null);

	let viewMode = $state<TableViewMode>('grid');
	const canCreateTemplate = $derived(hasShownPermission('templates:create'));
	const canDeleteTemplate = $derived(hasShownPermission('templates:delete'));

	function canChoose(template: Template) {
		const permission = templateCreatePermission(template.kind);
		return (
			hasShownPermission('templates:read') &&
			(environmentId ? hasPermission(permission, environmentId) : hasShownPermission(permission))
		);
	}

	function templateHref(template: Template) {
		return resourceDetailHref(
			picker && canChoose(template)
				? templateAuthoringHref(template, environmentId)
				: resolve('/(app)/projects/templates/[id]', { id: template.id }) + '?tab=overview'
		);
	}

	const columns = $derived([
		{ accessorKey: 'name', title: m.common_name(), sortable: true, card: 'title', cell: TemplateName },
		{
			id: 'type',
			accessorFn: (item) => item.isRemote,
			title: m.source(),
			filterOptions: templateTypeFilters,
			card: 'badge',
			cell: TemplateSource
		},
		{ id: 'tags', accessorFn: (item) => item.metadata?.tags, title: m.common_tags(), card: 'badge', cell: TemplateTags },
		{ id: 'author', accessorFn: (item) => item.metadata?.author, title: m.common_author(), card: 'hidden', hidden: true },
		{
			id: 'version',
			accessorFn: (item) => item.metadata?.version,
			title: m.common_version(),
			card: 'hidden',
			hidden: true,
			sortable: true
		}
	] satisfies ColumnSpec<Template>[]);

	async function handleDeleteTemplate(template: Template) {
		openConfirmDialog({
			title: m.common_delete_title({ resource: m.resource_template() }),
			message: m.common_delete_confirm({ resource: `${m.resource_template()} "${template.name}"` }),
			confirm: {
				label: m.templates_delete_template(),
				destructive: true,
				action: async () => {
					deletingId = template.id;

					const result = await tryCatch(templateService.deleteTemplate(template.id));
					await handleApiResultWithCallbacks({
						result,
						message: m.common_delete_failed({ resource: `${m.resource_template()} "${template.name}"` }),
						setLoadingState: (value) => (value ? null : (deletingId = null)),
						onSuccess: async () => {
							toast.success(m.common_delete_success({ resource: `${m.resource_template()} "${template.name}"` }));
							await queryClient.invalidateQueries({ queryKey: queryKeys.templates.all });
							deletingId = null;
						}
					});
				}
			}
		});
	}

	async function handleDownloadTemplate(template: Template) {
		downloadingId = template.id;

		const result = await tryCatch(templateService.download(template.id));
		await handleApiResultWithCallbacks({
			result,
			message: m.templates_download_failed(),
			setLoadingState: (value) => (value ? null : (downloadingId = null)),
			onSuccess: async () => {
				toast.success(m.templates_downloaded_success({ name: template.name }));
				await queryClient.invalidateQueries({ queryKey: queryKeys.templates.all });
				downloadingId = null;
			}
		});
	}
</script>

{#snippet TemplateName({ item }: { item: Template })}<TableIdentityCell
		icon={TemplateIcon}
		imageUrl={getThemedIconUrl(item.metadata, mode.current) ?? item.metadata?.iconUrl}
	>
		<ResourceNameLink
			hitArea="cell"
			class="flex min-w-0 items-center gap-2 font-medium hover:underline"
			href={templateHref(item)}
		>
			<div class="min-w-0">
				<span class="block truncate" title={item.name}>{item.name}</span><span class="block text-xs text-muted-foreground"
					>{templateKindLabel(item.kind)}</span
				>{#if item.description}<span
						class="block max-w-80 truncate text-xs font-normal text-muted-foreground"
						title={item.description}>{item.description}</span
					>{/if}
			</div>
		</ResourceNameLink>
	</TableIdentityCell>{/snippet}

{#snippet TemplateSource({ item }: { item: Template })}
	<div class="space-y-1">
		<Badge variant={item.isRemote ? 'blue' : 'gray'}>{item.isRemote ? m.templates_remote() : m.local()}</Badge
		>{#if item.registry?.name}<div class="max-w-48 truncate text-xs text-muted-foreground" title={item.registry.name}>
				{item.registry.name}
			</div>{/if}
	</div>
{/snippet}

{#snippet TemplateTags({ item }: { item: Template })}
	<div class="flex flex-wrap gap-1">
		{#each withOccurrenceKeys((item.metadata?.tags ?? []).slice(0, 3)) as tag (tag.key)}
			<Badge variant="outline">{tag.value}</Badge>
		{/each}
		{#if (item.metadata?.tags?.length ?? 0) > 3}<Badge variant="outline">+{item.metadata!.tags!.length - 3}</Badge>{/if}
	</div>
{/snippet}

{#snippet TemplateActions({ item }: { item: Template })}
	{@const localVersion =
		item.isRemote && item.metadata?.remoteUrl
			? templates.data.find((template) => !template.isRemote && template.metadata?.remoteUrl === item.metadata?.remoteUrl)
			: undefined}
	{#if picker}
		{#if canChoose(item)}
			<RowActionsMenu name={item.name}>
				<DropdownMenu.Item onclick={() => goto(templateHref(item))}>
					<MoveToFolderIcon class="size-4" />{m.common_use_template()}
				</DropdownMenu.Item>
			</RowActionsMenu>
		{/if}
	{:else}
		<RowActionsMenu name={item.name}>
			{@const detailsHref = resourceDetailHref(resolve('/(app)/projects/templates/[id]', { id: item.id }))}
			<DetailLinksMenu
				href={detailsHref}
				tabs={[{ value: 'overview', label: m.common_overview(), icon: OverviewIcon, href: detailsHref }]}
			/>
			{#if !item.isRemote && hasShownPermission('templates:update')}
				<DropdownMenu.Item
					onclick={() => goto(resourceDetailHref(resolve('/(app)/projects/templates/[id]/edit', { id: item.id })))}
				>
					<EditIcon class="size-4" />
					{m.common_edit()}
				</DropdownMenu.Item>
			{/if}

			{#if localVersion}<DropdownMenu.Item
					onclick={() => goto(resourceDetailHref(resolve('/(app)/projects/templates/[id]', { id: localVersion.id })))}
					>{m.templates_view_local_version()}</DropdownMenu.Item
				>{/if}
			{#if hasShownPermission('templates:read')}
				<IfPermitted perm={templateCreatePermission(item.kind)}>
					<DropdownMenu.Item onclick={() => goto(resourceDetailHref(templateAuthoringHref(item)))}>
						<MoveToFolderIcon class="size-4" />
						{m.common_use_template()}
					</DropdownMenu.Item>
				</IfPermitted>
			{/if}

			{#if (item.isRemote && canCreateTemplate) || (!item.isRemote && canDeleteTemplate)}
				<DropdownMenu.Separator />
			{/if}

			{#if item.isRemote && canCreateTemplate && !localVersion}
				<DropdownMenu.Item onclick={() => handleDownloadTemplate(item)} disabled={downloadingId === item.id}>
					{#if downloadingId === item.id}
						<Spinner class="size-4" />
					{:else}
						<DownloadIcon class="size-4" />
					{/if}
					{m.templates_download()}
				</DropdownMenu.Item>
			{:else if !item.isRemote && canDeleteTemplate}
				<DropdownMenu.Item variant="destructive" onclick={() => handleDeleteTemplate(item)} disabled={deletingId === item.id}>
					{#if deletingId === item.id}
						<Spinner class="size-4" />
					{:else}
						<TrashIcon class="size-4" />
					{/if}
					{m.templates_delete_template()}
				</DropdownMenu.Item>
			{/if}
		</RowActionsMenu>
	{/if}
{/snippet}

<ArcaneTable
	contract="templates"
	items={templates}
	{columns}
	selectionDisabled
	allowMobileList
	persistKey="arcane-template-gallery"
	bind:requestOptions
	bind:viewMode
	rowActions={TemplateActions}
>
	{#snippet mobileCard({ item })}
		<TemplateCard template={item} href={templateHref(item)}>
			{#snippet actions()}{@render TemplateActions({ item })}{/snippet}
		</TemplateCard>
	{/snippet}
	{#snippet emptyState()}
		<EmptyState
			icon={TemplateIcon}
			title={m.templates_no_templates()}
			actionLabel={canCreateTemplate ? m.templates_create_template() : undefined}
			actionHref={!picker && canCreateTemplate ? createHref : undefined}
		/>
	{/snippet}
</ArcaneTable>
