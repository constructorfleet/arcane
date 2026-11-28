import type {} from '../../frontend/src/app.d.ts';
import { readFileSync, readdirSync } from 'node:fs';
import { createRequire } from 'node:module';
import { dirname, posix } from 'node:path';
import { fileURLToPath } from 'node:url';

import { expect, test } from '@playwright/test';

import { expectIdentityRows } from './fixtures/icons.js';

import {
	tableContracts,
	type TableContract
} from '../../frontend/src/lib/components/arcane-table/table-contracts.js';

const sourceRoot = fileURLToPath(new URL('../../frontend/src/', import.meta.url));
const require = createRequire(new URL('../../frontend/package.json', import.meta.url));
const { parse } = require('svelte/compiler') as {
	parse(this: void, source: string, options: { modern: true; filename: string }): unknown;
};
type Node = Record<string, unknown>;

function nodes(value: unknown): Node[] {
	if (Array.isArray(value)) return value.flatMap(nodes);
	if (value === null || typeof value !== 'object') return [];
	const node = value as Node;
	return [node, ...Object.values(node).flatMap(nodes)];
}

function field(value: unknown, key: string): unknown {
	if (value === null || typeof value !== 'object') return undefined;
	return (value as Node)[key];
}

function bareCellAnchors(
	value: unknown,
	controls: string[],
	controlled = false,
	inCell = false
): Node[] {
	if (Array.isArray(value))
		return value.flatMap((child) => bareCellAnchors(child, controls, controlled, inCell));
	if (value === null || typeof value !== 'object') return [];
	const node = value as Node;
	const inControl =
		controlled ||
		(node.type === 'Component' &&
			controls.some(
				(name) => String(node.name) === name || String(node.name).startsWith(name + '.')
			));
	const cell =
		inCell ||
		(node.type === 'Component' && String(node.name).endsWith('.Cell')) ||
		(node.type === 'SnippetBlock' && String(field(node.expression, 'name')).endsWith('Cell'));
	if (node.type === 'RegularElement' && node.name === 'a' && !inControl && cell) return [node];
	return Object.values(node).flatMap((child) => bareCellAnchors(child, controls, inControl, cell));
}

function iconAliases(ast: Node[], expression: unknown, seenNames = new Set<string>()): string[] {
	const iconImports = new Map<string, string>();
	for (const declaration of ast.filter(
		(node) =>
			node.type === 'ImportDeclaration' &&
			String(field(node.source, 'value')).includes('/icons/index')
	)) {
		for (const specifier of nodes(declaration.specifiers)) {
			const local = field(specifier.local, 'name'),
				exported = field(specifier.imported, 'name');
			if (typeof local === 'string' && typeof exported === 'string')
				iconImports.set(local, exported);
		}
	}
	const found: string[] = [];
	for (const identifier of nodes(expression).filter((node) => node.type === 'Identifier')) {
		const name = String(identifier.name);
		if (seenNames.has(name)) continue;
		seenNames.add(name);
		const alias = iconImports.get(name);
		if (alias) found.push(alias);
		else {
			const variable = ast.find(
				(node) => node.type === 'VariableDeclarator' && field(node.id, 'name') === name
			);
			if (variable) found.push(...iconAliases(ast, variable.init, seenNames));
			const callback = ast.find(
				(node) => node.type === 'FunctionDeclaration' && field(node.id, 'name') === name
			);
			if (callback) found.push(...iconAliases(ast, callback.body, seenNames));
		}
	}
	return found;
}

