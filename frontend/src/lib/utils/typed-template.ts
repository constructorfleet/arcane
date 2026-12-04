import { resolve } from '$app/paths';
import { isMap, isScalar, parseDocument, type Document } from 'yaml';

import { m } from '#lib/paraglide/messages.js';
import type { Template, TemplateBundle, TemplateKind } from '#lib/types/template.js';
import type { WorkspaceFileDraft } from '#lib/types/ui/workspace.js';
import { workspaceFileBasename, workspaceFileParentPath } from '#lib/utils/workspace-files.js';

export function templateKindLabel(kind: TemplateKind = 'compose'): string {
	switch (kind) {
		case 'stack':
			return m.templates_kind_stack();
		case 'service':
			return m.templates_kind_service();
		default:
			return m.templates_kind_compose();
	}
}

export function templateCreatePermission(kind: TemplateKind = 'compose'): 'projects:create' | 'swarm-stacks:create' {
	return kind === 'compose' ? 'projects:create' : 'swarm-stacks:create';
}

export function templateAuthoringHref(template: Pick<Template, 'id' | 'kind'>): string {
	const search = new URLSearchParams({ templateId: template.id });
	if (template.kind === 'service') return resolve(`/(app)/swarm/services/source?${search}`);
	return template.kind === 'stack' ? resolve(`/(app)/swarm/stacks/new?${search}`) : resolve(`/(app)/projects/new?${search}`);
}

function reusableComposeDocument(source: string): Document {
	const document = parseDocument(source, { merge: true });
	if (document.errors.length) throw new Error(m.templates_validation_error());
	document.delete('name');
	const metadata = document.get('x-hivemind', true);
	if (isMap(metadata)) {
		metadata.delete('adopted-service');
		metadata.delete('adopted-containers');
		if (!metadata.items.length) document.delete('x-hivemind');
	}
	return document;
}

export function reusableComposeSource(source: string): string {
	return source.trim() ? reusableComposeDocument(source).toString() : source;
}

export function singleServiceTemplateKey(source: string): string {
	const services = reusableComposeDocument(source).get('services', true);
	if (!isMap(services) || services.items.length !== 1) return '';
	const key = services.items[0]?.key;
	return isScalar(key) && typeof key.value === 'string' ? key.value : '';
}

export function reusableServiceSource(content: string, overrideContent: string, service: string) {
	const primary = reusableComposeDocument(content);
	const override = overrideContent.trim() ? reusableComposeDocument(overrideContent) : undefined;
	const hasService = (document?: Document) => document?.hasIn(['services', service]);
	if (!hasService(primary) && !hasService(override)) throw new Error(m.templates_service_missing());

	function selectService(document: Document, primaryFile = false) {
		const definition = document.toJS()?.services?.[service];
		if (!definition) {
			document.delete('services');
			if (primaryFile) document.set('services', { [service]: {} });
			return document.toString();
		}
		const hasSiblingReference = ['network_mode', 'ipc', 'pid'].some(
			(key) => typeof definition[key] === 'string' && definition[key].startsWith('service:')
		);
		if (
			(definition.depends_on && Object.keys(definition.depends_on).length > 0) ||
			hasSiblingReference ||
			definition.links?.length ||
			definition.volumes_from?.length ||
			(definition.extends?.service && !definition.extends?.file)
		) {
			throw new Error(m.templates_service_has_dependencies());
		}
		const services = document.get('services', true);
		if (!isMap(services)) throw new Error(m.templates_service_missing());
		services.items = services.items.filter(({ key }) => isScalar(key) && key.value === service);
		const selected = document.toString();
		try {
			// A reference to an anchor defined inside a removed service must stay with the stack.
			parseDocument(selected, { merge: true }).toJS();
		} catch {
			throw new Error(m.templates_service_has_dependencies());
		}
		return selected;
	}

	return {
		content: selectService(primary, true),
		overrideContent: override ? selectService(override) : ''
	};
}

export function decodeTemplateFile(content: string): Uint8Array<ArrayBuffer> {
	return Uint8Array.from(atob(content), (character) => character.charCodeAt(0));
}

export function encodeTemplateFile(bytes: Uint8Array): string {
	let encoded = '';
	for (const byte of bytes) encoded += String.fromCharCode(byte);
	return btoa(encoded);
}

export function decodeTemplateWorkspace(bundle?: TemplateBundle) {
	const initialFiles: WorkspaceFileDraft[] = [];
	const initialContents: Record<string, string> = {};
	const initialBinaryFiles: Record<string, boolean> = {};
	const folders = new Set<string>();
	for (const file of bundle?.files ?? []) {
		const { relativePath } = file;
		const bytes = decodeTemplateFile(file.content);
		for (let parent = workspaceFileParentPath(relativePath); parent; parent = workspaceFileParentPath(parent)) {
			folders.add(parent);
		}
		try {
			const content = new TextDecoder('utf-8', { fatal: true, ignoreBOM: true }).decode(bytes);
			initialContents[relativePath] = content;
			initialFiles.push({ relativePath, content });
		} catch {
			initialBinaryFiles[relativePath] = true;
			initialFiles.push({ relativePath, file: new File([bytes], workspaceFileBasename(relativePath)) });
		}
	}
	return {
		initialFiles: [...[...folders].sort().map((relativePath) => ({ relativePath, isDirectory: true })), ...initialFiles],
		initialContents,
		initialBinaryFiles
	};
}

export function composeTemplateFilePaths(contents: string[]): string[] {
	const paths = new Set<string>();
	function addFile(raw: unknown) {
		if (typeof raw !== 'string' || !raw) return;
		const parts = raw.split('/');
		if (raw.startsWith('/') || raw.includes('$') || parts.includes('..')) return;
		const path = parts.filter((part) => part && part !== '.').join('/');
		if (path) paths.add(path);
	}
	for (const content of contents) {
		if (!content.trim()) continue;
		const compose = parseDocument(content).toJS() ?? {};
		for (const resource of [...Object.values(compose.configs ?? {}), ...Object.values(compose.secrets ?? {})]) {
			if (resource && typeof resource === 'object' && 'file' in resource) addFile(resource.file);
		}
		const includes: Array<string | { path: string | string[] }> = Array.isArray(compose.include) ? compose.include : [];
		for (const include of includes) {
			const path = typeof include === 'string' ? include : include?.path;
			for (const item of [path].flat()) addFile(item);
		}
		for (const service of Object.values(compose.services ?? {})) {
			if (!service || typeof service !== 'object' || !('env_file' in service)) continue;
			for (const file of [service.env_file].flat()) {
				addFile(typeof file === 'object' && file && 'path' in file ? file.path : file);
			}
		}
	}
	return [...paths];
}
