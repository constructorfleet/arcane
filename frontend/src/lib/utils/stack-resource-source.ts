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
	const resourceFile = scope.external ? undefined : resolveBundleFile(source, filename);
	return { scope, files, resourceFile };
}

function resolveBundleFile(source: SwarmStackSource, filename: unknown) {
	if (typeof filename !== 'string' || filename.startsWith('/') || filename.includes('$') || filename.includes('\\')) return;
	const segments = (source.composePath ?? 'compose.yaml').split('/').slice(0, -1);
	for (const segment of filename.split('/')) {
		if (segment === '..') {
			if (!segments.length) return;
			segments.pop();
		} else if (segment && segment !== '.') {
			segments.push(segment);
		}
	}
	const relativePath = segments.join('/');
	return source.files?.find((file) => file.relativePath === relativePath);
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