function rendersIdentity(
	filename: string,
	subtree?: unknown,
	seen = new Set<string>(),
	policy?: { icons: readonly string[]; dynamic: boolean }
): boolean {
	const ast = nodes(parse(readFileSync(sourceRoot + filename, 'utf8'), { modern: true, filename }));
	const target = subtree ?? ast;
	const children = nodes(target);
	let position = 'all';
	const first = children.find((node) => typeof node.start === 'number');
	const component = field(subtree, 'name');
	if (typeof first?.start === 'number') position = String(first.start);
	else if (typeof component === 'string') position = component;
	const signature = filename + ':' + position;
	if (seen.has(signature)) return false;
	seen.add(signature);
	const rendered = new Set(
		children.filter((node) => node.type === 'Component').map((node) => node.name)
	);
	for (const imported of ast.filter((node) => node.type === 'ImportDeclaration')) {
		const path = field(imported.source, 'value');
		if (typeof path !== 'string' || !path.endsWith('.svelte')) continue;
		const used = nodes(imported.specifiers).some(
			(node) => node.type === 'ImportDefaultSpecifier' && rendered.has(field(node.local, 'name'))
		);
		if (!used) continue;
		if (path.endsWith('/table-identity-cell.svelte')) {
			if (!policy) return true;
			const names = nodes(imported.specifiers).map((node) => field(node.local, 'name'));
			const identities = children.filter(
				(node) => node.type === 'Component' && names.includes(node.name)
			);
			return (
				identities.length > 0 &&
				identities.every((identity) => {
					const attribute = nodes(identity.attributes).find(
						(node) => node.type === 'Attribute' && node.name === 'icon'
					);
					const aliases = iconAliases(ast, attribute?.value).filter(
						(alias) => alias !== 'LoadingSpinnerIcon'
					);
					if (!aliases.length) return policy.dynamic;
					return aliases.every((alias) => policy.icons.includes(alias));
				})
			);
		}
		let targetFile: string;
		if (path.startsWith('#lib/')) targetFile = 'lib/' + path.slice(5);
		else if (path.startsWith('.')) targetFile = posix.normalize(dirname(filename) + '/' + path);
		else continue;
		if (rendersIdentity(targetFile, undefined, seen, policy)) return true;
	}
	for (const render of children.filter((node) => node.type === 'RenderTag')) {
		const callee = field(render.expression, 'callee');
		const snippet = ast.find(
			(node) =>
				node.type === 'SnippetBlock' && field(node.expression, 'name') === field(callee, 'name')
		);
		if (snippet && rendersIdentity(filename, snippet.body, seen, policy)) return true;
	}
	return false;
}

function textAttribute(node: Node, name: string): unknown {
	const attribute = nodes(node.attributes).find(
		(item) => item.type === 'Attribute' && item.name === name
	);
	return nodes(attribute?.value).find((item) => item.type === 'Text')?.data;
}

function primaryIdentityProblem(id: string, contract: TableContract): string | undefined {
	if (!contract.identity) return;
	const filename = contract.owner;
	const aliases =
		typeof contract.identity.icon === 'string' ? [contract.identity.icon] : contract.identity.icon;
	const policy = { icons: aliases, dynamic: typeof contract.identity.icon !== 'string' };
	const ast = nodes(parse(readFileSync(sourceRoot + filename, 'utf8'), { modern: true, filename }));
	const column = ast.find(
		(node) =>
			node.type === 'ObjectExpression' &&
			Array.isArray(node.properties) &&
			node.properties.some((property) => {
				const key = field(property, 'key');
				return (
					(field(key, 'name') === 'accessorKey' || field(key, 'name') === 'id') &&
					field(field(property, 'value'), 'value') === contract.identity?.column
				);
			})
	);
	if (column) {
		const cell = nodes(column.properties).find(
			(node) => node.type === 'Property' && field(node.key, 'name') === 'cell'
		);
		const name = field(cell?.value, 'name');
		const snippet = ast.find(
			(node) => node.type === 'SnippetBlock' && field(node.expression, 'name') === name
		);
		if (snippet && rendersIdentity(filename, snippet.body, new Set(), policy)) return;
		if (
			typeof name === 'string' &&
			rendersIdentity(filename, { type: 'Component', name }, new Set(), policy)
		)
			return;
		return (
			id +
			': primary column ' +
			contract.identity.column +
			' cell ' +
			String(name) +
			' lacks shared identity renderer'
		);
	}
	const roots = ast.filter(
		(node) => node.type === 'Component' && textAttribute(node, 'contract') === id
	);
	const cells = roots
		.flatMap(nodes)
		.filter(
			(node) =>
				node.type === 'Component' &&
				String(node.name).endsWith('.Cell') &&
				textAttribute(node, 'data-column-id') === contract.identity?.column
		);
	if (!cells.length)
		return (
			id + ': no ColumnSpec cell or direct Table.Cell data-column-id=' + contract.identity.column
		);
	if (cells.some((cell) => !rendersIdentity(filename, cell, new Set(), policy)))
		return id + ': direct identity cell lacks shared renderer';
}

