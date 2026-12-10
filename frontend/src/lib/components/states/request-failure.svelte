<script lang="ts">
	import { ArcaneButton } from '#lib/components/arcane-button/index.js';
	import * as Alert from '#lib/components/ui/alert/index.js';
	import { AlertIcon } from '#lib/icons/index.js';
	import { m } from '#lib/paraglide/messages.js';
	import { requestErrorDetail } from '#lib/utils/api.js';

	let {
		title,
		error,
		onRetry,
		variant = 'warning-subtle',
		class: className
	}: {
		title: string;
		error?: unknown;
		onRetry?: () => unknown;
		variant?: 'warning-subtle' | 'destructive-subtle';
		class?: string;
	} = $props();

	const detail = $derived(requestErrorDetail(title, error));
</script>

<Alert.Root {variant} size="sm" icon={AlertIcon} class={className}>
	<div class="flex flex-wrap items-center justify-between gap-2">
		<div class="min-w-0 wrap-anywhere">
			<Alert.Title>{title}</Alert.Title>
			{#if detail}
				<Alert.Description class="whitespace-pre-line">{detail}</Alert.Description>
			{/if}
		</div>
		{#if onRetry}
			<ArcaneButton
				action="refresh"
				customLabel={m.common_retry()}
				onClickPromise={async () => {
					await onRetry?.();
				}}
			/>
		{/if}
	</div>
</Alert.Root>
