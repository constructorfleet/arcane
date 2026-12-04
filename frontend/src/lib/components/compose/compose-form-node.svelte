<script lang="ts">
	import { SvelteMap } from 'svelte/reactivity';
	import { isAlias, isMap, isScalar, isSeq } from 'yaml';

	import { ArcaneButton } from '#lib/components/arcane-button/index.js';
	import SearchableSelect from '#lib/components/form/searchable-select.svelte';
	import { Checkbox } from '#lib/components/ui/checkbox/index.js';
	import { Input } from '#lib/components/ui/input/index.js';
	import { m } from '#lib/paraglide/messages.js';

	import {
		composeFieldTypes,
		getComposeFormSchema,
		type ComposeFieldType,
		type SchemaObject
	} from '../code-editor/analysis/compose-schema.js';
	import ComposeFormNode from './compose-form-node.svelte';

	type Path = (string | number)[];
	type ScalarValue = string | number | boolean | null;
	type FieldValue = ScalarValue | string[] | Record<string, ScalarValue>;

	let {
		node,
		path,
		schema,
		readOnly,
		change,
		remove
	}: {
		node: unknown;
		path: Path;
		schema: SchemaObject;
		readOnly: boolean;
		change: (path: Path, value: FieldValue) => void;
		remove: (path: Path) => void;
	} = $props();

	let appended = $state<string[]>([]);
	const expanded = new SvelteMap<string, boolean>();
	let newKey = $state('');
	let typeChangeError = $state(false);
	const fields = $derived(getComposeFormSchema(schema, path));
	const mapEntries = $derived.by(() => {
		if (!isMap(node)) return [];
		const entries = node.items.flatMap(({ key, value }) =>
			isScalar(key) && typeof key.value === 'string' ? [{ key: key.value, value }] : []
		);
		return entries
			.filter(({ value }) => !readOnly || hasData(value))
			.sort((a, b) => {
				const left = appended.indexOf(a.key);
				const right = appended.indexOf(b.key);
				if (left === -1 && right === -1) return a.key.localeCompare(b.key);
				if (left === -1) return -1;
				if (right === -1) return 1;
				return left - right;
			});
	});
	const addable = $derived(fields.fields.filter((key) => !mapEntries.some((entry) => entry.key === key)));
	const scalar = $derived(isScalar(node) ? node.value : null);
	const scalarType = $derived(typeof scalar);
	const valueType = $derived(
		isMap(node)
			? 'object'
			: isSeq(node)
				? 'array'
				: scalar === null
					? 'null'
					: scalarType === 'number' && Number.isInteger(scalar) && fields.types.includes('integer')
						? 'integer'
						: scalarType
	);
	const label = $derived.by(() => {
		const key = path.at(-1);
		return typeof key === 'number' ? `${path.at(-2)} ${key + 1}` : (key ?? m.compose_form_label());
	});
	const mask = $derived(path[0] === 'services' && path[2] === 'environment' && path.length > 3);

	function hasData(value: unknown) {
		if (isMap(value) || isSeq(value)) return value.items.length > 0;
		return isScalar(value) ? value.value !== null && value.value !== '' : value !== null && value !== undefined;
	}

	function empty(type: ComposeFieldType | undefined): FieldValue {
		switch (type) {
			case 'object':
				return {};
			case 'array':
				return [];
			case 'boolean':
				return false;
			case 'integer':
			case 'number':
				return 0;
			case 'null':
				return null;
			default:
				return '';
		}
	}

	function convertMapping(preserveUnset: boolean): FieldValue | undefined {
		if (isMap(node)) {
			const entries: string[] = [];
			for (const { key, value } of node.items) {
				if (!isScalar(key) || typeof key.value !== 'string' || key.value.includes('=')) return;
				if (value !== null && (!isScalar(value) || (value.value !== null && typeof value.value === 'object'))) return;
				const entry = isScalar(value) ? value.value : null;
				entries.push(preserveUnset && entry === null ? key.value : `${key.value}=${entry ?? ''}`);
			}
			return entries;
		}
		if (isSeq(node)) {
			const entries = new Map<string, string | null>();
			for (const item of node.items) {
				if (!isScalar(item) || typeof item.value !== 'string') return;
				if (!item.value) continue;
				const separator = item.value.indexOf('=');
				const key = separator < 0 ? item.value : item.value.slice(0, separator);
				if (!key || entries.has(key)) return;
				entries.set(key, separator < 0 ? (preserveUnset ? null : '') : item.value.slice(separator + 1));
			}
			return Object.fromEntries(entries);
		}
	}

	function changeType(type: ComposeFieldType | undefined) {
		typeChangeError = false;
		if (!type || type === valueType) return;
		const mapping = (valueType === 'array' && type === 'object') || (valueType === 'object' && type === 'array');
		const next =
			mapping && (label === 'labels' || label === 'environment') ? convertMapping(label === 'environment') : convertValue(type);
		if (next === undefined) {
			typeChangeError = true;
			return;
		}
		change(path, next);
	}

	function convertValue(type: ComposeFieldType): FieldValue | undefined {
		if (!hasData(node)) return empty(type);
		if (!isScalar(node)) return;
		if (type === 'string' && (typeof scalar === 'number' || typeof scalar === 'boolean')) return String(scalar);
		if (type === 'boolean') {
			if (scalar === 'true') return true;
			if (scalar === 'false') return false;
		}
		if (type === 'number' || type === 'integer') {
			const number =
				typeof scalar === 'string' && /^[+-]?(?:\d+(?:\.\d*)?|\.\d+)(?:e[+-]?\d+)?$/i.test(scalar) ? Number(scalar) : scalar;
			if (typeof number !== 'number' || !Number.isFinite(number)) return;
			if ((type === 'integer' || Number.isInteger(number)) && !Number.isSafeInteger(number)) return;
			return number;
		}
	}

	function activate(key: string) {
		if (!key || mapEntries.some((entry) => entry.key === key)) return;
		const next = [...path, key];
		const field = getComposeFormSchema(schema, next);
		appended = [...appended, key];
		change(next, field.enumValues[0] ?? empty(field.types[0]));
		newKey = '';
	}

	function addItem(index: number) {
		const next = [...path, index];
		const item = getComposeFormSchema(schema, next);
		change(next, item.enumValues[0] ?? empty(item.types[0]));
	}

	function removeField(key: string) {
		appended = appended.filter((field) => field !== key);
		expanded.delete(key);
		remove([...path, key]);
	}

	function changeNumber(input: HTMLInputElement) {
		if (Number.isFinite(input.valueAsNumber)) change(path, input.valueAsNumber);
	}