function rendersPrimaryHref(
	filename: string,
	subtree?: unknown,
	seen = new Set<string>()
): boolean {
	const ast = nodes(parse(readFileSync(sourceRoot + filename, 'utf8'), { modern: true, filename }));
	const children = nodes(subtree ?? ast);
	const first = children.find((node) => typeof node.start === 'number');
	const position = typeof first?.start === 'number' ? String(first.start) : 'all';
	const signature = filename + ':' + position;
	if (seen.has(signature)) return false;
	seen.add(signature);
	for (const imported of ast.filter((node) => node.type === 'ImportDeclaration')) {
		const path = field(imported.source, 'value');
		if (typeof path !== 'string' || !path.endsWith('.svelte')) continue;
		const name = nodes(imported.specifiers).find((node) => node.type === 'ImportDefaultSpecifier');
		const components = children.filter(
			(node) => node.type === 'Component' && node.name === field(name?.local, 'name')
		);
		if (!components.length) continue;
		if (path.endsWith('/resource-name-link.svelte')) {
			if (
				components.some((node) =>
					nodes(node.attributes).some(
						(attribute) => attribute.type === 'Attribute' && attribute.name === 'href'
					)
				)
			)
				return true;
			continue;
		}
		let target: string;
		if (path.startsWith('#lib/')) target = 'lib/' + path.slice(5);
		else if (path.startsWith('.')) target = posix.normalize(dirname(filename) + '/' + path);
		else continue;
		if (rendersPrimaryHref(target, undefined, seen)) return true;
	}
	for (const render of children.filter((node) => node.type === 'RenderTag')) {
		const callee = field(render.expression, 'callee');
		const snippet = ast.find(
			(node) =>
				node.type === 'SnippetBlock' && field(node.expression, 'name') === field(callee, 'name')
		);
		if (snippet && rendersPrimaryHref(filename, snippet.body, seen)) return true;
	}
	return false;
}

function mobileIdentityProblem(id: string, contract: TableContract): string | undefined {
	if (!contract.identity) return;
	const filename = contract.owner;
	const ast = nodes(parse(readFileSync(sourceRoot + filename, 'utf8'), { modern: true, filename }));
	const allowed: readonly string[] =
		typeof contract.identity.icon === 'string' ? [contract.identity.icon] : contract.identity.icon;
	const policy = { icons: allowed, dynamic: typeof contract.identity.icon !== 'string' };
	const cardNames: string[] = [];
	for (const imported of ast.filter((node) => node.type === 'ImportDeclaration')) {
		const path = field(imported.source, 'value');
		if (typeof path !== 'string') continue;
		for (const specifier of nodes(imported.specifiers)) {
			const local = field(specifier.local, 'name');
			if (typeof local !== 'string') continue;
			if (
				path.endsWith('/universal-mobile-card.svelte') ||
				field(specifier.imported, 'name') === 'UniversalMobileCard'
			)
				cardNames.push(local);
		}
	}
	const roots = ast.filter(
		(node) => node.type === 'Component' && textAttribute(node, 'contract') === id
	);
	for (const root of roots) {
		const mobileAttribute = nodes(root.attributes).find(
			(node) => node.type === 'Attribute' && node.name === 'mobileCard'
		);
		if (!mobileAttribute) continue;
		const name = nodes(mobileAttribute.value).find((node) => node.type === 'Identifier')?.name;
		const snippet = ast.find(
			(node) => node.type === 'SnippetBlock' && field(node.expression, 'name') === name
		);
		if (!snippet) return id + ': unresolved custom mobile renderer ' + String(name);
		const cards = nodes(snippet.body).filter(
			(node) => node.type === 'Component' && cardNames.includes(String(node.name))
		);
		if (!cards.length) {
			if (!rendersIdentity(filename, snippet.body, new Set(), policy))
				return id + ': custom mobile renderer lacks shared identity/approved icon';
			continue;
		}
		for (const card of cards) {
			const delegated = nodes(card.attributes).find(
				(node) => node.type === 'Attribute' && node.name === 'identityContent'
			);
			if (delegated) {
				const delegatedName = nodes(delegated.value).find(
					(node) => node.type === 'Identifier'
				)?.name;
				const content = ast.find(
					(node) => node.type === 'SnippetBlock' && field(node.expression, 'name') === delegatedName
				);
				if (!content || !rendersIdentity(filename, content.body, new Set(), policy))
					return id + ': delegated mobile identity lacks shared renderer/approved icon';
				continue;
			}
			if (
				contract.identity.navigation === 'available-target' &&
				!nodes(card.attributes).some((node) => node.type === 'Attribute' && node.name === 'href')
			) {
				const title = nodes(card.attributes).find(
					(node) => node.type === 'Attribute' && node.name === 'titleContent'
				);
				const titleName = nodes(title?.value).find((node) => node.type === 'Identifier')?.name;
				const content = ast.find(
					(node) => node.type === 'SnippetBlock' && field(node.expression, 'name') === titleName
				);
				if (!content || !rendersPrimaryHref(filename, content.body))
					return id + ': mobile linked identity missing href/delegated title link';
			}

			const attribute = nodes(card.attributes).find(
				(node) => node.type === 'Attribute' && node.name === 'icon'
			);
			if (!attribute) return id + ': mobile card missing required identity icon';
			const aliases = iconAliases(ast, attribute.value).filter(
				(alias) => alias !== 'LoadingSpinnerIcon'
			);
			if (!aliases.length && !policy.dynamic) return id + ': mobile icon cannot be resolved';
			if (aliases.some((alias) => !allowed.includes(alias)))
				return id + ': mobile icon ' + aliases.join(',') + ' disagrees with schema';
		}
	}
}

