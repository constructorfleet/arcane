<script lang="ts">
	import type { SVGAttributes } from 'svelte/elements';

	let props: SVGAttributes<SVGSVGElement> = $props();
</script>

<svg width="1em" height="1em" viewBox="0 0 24 24" fill="none" {...props}>
	<circle cx="12" cy="12" r="10" stroke="currentColor" stroke-width="2" stroke-dasharray="50 13" />
</svg>

<style>
	svg {
		animation: loading-ring 0.85s linear infinite;
	}

	@keyframes loading-ring {
		to {
			transform: rotate(360deg);
		}
	}

	@media (prefers-reduced-motion: reduce) {
		svg {
			animation: none !important;
		}
	}
</style>
