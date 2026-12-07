import { isMap, isScalar, parseDocument } from 'yaml';

import type { ComposeResourceScope } from '#lib/components/code-editor/analysis/types.js';
import type { SwarmStackSource, SwarmSyncFile } from '#lib/types/swarm.js';

export function stackResourceSource(source: SwarmStackSource, kind: ComposeResourceScope['kind'], name: string) {
	const documents = [
		{ content: source.composeContent, override: false },
		{ content: source.overrideContent ?? '', override: true }
	].map((file) => ({ ...file, document: parseDocument(file.content) }));
	const [base, override] = documents;
	const keys = new Set<string>();
	try {
		for (const { document } of documents) {
			if (document.errors.length) return undefined;
			const root = document.toJS({ maxAliasCount: 50 }) as Record<string, unknown> | null;
			const definitions = root?.[kind];
			if (definitions && typeof definitions === 'object' && !Array.isArray(definitions)) {
				for (const key of Object.keys(definitions)) keys.add(key);
			}
		}
	} catch {
		return undefined;
	}

	const matches = [...keys].flatMap((key) => {
		const configuredName = override?.document.getIn([kind, key, 'name']) ?? base?.document.getIn([kind, key, 'name']);
		const external =
			(override?.document.getIn([kind, key, 'external']) ?? base?.document.getIn([kind, key, 'external'])) === true;
		return (configuredName ?? (external ? key : `${source.name}_${key}`)) === name ? [{ kind, key, external }] : [];
	});
	const owned = matches.filter(({ external }) => !external);
	const scope = owned.length === 1 ? owned[0] : matches.length === 1 ? matches[0] : undefined;
	if (!scope) return undefined;

	const fileKey = [kind, scope.key, 'file'];
	const filename = override?.document.getIn(fileKey) ?? base?.document.getIn(fileKey);
	const files = documents
		.filter(({ document }) => document.hasIn([kind, scope.key]))
		.map(({ content, override }) => ({ content, override }));
	const relativePath = scope.external ? undefined : resolveBundlePath(source.composePath, filename);
	const resourceFile = source.files?.find((file) => file.relativePath === relativePath);
	return { scope, files, resourceFile, relativePath };
}

function resolveBundlePath(composePath: string | undefined, filename: unknown) {
	if (typeof filename !== 'string' || filename.startsWith('/') || filename.includes('$') || filename.includes('\\')) return;
	const segments = (composePath ?? 'compose.yaml').split('/').slice(0, -1);
	for (const segment of filename.split('/')) {
		if (segment === '..') {
			if (!segments.length) return;
			segments.pop();
		} else if (segment && segment !== '.') {
			segments.push(segment);
		}
	}
	return segments.join('/');
}

export function onboardStackConfigFiles(source: SwarmStackSource, ownedConfigs: Record<string, SwarmSyncFile>) {
	const files = new Map((source.files ?? []).map((file) => [file.relativePath, file]));
	const base = parseDocument(source.composeContent);
	const override = parseDocument(source.overrideContent ?? '');
	const documents = [base, override];
	const imported = new Set<string>();
	const changed = new Set<(typeof documents)[number]>();
	const escapeToRoot = '../'.repeat((source.composePath ?? 'compose.yaml').split('/').length - 1);
	if (documents.some((document) => document.errors.length || document.warnings.length || document.has('include'))) return;
	if (documents.some((document) => document.has('configs') && !isMap(document.get('configs', true)))) return;

	const keys = new Set(
		documents.flatMap((document) => {
			const configs = document.get('configs', true);
			return isMap(configs)
				? configs.items.flatMap(({ key }) => (isScalar(key) && typeof key.value === 'string' ? [key.value] : []))
				: [];
		})
	);
	for (const key of keys) {
		const definition = ['configs', key];
		if (
			documents.some((document) => {
				const node = document.getIn(definition, true);
				return node != null && (!isMap(node) || !!node.tag || node.has('<<'));
			})
		)
			continue;
		const externalField = [...definition, 'external'];
		const external = override.getIn(externalField) ?? base.getIn(externalField);
		if (external !== true) continue;
		const nameField = [...definition, 'name'];
		const name = override.getIn(nameField) ?? base.getIn(nameField) ?? key;
		if (typeof name !== 'string' || !Object.hasOwn(ownedConfigs, name)) continue;
		const file = ownedConfigs[name];
		if (!file) continue;
		const saved = files.get(file.relativePath);
		if (saved && saved.content !== file.content) continue;
		if ([...files.keys()].some((path) => path.startsWith(`${file.relativePath}/`) || file.relativePath.startsWith(`${path}/`)))
			continue;
		const target = override.hasIn(definition) ? override : base;
		target.setIn(externalField, false);
		target.setIn(nameField, name);
		target.setIn([...definition, 'file'], escapeToRoot + file.relativePath);
		files.set(file.relativePath, file);
		changed.add(target);
		imported.add(file.relativePath);
	}
	return {
		composeContent: changed.has(base) ? base.toString() : source.composeContent,
		overrideContent: changed.has(override) ? override.toString() : source.overrideContent,
		files: [...files.values()],
		imported: [...imported]
	};
}

