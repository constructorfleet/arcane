<script lang="ts">
	import { asset } from '$app/paths';
	import { mode } from 'mode-watcher';

	import { m } from '#lib/paraglide/messages.js';
	import { cn } from '#lib/utils.js';
	import { customLogoHash } from '#lib/utils/branding.js';
	import { getApplicationLogo } from '#lib/utils/docker.js';

	let { isCollapsed }: { isCollapsed: boolean } = $props();

	const customHash = $derived(customLogoHash(!isCollapsed));
	const defaultLogo = $derived(asset(isCollapsed ? 'branding/barnabee-static.webp' : 'branding/hivemind-full.png'));
	const logoUrl = $derived(
		customHash ? getApplicationLogo(!isCollapsed, mode.current === 'dark', { custom: customHash }) : defaultLogo
	);
</script>

<div class={cn('flex w-full shrink-0 items-center justify-center', isCollapsed ? 'h-11' : 'min-h-16')}>
	<img
		src={logoUrl}
		alt={m.layout_title()}
		class={cn('object-contain drop-shadow-sm', isCollapsed ? 'size-9' : 'h-16 w-full')}
		width={isCollapsed ? 36 : 256}
		height={isCollapsed ? 36 : 64}
	/>
</div>
