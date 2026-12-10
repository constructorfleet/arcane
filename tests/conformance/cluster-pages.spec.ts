import { expect, test } from '@playwright/test';

import { installResourcePageAPI, resourceEnvironment, resourcePage } from './fixtures/api.js';
import { contractNode } from './fixtures/node-projects.js';

test.use({ baseURL: 'http://127.0.0.1:4176' });

const worker = { ...resourceEnvironment, id: 'node-agent', name: 'QA worker' };
const candidate = { ...resourceEnvironment, id: 'candidate', name: 'QA join candidate' };
const unverified = { ...resourceEnvironment, id: 'unverified', name: 'QA unverified worker' };
const offline = {
	...resourceEnvironment,
	id: 'offline',
	name: 'QA offline host',
	connected: false,
	status: 'offline' as const
};
const result = (data: unknown) => ({ success: true, data });

test('Cluster separates Overview and Hosts and links only verified Swarm nodes', async ({
	page,
	isMobile
}) => {
	const api = await installResourcePageAPI(page, {
		environments: [resourceEnvironment, worker, candidate, unverified, offline],
		responses: {
			'/swarm/status': {
				...result({ enabled: true }),
				environments: [
					{ environment: resourceEnvironment, data: { enabled: true, clusterId: 'qa-cluster' } },
					{ environment: worker, data: { enabled: true } },
					{ environment: candidate, data: { enabled: false } },
					{ environment: unverified, data: { enabled: true } },
					{ environment: offline, data: { enabled: false } }
				]
			},
			'/swarm/nodes': resourcePage([
				{
					...contractNode,
					id: 'node-verified',
					hostname: 'worker-engine-name',
					agent: {
						...contractNode.agent,
						environmentId: worker.id,
						reportedNodeId: 'node-verified'
					}
				},
				{
					...contractNode,
					id: 'node-stale',
					hostname: unverified.name,
					agent: {
						...contractNode.agent,
						environmentId: unverified.id,
						reportedNodeId: 'other-node'
					}
				}
			]),
			'/swarm/services': resourcePage([]),
			'/swarm/join/candidates': result([
				{ environmentId: candidate.id, environmentName: candidate.name, status: 'online' }
			]),
			'/swarm/info': result({})
		}
	});
	await page.goto('/swarm/cluster');
	await expect(page.getByRole('tab', { name: 'Overview', exact: true })).toHaveAttribute(
		'aria-selected',
		'true'
	);
	await expect(page.getByText('qa-cluster', { exact: true })).toBeVisible();
	await page.getByRole('tab', { name: 'Hosts', exact: true }).click();
	await expect(page).toHaveURL(/tab=hosts/);
	await expect(
		page.getByRole('link', { name: worker.name, exact: true }).filter({ visible: true })
	).toHaveAttribute('href', /\/swarm\/nodes\/node-verified\?env=manager-a/);
	for (const environment of [candidate, unverified, offline]) {
		await expect(
			page.getByText(environment.name, { exact: true }).filter({ visible: true })
		).toBeVisible();
		await expect(page.getByRole('link', { name: environment.name, exact: true })).toHaveCount(0);
	}
	await expect(page.getByText('Not joined', { exact: true }).filter({ visible: true })).toHaveCount(
		1
	);
	await expect(
		page.getByText('Disconnected', { exact: true }).filter({ visible: true })
	).toHaveCount(1);
	await expect(page.getByRole('button', { name: 'Inspect Cluster' })).toHaveCount(0);
	if (isMobile) {
		await page.getByRole('button', { name: 'More actions', exact: true }).click();
		await page.getByRole('menuitem', { name: 'Host storage settings' }).click();
		await expect(page).toHaveURL(/\/swarm\/cluster\/hosts$/);
		await page.goto('/swarm/cluster?tab=hosts');
	} else {
		await expect(page.getByRole('link', { name: 'Host storage settings' })).toHaveAttribute(
			'href',
			'/swarm/cluster/hosts'
		);
	}
	const candidateActions = page
		.getByRole('button', { name: 'Actions for ' + candidate.name })
		.filter({ visible: true });
	await candidateActions.click();
	await expect(page.getByRole('menuitem', { name: 'View Details', exact: false })).toHaveAttribute(
		'aria-disabled',
		'true'
	);
	await page.getByRole('menuitem', { name: 'Join via ' + resourceEnvironment.name }).click();
	await expect(page).toHaveURL(/cluster\/join\?target=candidate&env=manager-a/);
	await expect(page.getByText(candidate.name, { exact: true })).toBeVisible();
	await expect(page.getByRole('dialog')).toHaveCount(0);
	await page.getByRole('link', { name: 'Back', exact: true }).click();
	await expect(page.getByRole('tab', { name: 'Hosts', exact: true })).toHaveAttribute(
		'aria-selected',
		'true'
	);
	await candidateActions.click();
	await page.getByRole('menuitem', { name: 'Manage Swarm Membership' }).click();
	await expect(page).toHaveURL(/cluster\/manage\?env=candidate/);
	await expect(page.getByRole('heading', { name: 'Manage Swarm Membership' })).toBeVisible();
	await expect(page.getByRole('dialog')).toHaveCount(0);
	await page.getByRole('link', { name: 'Back', exact: true }).click();
	await expect(page).toHaveURL(/\/cluster\?tab=hosts/);
	await page.reload();
	await expect(page.getByRole('tab', { name: 'Hosts', exact: true })).toHaveAttribute(
		'aria-selected',
		'true'
	);
	expect(api.mutations).toEqual([]);
});

