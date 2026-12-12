import { randomUUID } from 'node:crypto';
import { execFileSync } from 'node:child_process';
import { existsSync, readFileSync, readdirSync } from 'node:fs';
import path from 'node:path';
import type { APIResponse } from '@playwright/test';
import { test, expect } from '../fixtures/test.fixture';

function gitFile(repository: string, filepath: string): Buffer {
	return execFileSync('git', ['--git-dir', repository, 'show', `main:${filepath}`]);
}

function assertNoAgentBundle(directory: string, name: string): void {
	const entries = readdirSync(directory, { recursive: true, withFileTypes: true });
	expect(entries.some((entry) => entry.name === name)).toBe(false);
}

async function responseData<T>(response: APIResponse): Promise<T> {
	expect(response.ok(), `${new URL(response.url()).pathname} returned ${response.status()}`).toBe(
		true
	);
	const payload: { data: T } = await response.json();
	return payload.data;
}

test('saved Swarm state follows the cluster across deployment agents', async ({
	page,
	baseURL,
	registerCleanup
}) => {
	test.setTimeout(180_000);
	const first = process.env.HIVEMIND_QA_SWARM_FIRST;
	const second = process.env.HIVEMIND_QA_SWARM_SECOND;
	test.skip(!first || !second, 'Requires two agents on an isolated QA Swarm');
	expect(new URL(baseURL!).hostname).toMatch(/^(127\.0\.0\.1|localhost)$/);
	expect(first).not.toBe(second);

	const a = `/api/agents/${first}/swarm`;
	const b = `/api/agents/${second}/swarm`;
	const clusterA = await responseData<{ clusterId: string }>(await page.request.get(a + '/status'));
	const clusterB = await responseData<{ clusterId: string }>(await page.request.get(b + '/status'));
	expect(clusterA.clusterId).toBeTruthy();
	expect(clusterB.clusterId).toBe(clusterA.clusterId);
	const testKey = process.env.HIVEMIND_QA_AGE_IDENTITY;
	if (testKey) {
		await responseData(await page.request.post(a + '/sops-keys', { data: { identity: testKey } }));
	}

	const name = 'qa-ownership-' + randomUUID().slice(0, 8);
	const stack = `/stacks/${name}`;
	const source = stack + '/source';
	const rule = stack + '/continuous-deployment';
	const composeContent = [
		'services:',
		'  worker:',
		'    image: busybox:1.37',
		'    command: ["sleep", "300"]',
		'    configs: [settings]',
		...(testKey ? ['    secrets: [token]'] : []),
		'configs:',
		'  settings:',
		'    file: ../files/settings.txt',
		...(testKey ? ['secrets:', '  token:', '    file: ../secrets/token'] : []),
		''
	].join('\n');
	const created = await page.request.post(a + source, {
		data: {
			composePath: 'compose/compose.yml',
			composeContent,
			files: [
				{
					relativePath: 'files/settings.txt',
					content: Buffer.from('qa settings').toString('base64')
				},
				...(testKey
					? [
							{
								relativePath: 'secrets/token',
								content: Buffer.from('qa fixture token').toString('base64')
							}
						]
					: [])
			]
		}
	});
	await responseData(created);
	registerCleanup(async () => {
		expect((await page.request.delete(b + rule)).ok()).toBe(true);
		expect((await page.request.delete(a + stack)).ok()).toBe(true);
	});
	const saved = await responseData<{ composeContent: string }>(await page.request.get(b + source));
	expect(saved.composeContent).toBe(composeContent);
	const listed = await responseData<{ name: string; hasSource: boolean }[]>(
		await page.request.get(b + '/stacks?search=' + name)
	);
	expect(listed).toContainEqual(expect.objectContaining({ name, hasSource: true }));
	if (testKey) {
		const secret = await responseData<{ content: string }>(
			await page.request.get(b + source + '/secret?file=secrets%2Ftoken')
		);
		expect(Buffer.from(secret.content, 'base64').toString()).toBe('qa fixture token');
	}

	const inventory = await responseData<{
		backend: string;
		stackDirectory: string;
		stacks: string[];
	}>(await page.request.get(b + '/managed-storage'));
	expect(inventory.stacks).toContain(name);

	const storageRoot = process.env.HIVEMIND_QA_STORAGE_DIRECTORY;
	const storageRepository = process.env.HIVEMIND_QA_STORAGE_REPOSITORY;
	const storagePath = path.join('targets', clusterA.clusterId, 'stacks', name);
	const expectedFiles = {
		'compose/compose.yml': Buffer.from(composeContent),
		'files/settings.txt': Buffer.from('qa settings')
	};
	if (storageRoot) {
		expect(inventory.stackDirectory).toBe(path.join(storageRoot, path.dirname(storagePath)));
		expect(inventory.backend).toBe(storageRepository ? 'git' : 'filesystem');
		for (const [file, expected] of Object.entries(expectedFiles)) {
			expect(readFileSync(path.join(storageRoot, storagePath, file))).toEqual(expected);
			if (storageRepository)
				expect(gitFile(storageRepository, path.join(storagePath, file))).toEqual(expected);
		}
		if (testKey) {
			const secretPath = path.join(storagePath, 'secrets/token');
			const protectedFile = readFileSync(path.join(storageRoot, secretPath));
			expect(protectedFile.toString()).toContain('"sops"');
			expect(protectedFile.toString()).not.toContain('qa fixture token');
			if (storageRepository) expect(gitFile(storageRepository, secretPath)).toEqual(protectedFile);
		}
	}
	for (const directory of (process.env.HIVEMIND_QA_AGENT_SOURCE_DIRECTORIES ?? '')
		.split(path.delimiter)
		.filter(Boolean)) {
		if (existsSync(directory)) assertNoAgentBundle(directory, name);
	}
	const backupRepositoryID = process.env.HIVEMIND_QA_BACKUP_REPOSITORY_ID;
	const backupRepository = process.env.HIVEMIND_QA_BACKUP_REPOSITORY;
	if (backupRepositoryID && backupRepository) {
		const backupApi = `/api/agents/${second}/gitops/syncs`;
		const backupDirectory = 'resources/stacks/' + name;
		const backup = await responseData<{ id: string }>(
			await page.request.post(backupApi, {
				data: {
					name: 'Backup ' + name,
					mode: 'backup',
					targetType: 'swarm_stack',
					projectName: name,
					repositoryId: backupRepositoryID,
					branch: 'main',
					backupDirectory,
					runOnCreate: true,
					autoSync: false,
					syncInterval: 5
				}
			})
		);
		registerCleanup(async () => {
			expect((await page.request.delete(backupApi + '/' + backup.id)).ok()).toBe(true);
		});
		const listedBackups = await responseData<{ id: string }[]>(
			await page.request.get(backupApi + '?mode=backup&search=' + encodeURIComponent(name))
		);
		expect(listedBackups).toContainEqual(expect.objectContaining({ id: backup.id }));
		await responseData(await page.request.post(backupApi + '/' + backup.id + '?action=sync'));
		await responseData(await page.request.get(backupApi + '/' + backup.id + '/backup/history'));

		for (const [file, expected] of Object.entries(expectedFiles)) {
			expect(gitFile(backupRepository, path.join(backupDirectory, file))).toEqual(expected);
		}
		if (testKey && storageRoot) {
			expect(gitFile(backupRepository, backupDirectory + '/secrets/token')).toEqual(
				readFileSync(path.join(storageRoot, storagePath, 'secrets/token'))
			);
		}
	}

	await responseData(
		await page.request.put(b + rule, {
			data: { enabled: false, intervalMinutes: 5, resolveImage: 'changed' }
		})
	);
	expect(await responseData(await page.request.get(a + rule))).toMatchObject({
		configured: true,
		intervalMinutes: 5,
		resolveImage: 'changed'
	});

	await responseData(await page.request.post(b + stack + '/up', { data: {} }));
	await expect
		.poll(
			async () => {
				const details = await responseData<{ runningTasks: number; desiredTasks: number }>(
					await page.request.get(a + stack)
				);
				return { running: details.runningTasks, desired: details.desiredTasks };
			},
			{ timeout: 60_000 }
		)
		.toEqual({ running: 1, desired: 1 });
	if (process.env.HIVEMIND_QA_TEST_TIMER === '1') {
		await responseData(
			await page.request.put(b + rule, {
				data: { enabled: true, intervalMinutes: 1, resolveImage: 'changed' }
			})
		);
		const scaled = composeContent.replace(
			'    configs: [settings]',
			'    deploy: {replicas: 2}\n    configs: [settings]'
		);
		await responseData(
			await page.request.patch(a + source, {
				headers: { 'Content-Type': 'application/merge-patch+json' },
				data: { composeContent: scaled }
			})
		);
		await expect
			.poll(
				async () => {
					const details = await responseData<{ runningTasks: number }>(
						await page.request.get(b + stack)
					);
					return details.runningTasks;
				},
				{ timeout: 100_000, intervals: [1000, 3000] }
			)
			.toBe(2);
	}
});

