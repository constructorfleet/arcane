import { readFileSync, readdirSync } from 'node:fs';
import { fileURLToPath } from 'node:url';

import AxeBuilder from '@axe-core/playwright';
import { expect, test, type Locator, type Page } from '@playwright/test';

async function openActions(page: Page, scenario = 'service') {
	await page.goto(`/?scenario=${scenario}`);
	const actions = page.getByRole('button', { name: 'Actions for observability_prometheus' });
	await expect(actions.locator('.sr-only')).toHaveCSS('position', 'absolute');
	await expect(actions.locator('.sr-only')).toHaveCSS('width', '1px');
	await actions.click();
	const rootFontSize = await page
		.locator('html')
		.evaluate((element) => parseFloat(getComputedStyle(element).fontSize));
	const menuPadding = await page
		.getByRole('menu')
		.first()
		.evaluate((element) => parseFloat(getComputedStyle(element).paddingTop));
	expect(menuPadding).toBeCloseTo(rootFontSize * 0.25);
	await expect(page.getByRole('menu').first()).toHaveCSS('border-top-width', '1px');
	await expect(page.getByRole('menuitem').first()).toHaveCSS('display', 'flex');
	const itemFontSize = await page
		.getByRole('menuitem')
		.first()
		.evaluate((element) => parseFloat(getComputedStyle(element).fontSize));
	expect(itemFontSize).toBeCloseTo(rootFontSize * 0.875);
	expect(
		await page
			.getByRole('menu')
			.first()
			.evaluate((element) => getComputedStyle(element).backgroundColor)
	).not.toBe('rgba(0, 0, 0, 0)');
	expect(
		await page.evaluate(
			() =>
				document.documentElement.classList.contains('dark') ===
				matchMedia('(prefers-color-scheme: dark)').matches
		)
	).toBe(true);
}

async function openSubmenu(page: Page, name: string) {
	const trigger = page.getByRole('menuitem', { name, exact: true });
	await trigger.hover();
	await trigger.focus();
	await page.keyboard.press('ArrowRight');
}

async function expectInsideViewport(page: Page, locator: Locator) {
	const box = await locator.boundingBox();
	expect(box).not.toBeNull();
	const viewport = page.viewportSize();
	expect(viewport).not.toBeNull();
	expect(box!.x).toBeGreaterThanOrEqual(0);
	expect(box!.y).toBeGreaterThanOrEqual(0);
	expect(box!.x + box!.width).toBeLessThanOrEqual(viewport!.width + 1);
	expect(box!.y + box!.height).toBeLessThanOrEqual(viewport!.height + 1);
	const receivesPointer = await locator.evaluate((element) => {
		const bounds = element.getBoundingClientRect();
		const hit = document.elementFromPoint(
			bounds.x + bounds.width / 2,
			bounds.y + bounds.height / 2
		);
		return hit !== null && element.contains(hit);
	});
	expect(receivesPointer, 'menu surface is visible above surrounding content, not clipped').toBe(
		true
	);
}