const forwarding = new Set([
	'lib/components/arcane-table/arcane-table.svelte',
	'lib/components/arcane-table/arcane-table-desktop-view.svelte'
]);

// Parses Svelte imports and template AST, including aliases; whitespace and prop order are irrelevant.
test('every application table uses a registered owning schema and the shared table primitives', () => {
	const observed = new Set<string>();
	const violations: string[] = [];
	for (const filename of readdirSync(sourceRoot, { recursive: true })) {
		if (typeof filename !== 'string' || !filename.endsWith('.svelte')) continue;
		let ast: Node[];
		try {
			ast = nodes(parse(readFileSync(sourceRoot + filename, 'utf8'), { modern: true, filename }));
		} catch (error) {
			throw new Error(filename + ': ' + String(error));
		}
		const components = new Set<string>();
		const relatedRenderers: string[] = [];
		const controls: string[] = [];
		for (const node of ast.filter((node) => node.type === 'ImportDeclaration')) {
			const path = field(node.source, 'value');
			if (typeof path !== 'string') continue;
			if (
				path.includes('/ui/dropdown-menu/') ||
				path.includes('/ui/tooltip/') ||
				path.endsWith('/arcane-tooltip.svelte')
			) {
				for (const specifier of nodes(node.specifiers)) {
					const local = field(specifier.local, 'name');
					if (typeof local === 'string') {
						if (specifier.type === 'ImportNamespaceSpecifier')
							controls.push(local + '.Trigger', local + '.Item', local + '.SubTrigger');
						else controls.push(local);
					}
				}
			}
			if (path.endsWith('/related-resource-table.svelte')) {
				for (const specifier of nodes(node.specifiers)) {
					const name = field(specifier.local, 'name');
					if (typeof name === 'string') relatedRenderers.push(name);
				}
			}
			const arcane = path.endsWith('/arcane-table.svelte');
			const root = path.includes('/ui/table/');
			if (!arcane && !root) continue;
			for (const specifier of nodes(node.specifiers)) {
				const name = field(specifier.local, 'name');
				if (typeof name !== 'string') continue;
				if (specifier.type === 'ImportNamespaceSpecifier') components.add(name + '.Root');
				else if (specifier.type === 'ImportDefaultSpecifier') components.add(name);
				else if (['Root', 'Table'].includes(String(field(specifier.imported, 'name'))))
					components.add(name);
			}
		}
		if (
			Object.values(tableContracts).some((contract) => contract.owner === filename) ||
			filename.startsWith('lib/components/arcane-table/cells/') ||
			filename === 'lib/components/vulnerability/cve-cell.svelte'
		) {
			const root = parse(readFileSync(sourceRoot + filename, 'utf8'), { modern: true, filename });
			if (
				bareCellAnchors(
					root,
					controls,
					false,
					filename === 'lib/components/vulnerability/cve-cell.svelte'
				).length
			)
				violations.push(filename + ': bare cell anchors bypass shared link/action behavior');
		}
		for (const caller of ast.filter(
			(node) => node.type === 'Component' && relatedRenderers.includes(String(node.name))
		)) {
			const attribute = nodes(caller.attributes).find(
				(node) => node.type === 'Attribute' && node.name === 'icon'
			);
			const aliases = iconAliases(ast, attribute?.value);
			const allowed: readonly string[] = tableContracts['related-resources'].identity.icon;
			if (!aliases.length || aliases.some((alias) => !allowed.includes(alias)))
				violations.push(
					filename + ': related resource icon ' + aliases.join(',') + ' is not registered'
				);
		}
		for (const node of ast) {
			const nativeTable = node.type === 'RegularElement' && node.name === 'table';
			const dynamicTable = node.type === 'SvelteElement' && field(node.tag, 'value') === 'table';
			if (nativeTable || dynamicTable) {
				if (filename !== 'lib/components/ui/table/table.svelte')
					violations.push(filename + ': native table bypass');
				continue;
			}
			if (node.type !== 'Component' || !components.has(String(node.name))) continue;
			const attribute = nodes(node.attributes).find(
				(item) => item.type === 'Attribute' && item.name === 'contract'
			);
			if (!attribute) {
				violations.push(filename + ': missing contract on ' + String(node.name));
				continue;
			}
			const values = nodes(attribute.value);
			const literal = values.find((item) => item.type === 'Text');
			const id = literal?.data;
			if (typeof id !== 'string') {
				const expression = values.find((item) => item.type === 'Identifier');
				if (!forwarding.has(filename) || expression?.name !== 'contract')
					violations.push(filename + ': dynamic/unreviewed contract');
				continue;
			}
			if (!(id in tableContracts)) {
				violations.push(filename + ': unregistered contract ' + id);
				continue;
			}
			const contract = tableContracts[id as keyof typeof tableContracts];
			if (contract.owner !== filename) violations.push(filename + ': does not own contract ' + id);
			observed.add(id);
		}
	}
	expect(violations).toEqual([]);
	expect([...observed].sort(), 'every registry schema has an actual table owner').toEqual(
		Object.keys(tableContracts).sort()
	);
	expect(
		Object.entries(tableContracts).flatMap(
			([id, contract]) => primaryIdentityProblem(id, contract) ?? []
		),
		'primary identity column must render through TableIdentityCell'
	).toEqual([]);
	expect(
		Object.entries(tableContracts).flatMap(
			([id, contract]) => mobileIdentityProblem(id, contract) ?? []
		),
		'mobile identity aliases must match each schema'
	).toEqual([]);
	for (const contract of Object.values(tableContracts)) {
		if (contract.kind === 'metadata') expect(contract.identity).toBeNull();
		else {
			expect(contract.identity.column).not.toBe('');
			expect(contract.identity.resource).not.toBe('');
			const aliases =
				typeof contract.identity.icon === 'string'
					? [contract.identity.icon]
					: contract.identity.icon;
			const exports = readFileSync(sourceRoot + 'lib/icons/index.ts', 'utf8');
			for (const alias of aliases) expect(exports).toContain('default as ' + alias + ' }');
		}
	}
});

