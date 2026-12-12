import { execFileSync } from 'node:child_process';
import { randomUUID } from 'node:crypto';

import type { APIResponse } from '@playwright/test';

import { expect, test } from '../fixtures/test.fixture';

async function responseData<T>(response: APIResponse): Promise<T> {
	expect(response.ok(), `${new URL(response.url()).pathname} returned ${response.status()}`).toBe(
		true
	);
	return (await response.json()).data as T;
}

test('a remote stack deployment preserves the running version until its dependency is healthy', async ({
	page,
	baseURL,
	registerCleanup
}) => {
	test.setTimeout(240_000);
	const agent = process.env.HIVEMIND_QA_SWARM_FIRST;
	const dockerHost = process.env.HIVEMIND_QA_DOCKER_HOST;
	const workerHost = process.env.HIVEMIND_QA_WORKER_DOCKER_HOST;
	test.skip(
		!agent || !dockerHost,
		'Requires an isolated Swarm deployment agent and its Docker daemon'
	);
	expect(new URL(baseURL!).hostname).toMatch(/^(127\.0\.0\.1|localhost)$/);
	expect(dockerHost).toMatch(/^tcp:\/\/127\.0\.0\.1:\d+$/);
	if (workerHost) expect(workerHost).toMatch(/^tcp:\/\/127\.0\.0\.1:\d+$/);

	const swarm = `/api/agents/${agent}/swarm`;
	const name = `qa-readiness-${randomUUID().slice(0, 8)}`;
	const dependency = `${name}-prerequisite`;
	const consumer = `${name}_web`;
	const stack = `${swarm}/stacks/${name}`;
	const source = stack + '/source';
	const rule = stack + '/continuous-deployment';

	function localDocker(host: string, ...args: string[]) {
		return execFileSync('docker', ['--host', host, ...args], {
			encoding: 'utf8',
			stdio: 'pipe',
			timeout: 20_000
		}).trim();
	}

	const docker = (...args: string[]) => localDocker(dockerHost!, ...args);
	const prerequisiteDocker = (...args: string[]) => localDocker(workerHost ?? dockerHost!, ...args);

	const { clusterId } = await responseData<{ clusterId: string }>(
		await page.request.get(swarm + '/status')
	);
	expect(clusterId).toBeTruthy();
	expect(docker('info', '--format', '{{.Swarm.Cluster.ID}}')).toBe(clusterId);
	expect(docker('image', 'inspect', 'busybox:1.37', '--format', '{{.Id}}')).toBeTruthy();
	const replicaNode = prerequisiteDocker('info', '--format', '{{.Swarm.NodeID}}');
	expect(replicaNode).toBeTruthy();
	await responseData(await page.request.get(swarm + '/nodes/' + replicaNode));
	expect(
		prerequisiteDocker('image', 'inspect', 'busybox:1.37', '--format', '{{.Id}}')
	).toBeTruthy();

	function compose(revision: string, gate: boolean) {
		return [
			'services:',
			'  web:',
			'    image: busybox:1.37',
			'    command: ["sleep", "600"]',
			'    deploy: {placement: {constraints: ["node.role == manager"]}}',
			'    environment:',
			`      QA_SOURCE: "${revision}"`,
			...(gate ? ['x-hivemind:', '  depends_on:', `    - ${dependency}`] : []),
			''
		].join('\n');
	}

	await responseData(
		await page.request.post(source, {
			data: { composePath: 'compose/compose.yml', composeContent: compose('old', false) }
		})
	);
	registerCleanup(async () => {
		expect((await page.request.delete(rule)).ok()).toBe(true);
		expect((await page.request.delete(stack)).ok()).toBe(true);
	});
	await responseData(await page.request.post(stack + '/up', { data: {} }));
	const serviceVersion = () =>
		docker('service', 'inspect', consumer, '--format', '{{.Version.Index}}');
	const serviceEnvironment = () =>
		docker(
			'service',
			'inspect',
			consumer,
			'--format',
			'{{json .Spec.TaskTemplate.ContainerSpec.Env}}'
		);
	expect(serviceEnvironment()).toContain('QA_SOURCE=old');
	const previous = serviceVersion();

	await responseData(
		await page.request.patch(source, {
			headers: { 'Content-Type': 'application/merge-patch+json' },
			data: { composeContent: compose('new', true) }
		})
	);
	const blocked = await page.request.post(stack + '/up', { data: {} });
	expect(blocked.status()).toBe(409);
	expect((await blocked.json()).detail).toContain(`Waiting for ${dependency}`);
	expect(serviceVersion()).toBe(previous);

	docker(
		'service',
		'create',
		'--detach',
		'--name',
		dependency,
		'--no-resolve-image',
		'--constraint',
		'node.id==' + replicaNode,
		'--health-cmd',
		'test -f /tmp/ready',
		'--health-interval',
		'1s',
		'--health-timeout',
		'1s',
		'--health-start-period',
		'180s',
		'busybox:1.37',
		'sleep',
		'600'
	);
	registerCleanup(async () => {
		docker('service', 'rm', dependency);
	});
	const prerequisite = () =>
		prerequisiteDocker('ps', '-q', '--filter', `label=com.docker.swarm.service.name=${dependency}`);
	await expect.poll(prerequisite, { timeout: 30_000 }).not.toBe('');
	await responseData(
		await page.request.put(rule, {
			data: { enabled: true, intervalMinutes: 1, resolveImage: 'changed' }
		})
	);
	await expect
		.poll(
			async () => {
				const rules = await responseData<{ stackName: string; lastRun?: { status: string } }[]>(
					await page.request.get(swarm + '/continuous-deployments')
				);
				return rules.find((entry) => entry.stackName === name)?.lastRun?.status;
			},
			{ timeout: 100_000, intervals: [1000, 2000] }
		)
		.toBe('failed');
	expect(serviceVersion()).toBe(previous);
	prerequisiteDocker('exec', prerequisite(), 'touch', '/tmp/ready');
	await expect
		.poll(
			() => prerequisiteDocker('inspect', '--format', '{{.State.Health.Status}}', prerequisite()),
			{
				timeout: 20_000
			}
		)
		.toBe('healthy');
	await expect
		.poll(serviceEnvironment, { timeout: 100_000, intervals: [1000, 2000] })
		.toContain('QA_SOURCE=new');
});