test('View Details opens Overview and More Views groups other destinations', async ({
	page
}, testInfo) => {
	await openActions(page);
	const catalog = JSON.parse(
		readFileSync(frontendSource + 'lib/icons/nerd-fonts.json', 'utf8')
	) as {
		icons: Record<string, { body: string }>;
	};
	for (const [name, glyph] of [
		['View Details', 'md-information-outline'],
		['More Views', 'md-text-box-outline'],
		['Related Resources', 'md-link-variant']
	]) {
		const expectedPath = catalog.icons[glyph].body.match(/\sd="([^"]+)"/)?.[1];
		expect(expectedPath, glyph).toBeDefined();
		await expect(
			page.getByRole('menuitem', { name, exact: true }).locator('svg').first().locator('path')
		).toHaveAttribute('d', expectedPath!);
	}
	await expect(page.getByRole('menuitem', { name: 'View Details', exact: true })).toHaveCount(1);
	await expect(page.getByRole('menuitem', { name: 'Overview', exact: true })).toHaveCount(0);
	await expect(page.getByRole('menuitem', { name: 'More Views', exact: true })).toBeVisible();
	await expect(page.getByRole('menuitem', { name: 'Details', exact: true })).toHaveCount(0);
	await expect(page.getByRole('menuitem', { name: 'Resource views', exact: true })).toHaveCount(0);
	await expect(
		page.getByRole('menuitem', { name: 'Related Resources', exact: true })
	).toBeVisible();
	await openSubmenu(page, 'More Views');
	await expect(page.getByRole('menuitem', { name: 'Configuration', exact: true })).toBeVisible();
	await expect(page.getByRole('menuitem', { name: 'Logs', exact: true })).toBeVisible();
	await expect(page.getByRole('menuitem', { name: 'Tasks', exact: true })).toHaveCount(0);
	await expectInsideViewport(page, page.getByRole('menu').last());
	await testInfo.attach('more-views-menu', {
		body: await page.screenshot({ animations: 'disabled' }),
		contentType: 'image/png'
	});

	await openActions(page);
	await page.getByRole('menuitem', { name: 'View Details', exact: true }).click();
	await expect(page).toHaveURL(/tab=overview#resource$/);
});