test('saved standalone services appear and deploy through either agent', async ({
	page,
	baseURL,
	registerCleanup
}) => {
	const first = process.env.HIVEMIND_QA_SWARM_FIRST;
	const second = process.env.HIVEMIND_QA_SWARM_SECOND;
	test.skip(!first || !second, 'Requires two agents on an isolated QA Swarm');
	expect(new URL(baseURL!).hostname).toMatch(/^(127\.0\.0\.1|localhost)$/);
	expect(first).not.toBe(second);
	const a = `/api/agents/${first}/swarm`;
	const b = `/api/agents/${second}/swarm`;
	const name = 'qa-service-' + randomUUID().slice(0, 8);
	const source = '/stacks/' + name + '/source?serviceSource=true';
	const composeContent = 'services: {worker: {image: "busybox:1.37", command: ["sleep", "300"]}}';
	await responseData(await page.request.post(a + source, { data: { composeContent } }));
	registerCleanup(async () => {
		expect((await page.request.delete(a + '/stacks/' + name + '?serviceSource=true')).ok()).toBe(
			true
		);
	});

	expect(await responseData(await page.request.get(b + source))).toMatchObject({
		name,
		composeContent,
		serviceSource: true
	});
	const saved = await responseData<{ name: string }[]>(
		await page.request.get(b + '/services?includeSaved=true&search=' + name)
	);
	expect(saved).toContainEqual(expect.objectContaining({ name }));
	await responseData(
		await page.request.post(b + '/stacks/' + name + '/up?serviceSource=true', { data: {} })
	);
	await expect
		.poll(
			async () => {
				const result = await responseData<{ name: string; runningReplicas: number }[]>(
					await page.request.get(a + '/services?search=' + name)
				);
				return result.find((service) => service.name === name)?.runningReplicas;
			},
			{ timeout: 60_000 }
		)
		.toBe(1);
});

