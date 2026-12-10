<script lang="ts">
	import { goto } from '$app/navigation';
	import { resolve } from '$app/paths';
	import { page } from '$app/state';
	import type { ResolvedPathname } from '$app/types';

	import { ArcaneButton } from '#lib/components/arcane-button/index.js';
	import * as Empty from '#lib/components/ui/empty/index.js';
	import { useEnvironmentSettings } from '#lib/hooks/use-environment-settings.svelte.js';
	import { ErrorNotFoundIcon } from '#lib/icons/index.js';
	import { m } from '#lib/paraglide/messages.js';
	import { environmentStore, LOCAL_DOCKER_ENVIRONMENT_ID } from '#lib/stores/environment.store.svelte.js';
	import { requestErrorDetail } from '#lib/utils/api.js';

	let {
		message,
		status,
		title,
		embedded = false,
		showButton = true,
		actionHref = resolve('/(app)/dashboard'),
		actionLabel = m.error_go_to_dashboard()
	}: {
		message?: string;
		embedded?: boolean;
		status?: number;
		title?: string;
		showButton?: boolean;
		actionHref?: ResolvedPathname;
		actionLabel?: string;
	} = $props();

	const environment = $derived(environmentStore.available.find((env) => env.id === page.url.searchParams.get('env')));
	const localSettings = useEnvironmentSettings(() => LOCAL_DOCKER_ENVIRONMENT_ID);

	const isConnectionError = $derived.by(() => {
		const lowerMessage = (message ?? page.error?.message ?? '').toLowerCase();
		const connectionTerms = [
			'cannot connect to the docker daemon',
			'failed to connect to docker',
			'error during connect:',
			'agent is not connected',
			'no active tunnel for environment',
			'tunnel connection closed',
			'proxy request failed'
		];
		return connectionTerms.some((term) => lowerMessage.includes(term));
	});

	const connectionErrorTitle = $derived.by(() => {
		if (environment?.id === LOCAL_DOCKER_ENVIRONMENT_ID) {
			return m.error_connection_local_docker();
		}
		return m.error_connection_remote_environment({ name: environment?.name || 'Unknown' });
	});

	const connectionErrorMessage = $derived.by(() => {
		if (environment?.id === LOCAL_DOCKER_ENVIRONMENT_ID) {
			return m.error_connection_local_docker_desc({
				host: localSettings.current?.values.dockerHost || 'unix:///var/run/docker.sock'
			});
		}
		return m.error_connection_remote_environment_desc({
			name: environment?.name || 'Unknown',
			url: environment?.apiUrl || 'Unknown URL'
		});
	});

	const showConnectionError = $derived(isConnectionError && !!environment);
	const httpStatus = $derived(status ?? page.status);
	const heading = $derived(
		title ??
			page.error?.title ??
			(showConnectionError
				? connectionErrorTitle
				: httpStatus === 403
					? m.common_access_denied()
					: httpStatus === 404
						? m.error_not_found()
						: m.error_generic())
	);
	const detail = $derived(
		requestErrorDetail(heading, showConnectionError ? connectionErrorMessage : (message ?? page.error?.message))
	);
</script>

<div
	class={embedded
		? 'flex h-full flex-1 flex-col items-center justify-center p-8'
		: 'grid h-full min-h-screen place-items-center px-6'}
>
	<Empty.Root>
		<Empty.Header>
			<Empty.Media>
				<ErrorNotFoundIcon class="size-20 text-destructive" aria-hidden="true" />
			</Empty.Media>
			<Empty.Title role="heading" aria-level={1}>{heading}</Empty.Title>
			{#if detail}
				<Empty.Description class="wrap-anywhere whitespace-pre-line">{detail}</Empty.Description>
			{/if}
		</Empty.Header>
		<Empty.Content>
			<div class="flex flex-col gap-3">
				{#if page.error?.moduleLoadFailed}
					<ArcaneButton
						action="base"
						customLabel={m.open_this_page_in_a_new_tab()}
						href={page.url.href}
						target="_blank"
						rel="noopener"
					/>
				{/if}
				{#if showButton}
					<ArcaneButton action="base" customLabel={actionLabel} onclick={() => goto(actionHref)} />
				{/if}
			</div>
		</Empty.Content>
	</Empty.Root>
</div>