test('scoped related destinations preserve identity, return context and fragment', async ({
	page
}, testInfo) => {
	await openActions(page);
	const overview = page.getByRole('menuitem', { name: 'View Details', exact: true });
	await expect(overview).toHaveAttribute(
		'href',
		'/swarm/services/service-7?env=node-2&cluster=cluster-9&agents=node-2%2Cnode-3&prev=%2Fswarm%2Fstacks%2Fobservability%3Fenv%3Dmanager%26tab%3Dservices%26tablePage%3D2&tablePage=3&tab=overview#resource'
	);
	await openSubmenu(page, 'Related Resources');
	const tasks = page.getByRole('menuitem', { name: 'Tasks', exact: true });
	await expect(tasks).toHaveAttribute(
		'href',
		'/swarm/services/service-7?env=node-2&cluster=cluster-9&agents=node-2%2Cnode-3&prev=%2Fswarm%2Fstacks%2Fobservability%3Fenv%3Dmanager%26tab%3Dservices%26tablePage%3D2&tablePage=3&tab=tasks#resource'
	);
	await expect(tasks.locator('svg')).toHaveCount(1);
	const rootSize = await page
		.locator('html')
		.evaluate((element) => parseFloat(getComputedStyle(element).fontSize));
	await expect(tasks.locator('svg')).toHaveCSS('width', `${rootSize}px`);
	await expect(tasks.locator('svg')).toHaveCSS('height', `${rootSize}px`);
	const disabled = page.getByRole('menuitem', { name: 'Volumes', exact: true });
	await expect(disabled).not.toHaveAttribute('href');
	await expect(page.getByRole('menuitem', { name: 'Configuration', exact: true })).toHaveCount(0);
	await expect(page.getByRole('menuitem', { name: 'Volumes', exact: true })).toHaveAttribute(
		'aria-disabled',
		'true'
	);
	await expectInsideViewport(page, page.getByRole('menu').last());
	await testInfo.attach('related-menu', {
		body: await page.screenshot({ animations: 'disabled' }),
		contentType: 'image/png'
	});
	await tasks.click();
	await expect(page).toHaveURL(/tab=tasks#resource$/);
});

test('empty groups are omitted and permission-hidden tabs do not appear', async ({ page }) => {
	await openActions(page, 'overview-only');
	await expect(page.getByRole('menuitem')).toHaveCount(1);
	await page.keyboard.press('Escape');
	await openActions(page, 'restricted');
	await openSubmenu(page, 'More Views');
	await expect(page.getByRole('menuitem', { name: 'Logs', exact: true })).toHaveCount(0);
	await expect(page.getByRole('menuitem', { name: 'Configuration', exact: true })).toBeVisible();
});

test('unavailable resources disable all navigation groups', async ({ page }) => {
	await openActions(page, 'unavailable');
	for (const name of ['View Details', 'More Views', 'Related Resources']) {
		await expect(page.getByRole('menuitem', { name, exact: true })).toHaveAttribute(
			'aria-disabled',
			'true'
		);
	}
	await page.keyboard.press('Escape');
	await expect(
		page.getByRole('button', { name: 'Actions for observability_prometheus' })
	).toBeFocused();
});

test('duplicate destinations do not leak into multiple submenus', async ({ page }) => {
	await openActions(page, 'duplicates');
	await expect(page.getByRole('menuitem', { name: 'View Details', exact: true })).toHaveCount(1);
	await openSubmenu(page, 'More Views');
	await expect(
		page.getByRole('menuitem', { name: 'Duplicate configuration', exact: true })
	).toHaveCount(0);
	await expect(page.getByRole('menuitem', { name: 'Configuration', exact: true })).toHaveCount(1);
	await page.keyboard.press('ArrowLeft');
	await openSubmenu(page, 'Related Resources');
	await expect(
		page.getByRole('menuitem', { name: 'Duplicate configuration', exact: true })
	).toHaveCount(0);
});

test('open menus meet automated accessibility checks including contrast', async ({ page }) => {
	await openActions(page);
	await openSubmenu(page, 'Related Resources');
	const results = await new AxeBuilder({ page })
		.withTags(['wcag2a', 'wcag2aa', 'wcag21aa'])
		.analyze();
	expect(results.violations).toEqual([]);
});

test('a disabled destination cannot navigate even when activated directly', async ({ page }) => {
	await openActions(page);
	await openSubmenu(page, 'Related Resources');
	const currentURL = page.url();
	await page
		.getByRole('menuitem', { name: 'Volumes', exact: true })
		.evaluate((element) => (element as HTMLElement).click());
	await expect(page).toHaveURL(currentURL);
});

test('resources without an Overview keep their other destinations', async ({ page }) => {
	await openActions(page, 'no-overview');
	await expect(page.getByRole('menuitem', { name: 'View Details', exact: true })).toHaveCount(0);
	await openSubmenu(page, 'More Views');
	await expect(page.getByRole('menuitem', { name: 'Configuration', exact: true })).toBeVisible();
});

test('related owners keep their exact destination and canonical duplicates are omitted', async ({
	page
}) => {
	await openActions(page, 'owners');
	await openSubmenu(page, 'Related Resources');
	await expect(page.getByRole('menuitem', { name: 'Owning stack', exact: true })).toHaveAttribute(
		'href',
		'/swarm/stacks/observability?env=manager&tab=overview'
	);
	await expect(page.getByRole('menuitem', { name: 'Duplicate stack', exact: true })).toHaveCount(0);
});

test('resource-specific details actions remain actionable in the More Views group', async ({
	page
}) => {
	await openActions(page, 'image');
	await openSubmenu(page, 'More Views');
	const releaseNotes = page.getByRole('menuitem', { name: 'Release Notes', exact: true });
	await expect(releaseNotes.locator('svg')).toHaveCount(1);
	await releaseNotes.click();
	await expect(page.getByRole('status')).toHaveText('Release notes requested');
});

const approvedResourceIcons = {
	StacksIcon: 'md-layers',
	NetworksIcon: 'md-graph',
	ServicesIcon: 'fa-cubes',
	TasksIcon: 'md-clipboard-play',
	ContainersIcon: 'oct-container',
	ImagesIcon: 'md-cube-scan',
	PackagesIcon: 'fa-box',
	ConfigsIcon: 'md-file-cog',
	SecretsIcon: 'md-file-lock',
	ClusterIcon: 'md-server-network',
	NodesIcon: 'md-server',
	ProjectsIcon: 'md-folder',
	TemplateIcon: 'md-page-layout-body',
	AgentIcon: 'md-satellite-variant',
	VolumesIcon: 'md-harddisk'
};

const frontendSource = fileURLToPath(new URL('../../frontend/src/', import.meta.url));

test('shared icon catalog preserves the approved distinct resource symbols', () => {
	const exports = readFileSync(frontendSource + 'lib/icons/index.ts', 'utf8');
	const catalog = JSON.parse(
		readFileSync(frontendSource + 'lib/icons/nerd-fonts.json', 'utf8')
	) as {
		prefix: string;
		icons: Record<string, { body: string; width: number; height: number }>;
	};
	expect(catalog.prefix).toBe('nerd');
	const shapes = new Set<string>();
	for (const [alias, glyph] of Object.entries(approvedResourceIcons)) {
		expect(exports).toContain('default as ' + alias + " } from 'virtual:icons/nerd/" + glyph + "'");
		expect(catalog.icons[glyph], alias).toBeDefined();
		shapes.add(catalog.icons[glyph].body);
	}
	expect(shapes.size, 'each resource has a distinct approved silhouette').toBe(15);
	const exportSources = [...exports.matchAll(/export \{ default as (\w+) \} from '([^']+)'/g)];
	expect(exportSources.length).toBeGreaterThan(100);
	for (const [, alias, source] of exportSources) {
		if (alias === 'LoadingSpinnerIcon') {
			expect(source).toBe('./loading-spinner.svelte');
			continue;
		}
		expect(source, alias).toMatch(/^virtual:icons\/nerd\//);
		const icon = catalog.icons[source.replace('virtual:icons/nerd/', '')];
		expect(icon, alias).toBeDefined();
		expect(icon.body).toContain('currentColor');
		expect(icon.width).toBeGreaterThan(0);
		expect(icon.height).toBeGreaterThan(0);
	}
});

test('application icon imports cannot bypass the shared catalog', () => {
	for (const relative of readdirSync(frontendSource, { recursive: true })) {
		if (typeof relative !== 'string' || !/\.(svelte|ts)$/.test(relative)) continue;
		if (relative === 'lib/icons/index.ts' || relative.includes('paraglide/')) continue;
		const source = readFileSync(frontendSource + relative, 'utf8');
		expect(source, relative).not.toMatch(/from\s*['"](?:virtual:icons\/|~icons\/|lucide|@lucide)/);
	}
});

test('approved resource SVGs inherit color and the loading ring respects reduced motion', async ({
	page
}) => {
	await page.goto('/?scenario=icons');
	for (const alias of Object.keys(approvedResourceIcons)) {
		const icon = page.getByTestId(alias);
		await expect(icon).toBeVisible();
		await expect(icon).toHaveCSS('color', 'rgb(230, 146, 58)');
		await expect(icon).toHaveAttribute('aria-hidden', 'true');
		await expect(icon.locator('path')).toHaveAttribute('fill', 'currentColor');
	}
	await expect(page.getByRole('status', { name: 'Loading…', exact: true })).toHaveCount(1);
	await expect(page.getByRole('status')).toHaveAttribute('data-testid', 'accessible-loading');
	await expect(page.getByRole('status', { includeHidden: true })).toHaveCount(2);
	await expect(page.getByTestId('decorative-loading')).toHaveAttribute('aria-hidden', 'true');
	const spinner = page.getByTestId('loading-ring');
	await expect(spinner).toHaveCSS('animation-iteration-count', 'infinite');
	await expect(spinner.locator('circle')).toHaveCount(1);
	await expect(spinner.locator('path')).toHaveCount(0);
	await page.emulateMedia({ reducedMotion: 'reduce' });
	await expect(spinner).toHaveCSS('animation-name', 'none');
	await page.emulateMedia({ reducedMotion: 'no-preference' });
	await expect(spinner).toHaveCSS('animation-iteration-count', 'infinite');
});