test('System backup writes an age archive to its configured Git destination', async ({
	page,
	baseURL
}) => {
	const repositoryId = process.env.HIVEMIND_QA_BACKUP_REPOSITORY_ID;
	const repository = process.env.HIVEMIND_QA_BACKUP_REPOSITORY;
	const recoveryKey = process.env.HIVEMIND_QA_SYSTEM_RECOVERY_KEY;
	test.skip(
		!repositoryId || !repository || !recoveryKey,
		'Requires a disposable System backup destination and recovery key'
	);
	expect(new URL(baseURL!).hostname).toMatch(/^(127\.0\.0\.1|localhost)$/);

	const response = await page.request.post('/api/backups', {
		data: {
			destination: 'git',
			gitRepositoryId: repositoryId,
			gitBranch: 'main',
			recoveryKey
		}
	});
	expect(response.ok(), `System backup returned ${response.status()}`).toBe(true);
	const created: { id?: string; data?: { id: string } } = await response.json();
	const id = created.id ?? created.data?.id;
	expect(id).toBeTruthy();
	await expect
		.poll(
			async () => {
				const history = await responseData<{ id: string; status: string }[]>(
					await page.request.get('/api/backups')
				);
				return history.find((run) => run.id === id)?.status;
			},
			{ timeout: 60_000 }
		)
		.toBe('succeeded');
	const archive = gitFile(repository!, `system/${id}.sqlite.gz.age`);
	expect(archive.subarray(0, 24).toString()).toMatch(/^age-encryption\.org\/v1/);
});

test('System backup writes its snapshot to the configured filesystem', async ({
	page,
	baseURL
}) => {
	const repository = process.env.HIVEMIND_QA_SYSTEM_FILESYSTEM_REPOSITORY;
	const recoveryKey = process.env.HIVEMIND_QA_SYSTEM_RECOVERY_KEY;
	test.skip(
		!repository || !recoveryKey,
		'Requires a disposable filesystem backup destination and recovery key'
	);
	expect(new URL(baseURL!).hostname).toMatch(/^(127\.0\.0\.1|localhost)$/);

	const response = await page.request.post('/api/backups', {
		data: { destination: 'local', recoveryKey }
	});
	expect(response.ok(), `System backup returned ${response.status()}`).toBe(true);
	const created: { id?: string; data?: { id: string } } = await response.json();
	const id = created.id ?? created.data?.id;
	expect(id).toBeTruthy();

	let snapshotID: string | undefined;
	await expect
		.poll(
			async () => {
				const history = await responseData<
					{ id: string; status: string; localSnapshotId?: string }[]
				>(await page.request.get('/api/backups'));
				const run = history.find((entry) => entry.id === id);
				snapshotID = run?.localSnapshotId;
				return run?.status;
			},
			{ timeout: 60_000 }
		)
		.toBe('succeeded');
	expect(snapshotID).toMatch(/^[a-f0-9]{8,64}$/);
	const snapshots = path.join(repository!, 'snapshots');
	const matches = readdirSync(snapshots).filter((name) => name.startsWith(snapshotID!));
	expect(matches).toHaveLength(1);
	expect(readFileSync(path.join(snapshots, matches[0])).length).toBeGreaterThan(0);
});
