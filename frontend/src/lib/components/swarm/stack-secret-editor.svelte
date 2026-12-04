<script lang="ts">
	import { ArcaneButton } from '#lib/components/arcane-button/index.js';
	import CodePanel from '#lib/components/code-panel.svelte';
	import { Textarea } from '#lib/components/ui/textarea/index.js';
	import { m } from '#lib/paraglide/messages.js';
	import { extractApiErrorMessage } from '#lib/utils/api.js';
	import { tryCatch } from '#lib/utils/try-catch.js';
	import { detectWorkspaceFileLanguage } from '#lib/utils/workspace-files.js';

	let {
		loadValue,
		onChange,
		label,
		filePath,
		replacement = false,
		needsSopsKey = false
	}: {
		loadValue: () => Promise<string>;
		onChange?: (value: string) => void;
		label: string;
		filePath?: string;
		replacement?: boolean;
		needsSopsKey?: boolean;
	} = $props();
	let shownValue = $state<string>();
	let loading = $state(false);
	let error = $state('');

	async function toggleValue() {
		if (shownValue !== undefined) {
			shownValue = undefined;
			return;
		}
		loading = true;
		error = '';
		const result = await tryCatch(loadValue());
		loading = false;
		if (result.error === null) {
			shownValue = result.data;
		} else {
			error = extractApiErrorMessage(result.error);
		}
	}
</script>

<div class="flex flex-col gap-3 p-4">
	{#if replacement}
		<p class="text-sm text-muted-foreground">{m.swarm_secret_replacement_hint()}</p>
	{/if}
	{#if needsSopsKey}
		<p class="text-sm text-muted-foreground">{m.swarm_secret_needs_sops_key()}</p>
	{/if}
	<div class="flex flex-wrap gap-2">
		<ArcaneButton
			action="base"
			tone="outline"
			{loading}
			customLabel={shownValue === undefined
				? replacement
					? m.swarm_secret_enter_replacement()
					: m.reveal_value()
				: m.hide_secret_value()}
			onclick={toggleValue}
		/>
		{#if onChange && !replacement && shownValue === undefined && (needsSopsKey || error)}
			<ArcaneButton
				action="base"
				tone="outline"
				disabled={loading}
				customLabel={m.swarm_secret_enter_replacement()}
				onclick={() => {
					error = '';
					shownValue = '';
				}}
			/>
		{/if}
	</div>
	{#if shownValue !== undefined && filePath}
		<div role="region" aria-label={label}>
			<CodePanel
				title={label}
				variant="plain"
				language={detectWorkspaceFileLanguage(filePath, shownValue)}
				validationMode="none"
				bind:value={
					() => shownValue ?? '',
					(value) => {
						if (shownValue === value) return;
						shownValue = value;
						onChange?.(value);
					}
				}
				autoHeight
				readOnly={!onChange}
			/>
		</div>
	{:else if shownValue !== undefined && !onChange}
		<pre class="overflow-auto whitespace-pre-wrap"><code>{shownValue}</code></pre>
	{:else if shownValue !== undefined}
		<Textarea
			value={shownValue}
			aria-label={label}
			autocomplete="off"
			spellcheck={false}
			mono
			oninput={(event) => {
				shownValue = event.currentTarget.value;
				onChange?.(shownValue);
			}}
		/>
	{/if}
	{#if error}
		<p role="alert" class="text-destructive">{error}</p>
	{/if}
</div>
