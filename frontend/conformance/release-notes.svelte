<script lang="ts">
	import ReleaseNotes from '../src/lib/components/release-notes.svelte';

	const initial =
		`# Before table

Before content.

| Name | Count |
| :--- | ---: |
| [reference][docs] | 7 |

After first table.

> [!NOTE]
> | Alert name | Detail |
> | --- | --- |
> | alert record | preserved |

After alert.

<table aria-label="Raw outer" data-table-contract="forged"><caption>Raw caption</caption><tbody><tr><th scope="row">Outer row</th><td><table aria-label="Raw inner"><tbody><tr><td>Inner record</td></tr></tbody></table></td></tr></tbody></table>

After nested table.

[docs]: https://example.test/docs

<a href="javascript:globalThis.releaseNotesUnsafe=true" onclick="globalThis.releaseNotesUnsafe=true">Unsafe link</a>
<img src="data:," onerror="globalThis.releaseNotesUnsafe=true">
` +
		'<scr' +
		'ipt>globalThis.releaseNotesUnsafe=true</scr' +
		'ipt>';
	let markdown = $state(initial);
	let visible = $state(true);
</script>

<main class="min-h-screen bg-background p-4 text-foreground">
	<button onclick={() => (markdown = '| New name | Value |\n| --- | --- |\n| Replacement record | 9 |')}>Replace markdown</button>
	<button onclick={() => (visible = !visible)}>{visible ? 'Unmount notes' : 'Mount notes'}</button>
	{#if visible}<ReleaseNotes {markdown} />{/if}
</main>