test('Hosts stays available before the first Swarm manager is initialized', async ({ page }) => {
	await installResourcePageAPI(page, {
		environments: [candidate],
		responses: { '/swarm/status': result({ enabled: false }) }
	});
	await page.goto('/swarm/cluster?tab=hosts');
	await expect(
		page.getByText(candidate.name, { exact: true }).filter({ visible: true })
	).toBeVisible();
	await expect(
		page.getByText('Not joined', { exact: true }).filter({ visible: true })
	).toBeVisible();
	await expect(page.getByRole('link', { name: candidate.name, exact: true })).toHaveCount(0);
});

test('Agent list opens the same scoped join page and returns to Agents', async ({ page }) => {
	await installResourcePageAPI(page, {
		environments: [resourceEnvironment, candidate],
		responses: {
			'/swarm/join/candidates': {
				...result([
					{ environmentId: candidate.id, environmentName: candidate.name, status: 'online' }
				]),
				environments: [
					{
						environment: resourceEnvironment,
						data: [
							{ environmentId: candidate.id, environmentName: candidate.name, status: 'online' }
						]
					},
					{ environment: candidate, data: [] }
				]
			}
		}
	});
	await page.goto('/agents');
	await page
		.getByRole('button', { name: 'Actions for ' + candidate.name })
		.filter({ visible: true })
		.click();
	await page.getByRole('menuitem', { name: 'Easy Join' }).click();
	await expect(page).toHaveURL(/cluster\/join\?.*target=candidate.*env=manager-a/);
	await expect(page.getByText(candidate.name, { exact: true })).toBeVisible();
	await expect(page.getByRole('dialog')).toHaveCount(0);
	await page.getByRole('link', { name: 'Back', exact: true }).click();
	await expect(page).toHaveURL(/\/agents\?tab=environments$/);
});

test('joining a candidate sends only the selected host to its manager', async ({ page }) => {
	const api = await installResourcePageAPI(page, {
		environments: [resourceEnvironment, candidate, worker],
		responses: {
			'/swarm/join/candidates': result(
				[candidate, worker].map(({ id, name }) => ({
					environmentId: id,
					environmentName: name,
					status: 'online'
				}))
			)
		}
	});
	await page.route('**/api/agents/manager-a/swarm/join/agents', async (route) => {
		expect(route.request().postDataJSON()).toEqual({
			remoteAddrs: [],
			targets: [{ environmentId: candidate.id, role: 'worker', availability: 'active' }]
		});
		await route.fulfill({
			json: result({
				results: [{ environmentId: candidate.id, nodeId: 'new-node', state: 'joined' }]
			})
		});
	});
	await page.goto('/swarm/cluster/join?target=candidate&env=manager-a');
	await expect(page.getByRole('checkbox', { name: new RegExp(candidate.name) })).toBeChecked();
	await expect(page.getByRole('checkbox', { name: new RegExp(worker.name) })).toHaveCount(0);
	await page.getByRole('button', { name: 'Easy Join', exact: true }).click();
	await expect(page.getByText('Joined and verified', { exact: true })).toBeVisible();
	expect(api.mutations).toEqual([]);
});

test('read-only users cannot open the join workflow or use a Node details link', async ({
	page
}) => {
	await installResourcePageAPI(page, {
		environments: [resourceEnvironment],
		permissions: ['swarm:read', 'swarm-nodes:list'],
		responses: {
			'/swarm/status': result({ enabled: true, clusterId: 'qa-cluster' }),
			'/swarm/nodes': resourcePage([contractNode])
		}
	});
	await page.goto('/swarm/cluster?tab=hosts');
	await expect(page.getByRole('tab', { name: 'Secrets & Keys', exact: true })).toHaveCount(0);
	await expect(
		page.getByText(resourceEnvironment.name, { exact: true }).filter({ visible: true })
	).toBeVisible();
	await expect(page.getByRole('link', { name: resourceEnvironment.name, exact: true })).toHaveCount(
		0
	);
	await page
		.getByRole('button', { name: 'Actions for ' + resourceEnvironment.name })
		.filter({ visible: true })
		.click();
	await expect(page.getByRole('menuitem', { name: 'Easy Join' })).toHaveCount(0);
	await page.goto('/swarm/cluster/join?env=manager-a');
	await expect(page.getByRole('heading', { name: 'Access denied', exact: true })).toBeVisible();
});

test('Cluster stores multiple age keys and shows only public recipients', async ({ page }) => {
	let recipients = ['age1-public-fixture-a'];
	await installResourcePageAPI(page, {
		responses: {
			'/swarm/status': result({ enabled: true, clusterId: 'qa-cluster' }),
			'/swarm/info': result({})
		}
	});
	await page.route('**/api/agents/manager-a/swarm/sops-keys', async (route) => {
		if (route.request().method() === 'POST') {
			expect(route.request().postDataJSON()).toEqual({ identity: 'AGE-SECRET-KEY-QA-FIXTURE' });
			recipients = [...recipients, 'age1-public-fixture-b'];
		}
		await route.fulfill({ json: result(recipients) });
	});
	await page.goto('/swarm/cluster');
	await page.getByRole('tab', { name: 'Secrets & Keys' }).click();
	await expect(page.getByText('age1-public-fixture-a', { exact: true })).toBeVisible();
	const key = page.getByLabel('Private age key', { exact: true });
	await key.fill('AGE-SECRET-KEY-QA-FIXTURE');
	await expect(key).toHaveAttribute('type', 'password');
	await page.getByRole('button', { name: 'Add key', exact: true }).click();
	await expect(page.getByText('age1-public-fixture-b', { exact: true })).toBeVisible();
	await expect(key).toHaveValue('');
});
