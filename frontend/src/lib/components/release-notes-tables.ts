import { tick, mount, unmount } from 'svelte';

import ReleaseNotesTable from './release-notes-table.svelte';

// Upgrade sanitized Markdown tables without splitting surrounding alerts or lists.
export function renderReleaseNotesTables(element: HTMLElement) {
	const instances: ReturnType<typeof mount>[] = [];
	const renderedTables = new WeakSet<HTMLTableElement>();
	let active = true;

	async function replaceTables(root: HTMLElement) {
		if (!active) return;
		const tables = Array.from(root.querySelectorAll<HTMLTableElement>('table')).filter((table) => {
			if (renderedTables.has(table)) return false;
			let ancestor = table.parentElement?.closest('table');
			while (ancestor && root.contains(ancestor)) {
				if (!renderedTables.has(ancestor)) return false;
				ancestor = ancestor.parentElement?.closest('table');
			}
			return true;
		});
		for (const table of tables) {
			if (!active) return;
			const target = table.ownerDocument.createElement('div');
			table.replaceWith(target);
			instances.push(mount(ReleaseNotesTable, { target, props: { source: table } }));
			await tick();
			const renderedTable = target.querySelector('table');
			if (renderedTable) renderedTables.add(renderedTable);
			await replaceTables(target);
		}
	}

	void replaceTables(element);
	return () => {
		active = false;
		for (const instance of instances.toReversed()) void unmount(instance);
	};
}
