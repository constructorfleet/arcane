<script lang="ts">
	import * as Table from '#lib/components/ui/table/index.js';
	import { cn } from '#lib/utils.js';

	let { source }: { source: HTMLTableElement } = $props();

	const sections = $derived(
		Array.from(source.children).filter(
			(element): element is HTMLTableSectionElement =>
				element.tagName === 'THEAD' || element.tagName === 'TBODY' || element.tagName === 'TFOOT'
		)
	);
	const caption = $derived(source.caption?.innerHTML);
	const sectionComponents = { THEAD: Table.Header, TBODY: Table.Body, TFOOT: Table.Footer };
</script>

<div class="min-w-0 overflow-x-auto">
	<Table.Root
		contract="release-notes-metadata"
		id={source.id || undefined}
		aria-label={source.getAttribute('aria-label') ?? undefined}
		aria-describedby={source.getAttribute('aria-describedby') ?? undefined}
	>
		{#if caption}<Table.Caption><!-- eslint-disable-next-line svelte/no-at-html-tags -->{@html caption}</Table.Caption>{/if}
		{#each sections as section}
			{@const Section = sectionComponents[section.tagName as keyof typeof sectionComponents]}
			<Section>
				{#each Array.from(section.rows) as row}
					<Table.Row variant="static" id={row.id || undefined}>
						{#each Array.from(row.cells) as cell}
							{@const Cell = cell.tagName === 'TH' ? Table.Head : Table.Cell}
							{@const alignment = cell.style.textAlign || cell.align}
							<Cell
								id={cell.id || undefined}
								colspan={cell.colSpan}
								rowspan={cell.rowSpan}
								scope={(cell.getAttribute('scope') as 'row' | 'col' | 'rowgroup' | 'colgroup' | null) ?? undefined}
								headers={cell.getAttribute('headers') ?? undefined}
								class={cn(
									alignment === 'left' && 'text-left',
									alignment === 'right' && 'text-right',
									alignment === 'center' && 'text-center',
									alignment === 'start' && 'text-start',
									alignment === 'end' && 'text-end',
									alignment === 'justify' && 'text-justify'
								)}
							>
								<!-- Already sanitized by the owning release notes renderer. -->
								<!-- eslint-disable-next-line svelte/no-at-html-tags -->
								{@html cell.innerHTML}
							</Cell>
						{/each}
					</Table.Row>
				{/each}
			</Section>
		{/each}
	</Table.Root>
</div>