export function missingStackSecretPaths(
	source: Pick<SwarmStackSource, 'composePath' | 'composeContent' | 'overrideContent' | 'files'>
) {
	const base = parseDocument(source.composeContent);
	const override = parseDocument(source.overrideContent ?? '');
	const paths = new Set<string>();
	const files = new Set(source.files?.map(({ relativePath }) => relativePath));
	for (const document of [base, override]) {
		const secrets = document.get('secrets', true);
		if (!isMap(secrets)) continue;
		for (const { key } of secrets.items) {
			if (!isScalar(key) || typeof key.value !== 'string') continue;
			const field = ['secrets', key.value, 'file'];
			const filename = override.getIn(field) ?? base.getIn(field);
			const parent = (source.composePath ?? 'compose.yaml').split('/').slice(0, -1);
			if (typeof filename !== 'string' || !/^((\.\.\/)?secrets\/)[\w./-]+$/.test(filename)) continue;
			const segments = filename.split('/');
			if (segments[0] === '..') {
				if (!parent.length) continue;
				parent.pop();
				segments.shift();
			}
			if (segments.some((segment) => !segment || segment === '.' || segment === '..')) continue;
			const relativePath = [...parent, ...segments].join('/');
			if (relativePath.startsWith('secrets/') && !files.has(relativePath)) paths.add(relativePath);
		}
	}
	return [...paths].sort();
}

export function stageObservedStackSecrets(
	source: SwarmStackSource,
	retainedExternal: ReadonlySet<string> = new Set()
): SwarmStackSource {
	const root = parseDocument(source.composeContent);
	const secrets = root.get('secrets', true);
	if (!isMap(secrets)) return source;
	for (const { key } of secrets.items) {
		if (!isScalar(key) || typeof key.value !== 'string') continue;
		if (retainedExternal.has(key.value)) continue;
		const staged = stageStackSecretReplacement(source, key.value);
		if (staged) source = { ...source, composeContent: staged.composeContent };
	}
	return source;
}

export function stageStackSecretReplacement(source: SwarmStackSource, name: string) {
	if (!/^[\w][\w.-]{0,127}$/.test(name)) return;
	const match = stackResourceSource(source, 'secrets', name);
	if (!match?.scope.external) return;

	const relativePath = `secrets/${name}`;
	if (source.files?.some((file) => file.relativePath === relativePath || file.relativePath.startsWith(relativePath + '/')))
		return;
	const base = parseDocument(source.composeContent);
	const override = parseDocument(source.overrideContent ?? '');
	const documents = [base, override];
	const definition = ['secrets', match.scope.key];
	if (
		documents.some((doc) => {
			const node = doc.getIn(definition, true);
			return doc.warnings.length || doc.has('include') || (node != null && (!isMap(node) || !!node.tag || node.has('<<')));
		})
	)
		return;
	const target = override.hasIn(definition) ? override : base;
	for (const doc of documents) {
		if (doc.hasIn(definition)) doc.deleteIn([...definition, 'external']);
	}
	const toBundleRoot = '../'.repeat((source.composePath ?? 'compose.yaml').split('/').length - 1);
	target.setIn([...definition, 'name'], name);
	target.setIn([...definition, 'file'], toBundleRoot + relativePath);
	return {
		composeContent: base.toString(),
		overrideContent: source.overrideContent ? override.toString() : source.overrideContent,
		files: [...(source.files ?? []), { relativePath, content: '' }],
		relativePath
	};
}

export function hasStackSourceService(content: string | undefined, name: string) {
	return !!content && !!name && parseDocument(content).hasIn(['services', name]);
}

export function stackSourceOwnsService(
	source: SwarmStackSource,
	target: { id: string; key: string; standalone: boolean; independent?: boolean }
): boolean {
	if (source.serviceSource)
		return (
			target.standalone &&
			(target.independent === true || parseDocument(source.composeContent).getIn(['x-hivemind', 'adopted-service']) === target.id)
		);
	return (
		(!target.standalone || parseDocument(source.composeContent).getIn(['x-hivemind', 'adopted-service']) === target.id) &&
		(hasStackSourceService(source.composeContent, target.key) || hasStackSourceService(source.overrideContent, target.key))
	);
}
