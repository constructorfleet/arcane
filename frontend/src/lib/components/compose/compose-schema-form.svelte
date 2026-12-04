<script lang="ts">
	import { untrack } from 'svelte';
	import { isMap, parseDocument } from 'yaml';

	import SearchableSelect from '#lib/components/form/searchable-select.svelte';
	import { m } from '#lib/paraglide/messages.js';

	import { getComposeSchemaContext } from '../code-editor/analysis/compose-schema.js';
	import type { ComposeResourceScope, EditorContext } from '../code-editor/analysis/types.js';
	import ComposeFormNode from './compose-form-node.svelte';

	let {
		value = $bindable(''),
		readOnly = false,
		initialService,
		resource,
		service,
		target
	}: {
		value?: string;
		readOnly?: boolean;
		initialService?: string;
		resource?: ComposeResourceScope;
		service?: string;
		target?: EditorContext['composeTarget'];
	} = $props();

	const schema = $derived(getComposeSchemaContext(target).schema);
	let selected = $state(untrack(() => initialService ?? ''));
	let editError = $state('');
	const document = $derived(parseDocument(value));
	const services = $derived(document.get('services', true));
	const serviceOptions = $derived(
		isMap(services) ? [...services.items].map(({ key }) => String(key)).sort((a, b) => a.localeCompare(b)) : []
	);
	const selectedService = $derived(service ?? (serviceOptions.includes(selected) ? selected : undefined));
	const path = $derived.by(() => {
		if (resource) return [resource.kind, resource.key];
		return selectedService === undefined ? [] : ['services', selectedService];
	});
	const active = $derived(path.length ? document.getIn(path, true) : document.contents);

	function change(path: (string | number)[], input: unknown) {
		try {
			const next = parseDocument(value);
			if (next.errors.length) return;
			if (resource && next.getIn([resource.kind, resource.key]) == null) next.setIn([resource.kind, resource.key], {});
			next.setIn(path, input);
			value = next.toString();
			editError = '';
		} catch {
			editError = m.compose_form_edit_failed();
		}
	}

	function remove(path: (string | number)[]) {
		try {
			const next = parseDocument(value);
			if (next.errors.length) return;
			next.deleteIn(path);
			value = next.toString();
			editError = '';
		} catch {
			editError = m.compose_form_edit_failed();
		}
	}
</script>

<div class="min-h-0 flex-1 space-y-4 overflow-auto p-4" role="region" aria-label={m.compose_form_label()}>
	{#if !schema && !readOnly}
		<p role="status">{m.compose_form_schema_unavailable()}</p>
	{:else if document.errors.length || (document.contents !== null && !isMap(document.contents))}
		<p role="status">{m.compose_form_invalid_yaml()}</p>
	{:else if resource && !document.hasIn(path)}
		<p role="status">{m.compose_resource_missing()}</p>
	{:else if service && !isMap(active)}
		<p role="status">{m.compose_form_service_missing()}</p>
	{:else}
		{#if !service && !resource && serviceOptions.length}
			<SearchableSelect
				items={[
					{ value: '', label: m.compose_form_file_scope() },
					...serviceOptions.map((name) => ({ value: name, label: name }))
				]}
				value={selected}
				selectText={m.compose_form_file_scope()}
				aria-label={m.compose_form_file_scope()}
				onSelect={(value) => (selected = value)}
				menuWidth="wide"
				showCheckboxes={false}
			/>
		{/if}
		{#if editError}<p role="alert" class="text-destructive">{editError}</p>{/if}
		{#key selectedService}
			<ComposeFormNode
				node={resource && !isMap(active) ? document.createNode({}) : (active ?? document.createNode({}))}
				{path}
				schema={schema ?? {}}
				{readOnly}
				{change}
				{remove}
			/>
		{/key}
	{/if}
</div>
