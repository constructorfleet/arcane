<script lang="ts">
	import { ArcaneButton } from '#lib/components/arcane-button/index.js';
	import * as Card from '#lib/components/ui/card/index.js';
	import * as CodeBlock from '#lib/components/ui/code-block/index.js';
	import { CopyButton } from '#lib/components/ui/copy-button/index.js';
	import { useHighlightedCode } from '#lib/hooks/use-highlighted-code.svelte.js';
	import { CodeIcon, EyeOffIcon, EyeOnIcon } from '#lib/icons/index.js';
	import { m } from '#lib/paraglide/messages.js';
	import { isSensitiveEnvKey } from '#lib/utils/formatting.js';

	let { data, description }: { data: object; description?: string } = $props();
	let showSecrets = $state(false);

	function maskEnvironment(key: string, value: unknown) {
		if (key.toLowerCase() !== 'env' || !Array.isArray(value)) return value;
		return value.map((entry: unknown) => {
			if (typeof entry !== 'string') return entry;
			const separator = entry.indexOf('=');
			if (separator === -1) return entry;
			const name = entry.slice(0, separator);
			return isSensitiveEnvKey(name, entry.slice(separator + 1)) ? `${name}=********` : entry;
		});
	}

	const rawJson = $derived(JSON.stringify(data, null, 2));
	const maskedJson = $derived(JSON.stringify(data, maskEnvironment, 2));
	const hasSensitive = $derived(rawJson !== maskedJson);
	const json = $derived(showSecrets ? rawJson : maskedJson);

	const jsonLines = useHighlightedCode(
		() => json,
		() => 'json'
	);
</script>

<Card.Root>
	<Card.Header icon={CodeIcon}>
		<div class="flex flex-col space-y-1.5">
			<Card.Title>
				<h2>{m.containers_inspect_title()}</h2>
			</Card.Title>
			{#if description}<Card.Description>{description}</Card.Description>{/if}
		</div>
		<div class="ml-auto flex gap-2">
			{#if hasSensitive}
				<ArcaneButton
					action="base"
					icon={showSecrets ? EyeOffIcon : EyeOnIcon}
					customLabel={showSecrets ? m.common_hide() : m.common_show()}
					onclick={() => (showSecrets = !showSecrets)}
				/>
			{/if}
			<CopyButton text={json} variant="outline" size="default">
				{m.common_copy_json()}
			</CopyButton>
		</div>
	</Card.Header>
	<CodeBlock.Root size="sm" variant="ghost">
		<CodeBlock.Content>
			{#each jsonLines.current as line, index (index)}
				<CodeBlock.Line code={line} />
			{/each}
		</CodeBlock.Content>
	</CodeBlock.Root>
</Card.Root>