</script>

{#if isMap(node)}
	<div class="space-y-2">
		{#each mapEntries as field (field.key)}
			<details
				bind:open={
					() =>
						expanded.get(field.key) ?? (readOnly || appended.includes(field.key) || (!isMap(field.value) && !isSeq(field.value))),
					(open) => expanded.set(field.key, open)
				}
				class="rounded-md border border-border"
			>
				<summary class="cursor-pointer px-3 py-2 text-sm font-medium"><code class="wrap-break-word">{field.key}</code></summary>
				<div class="space-y-2 px-3 pb-3">
					<ComposeFormNode node={field.value} path={[...path, field.key]} {schema} {readOnly} {change} {remove} />
					{#if !readOnly}
						<ArcaneButton
							action="base"
							tone="ghost"
							size="sm"
							customLabel={m.common_remove()}
							aria-label={m.compose_form_remove_field({ field: field.key })}
							onclick={() => removeField(field.key)}
						/>
					{/if}
				</div>
			</details>
		{/each}
		{#if !readOnly}
			{#if addable.length}
				<SearchableSelect
					items={addable.map((key) => ({ value: key, label: key }))}
					onSelect={activate}
					selectText={m.compose_form_add_field()}
					aria-label={m.compose_form_add_field()}
					menuWidth="wide"
					showCheckboxes={false}
				/>
			{/if}
			{#if fields.namedKeys || !fields.types.length}
				<div class="flex items-center gap-2">
					<Input
						bind:value={newKey}
						aria-label={m.compose_form_field_name()}
						placeholder={m.compose_form_field_name()}
						onkeydown={(event) => {
							if (event.key === 'Enter') {
								event.preventDefault();
								activate(newKey.trim());
							}
						}}
					/>
					<ArcaneButton
						action="base"
						tone="outline"
						size="sm"
						disabled={!newKey.trim() || mapEntries.some(({ key }) => key === newKey.trim())}
						customLabel={m.common_add()}
						onclick={() => activate(newKey.trim())}
					/>
				</div>
			{/if}
		{/if}
	</div>
{:else if isSeq(node)}
	<ol class="space-y-2">
		{#each node.items as item, index (index)}
			{#if !readOnly || hasData(item)}
				<li class="space-y-2 border-s border-border ps-3">
					<ComposeFormNode node={item} path={[...path, index]} {schema} {readOnly} {change} {remove} />
					{#if !readOnly}
						<ArcaneButton
							action="base"
							tone="ghost"
							size="sm"
							customLabel={m.common_remove()}
							onclick={() => remove([...path, index])}
						/>
					{/if}
				</li>
			{/if}
		{/each}
	</ol>
	{#if !readOnly}
		<ArcaneButton
			action="base"
			tone="outline"
			size="sm"
			customLabel={m.compose_form_add_item()}
			onclick={() => addItem(node.items.length)}
		/>
	{/if}
{:else if readOnly || isAlias(node)}
	<code class="block text-sm wrap-break-word whitespace-pre-wrap"
		>{mask && readOnly ? '••••••' : isAlias(node) ? `*${node.source}` : String(scalar ?? '')}</code
	>
{:else if scalarType === 'boolean'}
	<Checkbox aria-label={label} checked={scalar === true} onCheckedChange={(checked) => change(path, checked)} />
{:else if scalarType === 'number'}
	<Input
		type="number"
		step="any"
		aria-label={label}
		value={Number(scalar)}
		onchange={(event) => changeNumber(event.currentTarget)}
	/>
{:else if fields.enumValues.length && (!scalar || fields.enumValues.includes(String(scalar)))}
	<SearchableSelect
		items={fields.enumValues.map((value) => ({ value, label: value }))}
		value={String(scalar ?? '')}
		onSelect={(value) => change(path, value)}
		menuWidth="wide"
		showCheckboxes={false}
	/>
{:else}
	<Input aria-label={label} value={String(scalar ?? '')} onchange={(event) => change(path, event.currentTarget.value)} />
{/if}

{#if !readOnly && path.length && !isAlias(node) && (fields.types.length !== 1 || (scalar === null && !isMap(node) && !isSeq(node)))}
	{@const types = fields.types.length ? fields.types : composeFieldTypes}
	{#if types.length > 1 || (scalar === null && !isMap(node) && !isSeq(node))}
		<SearchableSelect
			items={types.map((type) => ({ value: type, label: type }))}
			value={valueType}
			selectText={m.compose_form_value_type()}
			aria-label={m.compose_form_value_type()}
			menuWidth="wide"
			showCheckboxes={false}
			onSelect={(type) => changeType(types.find((value) => value === type))}
		/>
		{#if typeChangeError}<p role="alert" class="text-xs text-destructive">{m.compose_form_type_conversion_failed()}</p>{/if}
	{/if}
{/if}
