<script lang="ts">
	import type { Snippet } from 'svelte';

	import type { CodeLanguage } from '#lib/components/code-editor/analysis/types.js';
	import CodePanel from '#lib/components/code-panel.svelte';
	import * as Card from '#lib/components/ui/card/index.js';
	import { CopyButton } from '#lib/components/ui/copy-button/index.js';
	import { CodeIcon } from '#lib/icons/index.js';
	import { m } from '#lib/paraglide/messages.js';

	let {
		title,
		value,
		language,
		description,
		copyLabel = m.common_copy(),
		actions
	}: {
		title: string;
		value: string;
		language: CodeLanguage;
		description?: string;
		copyLabel?: string;
		actions?: Snippet;
	} = $props();
</script>

<Card.Root>
	<Card.Header icon={CodeIcon}>
		<div class="flex flex-col space-y-1.5">
			<Card.Title><h2>{title}</h2></Card.Title>
			{#if description}<Card.Description>{description}</Card.Description>{/if}
		</div>
		<div class="ml-auto flex gap-2">
			{@render actions?.()}
			<CopyButton text={value} variant="outline" size="default">{copyLabel}</CopyButton>
		</div>
	</Card.Header>
	<CodePanel {title} {value} {language} validationMode="none" variant="plain" statusBar={false} autoHeight readOnly />
</Card.Root>
