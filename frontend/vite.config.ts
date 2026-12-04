import { paraglideVitePlugin } from '@inlang/paraglide-js';
import adapter from '@sveltejs/adapter-static';
import { sveltekit } from '@sveltejs/kit/vite';
import { vitePreprocess } from '@sveltejs/vite-plugin-svelte';
import tailwindcss from '@tailwindcss/vite';
import Icons from 'unplugin-icons/vite';
import { defineConfig, searchForWorkspaceRoot, lazyPlugins } from 'vite-plus';

import nerdFonts from './src/lib/icons/nerd-fonts.json';

const devBackendURL = process.env['DEV_BACKEND_URL'] || 'http://localhost:3552';
const parsedDevBackendURL = new URL(devBackendURL);
const loopbackHosts = new Set(['localhost', '127.0.0.1', '[::1]']);
const loopbackPeers = new Set(['127.0.0.1', '::1', '::ffff:127.0.0.1']);

function parseBooleanEnv(value: string | undefined): boolean | undefined {
	if (value == null || value === '') {
		return undefined;
	}

	switch (value.trim().toLowerCase()) {
		case '1':
		case 'true':
		case 'yes':
		case 'on':
			return true;
		case '0':
		case 'false':
		case 'no':
		case 'off':
			return false;
		default:
			return undefined;
	}
}

const explicitInsecureTLS = parseBooleanEnv(process.env['DEV_BACKEND_INSECURE_TLS']);
const useInsecureLocalTLS =
	explicitInsecureTLS ??
	(parsedDevBackendURL.protocol === 'https:' &&
		(parsedDevBackendURL.hostname === 'localhost' || parsedDevBackendURL.hostname === '127.0.0.1'));

export default defineConfig(() => ({
	plugins: lazyPlugins(() => [
		tailwindcss(),
		sveltekit({
			preprocess: vitePreprocess(),
			adapter: adapter({
				pages: process.env['BUILD_PATH'] ?? '../backend/frontend/dist',
				fallback: 'index.html',
				precompress: true
			})
		}),
		paraglideVitePlugin({
			project: './project.inlang',
			outdir: './src/lib/paraglide',
			cookieName: 'locale',
			strategy: ['cookie', 'preferredLanguage', 'baseLocale']
		}),
		Icons({
			compiler: 'svelte',
			autoInstall: true,
			customCollections: {
				nerd: Object.fromEntries(
					Object.entries(nerdFonts.icons).map(([name, icon]) => [
						name,
						`<svg viewBox="0 0 ${icon.width} ${icon.height}">${icon.body}</svg>`
					])
				)
			}
		})
	]),
	build: {
		target: 'es2022',
		rolldownOptions: {
			checks: {
				pluginTimings: false
			},
			output: {
				codeSplitting: {
					groups: [
						{
							name: 'payload',
							test: (id: string) => id.includes('@sveltejs/kit/src/runtime/client/payload.js'),
							priority: 1
						},
						{
							name: 'preload',
							test: (id: string) => id.includes('vite/preload-helper'),
							priority: 1
						},
						{
							name: 'root',
							test: (id: string) => id.includes('/src/routes/+layout.')
						},
						{
							name: 'auth',
							test: (id: string) => id.includes('/src/routes/(auth)/'),
							entriesAware: true,
							entriesAwareMergeThreshold: 20000
						},
						{
							name: 'app',
							test: (id: string) => id.includes('/src/routes/(app)/+layout.')
						},
						{
							name: 'common',
							minShareCount: 10,
							entriesAware: true,
							entriesAwareMergeThreshold: 20000
						}
					]
				}
			}
		}
	},
	server: {
		allowedHosts: ['arcane-frontend-dev'],
		fs: {
			allow: [searchForWorkspaceRoot(process.cwd())]
		},
		host: process.env['HOST'],
		proxy: {
			'/api': {
				target: devBackendURL,
				changeOrigin: true,
				ws: true,
				secure: !useInsecureLocalTLS,
				configure(proxy) {
					proxy.on('proxyReqWs', (proxyRequest, request) => {
						// The backend sees its own Host. Forward a matching Origin only for the local preview.
						const origin = request.headers.origin;
						const peer = request.socket.remoteAddress;
						if (!origin || !peer || !loopbackPeers.has(peer)) return;

						const preview = URL.parse(origin);
						if (
							preview?.origin === origin &&
							(preview.protocol === 'http:' || preview.protocol === 'https:') &&
							preview.host === request.headers.host &&
							loopbackHosts.has(preview.hostname)
						) {
							proxyRequest.setHeader('Origin', parsedDevBackendURL.origin);
						}
					});
				}
			}
		}
	}
}));