const iconExports = readFileSync(sourceRoot + 'lib/icons/index.ts', 'utf8');
const glyphs = new Map(
	[...iconExports.matchAll(/default as (\w+) } from 'virtual:icons\/nerd\/([^']+)'/g)].map(
		(match) => [match[1], match[2]]
	)
);

for (const [id, schema] of Object.entries(tableContracts)) {
	let aliases: readonly (string | null)[] = [null];
	if (schema.identity)
		aliases =
			typeof schema.identity.icon === 'string' ? [schema.identity.icon] : schema.identity.icon;
	for (const alias of aliases) {
		test(`${id} shared schema fixture${alias ? ': ' + alias : ''} preserves identity and navigation behavior`, async ({
			page
		}) => {
			await page.goto('/?scenario=tables&contract=' + id + (alias ? '&icon=' + alias : ''));
			await expect(page.locator('[data-table-contract="' + id + '"]').first()).toHaveAttribute(
				'data-table-kind',
				schema.kind
			);
			const names = [id + ' alpha', id + ' beta'];
			if (schema.identity && alias) {
				const glyph = glyphs.get(alias);
				expect(glyph, alias).toBeDefined();
				await expectIdentityRows(page, { names, glyph: glyph! });
				if (schema.identity.navigation === 'available-target') {
					const link = page.getByRole('link', { name: names[0], exact: true });
					await expect(link).toHaveAttribute('href', '#alpha');
					await expect(link).toHaveCSS('cursor', 'pointer');
					await expect(page.getByRole('link', { name: names[1], exact: true })).toHaveCount(0);
					await expect(page.getByText(names[1], { exact: true })).not.toHaveCSS(
						'cursor',
						'pointer'
					);
				} else if (schema.identity.navigation === 'action') {
					const button = page.getByRole('button', { name: names[0], exact: true });
					await expect(button).toHaveAttribute('type', 'button');
					await expect(button).not.toHaveAttribute('href');
					await expect(button).toHaveCSS('cursor', 'pointer');
					await button.focus();
					await page.keyboard.press('Enter');
					await expect(page.getByRole('status')).toHaveText('Selected alpha');
					if (await page.locator('tr[data-entry-kind="row"]').filter({ visible: true }).count()) {
						await page.getByRole('button', { name: names[1], exact: true }).click();
						await expect(page.getByRole('status')).toHaveText('Selected beta');
						await expect(button).toHaveAttribute('data-hit-area', 'cell');
						const cell = button.locator('xpath=ancestor::td');
						const box = await cell.boundingBox();
						expect(box).not.toBeNull();
						await page.mouse.click(box!.x + box!.width - 4, box!.y + box!.height - 4);
						await expect(page.getByRole('status')).toHaveText('Selected alpha');
					}
				} else {
					for (const name of names) {
						await expect(page.getByRole('link', { name, exact: true })).toHaveCount(0);
						await expect(page.getByText(name, { exact: true })).not.toHaveCSS('cursor', 'pointer');
					}
				}
			} else {
				for (const name of names) await expect(page.getByText(name, { exact: true })).toBeVisible();
				await expect(page.locator('[data-table-identity]')).toHaveCount(0);
				await expect(page.locator('.resource-name-icon')).toHaveCount(0);
			}
		});
	}
}

test('full-cell primary navigation preserves neighboring tooltip and button hit areas', async ({
	page,
	isMobile
}) => {
	test.skip(isMobile, 'This test exercises desktop name-cell overlay hit areas.');
	await page.goto('/?scenario=tables&contract=containers&siblings');
	const link = page.getByRole('link', { name: 'containers alpha', exact: true });
	const cell = link.locator('xpath=ancestor::td');
	const hint = cell.getByTestId('hint-alpha').getByRole('button');
	await hint.hover();
	await expect(page.locator('[data-slot="tooltip-content"]')).toBeVisible();
	await expect(page.locator('[data-slot="tooltip-content"]')).toContainText('/qa/pre-deploy.sh');
	await hint.click();
	await expect(page).not.toHaveURL(/#alpha$/);
	await cell.getByRole('button', { name: 'Sibling action alpha', exact: true }).click();
	await expect(page.getByTestId('sibling-count')).toHaveText('Sibling clicks 1');
	await expect(page).not.toHaveURL(/#alpha$/);
	const box = await cell.boundingBox();
	expect(box).not.toBeNull();
	await page.mouse.click(box!.x + box!.width - 4, box!.y + box!.height - 4);
	await expect(page).toHaveURL(/#alpha$/);
});
