<script lang="ts">
	import { createQuery } from '@tanstack/svelte-query';

	import { ArcaneButton } from '#lib/components/arcane-button/index.js';
	import * as Alert from '#lib/components/ui/alert/index.js';
	import * as Card from '#lib/components/ui/card/index.js';
	import { Input } from '#lib/components/ui/input/index.js';
	import { Switch } from '#lib/components/ui/switch/index.js';
	import { Textarea } from '#lib/components/ui/textarea/index.js';
	import { m } from '#lib/paraglide/messages.js';
	import { swarmService } from '#lib/services/swarm-service.js';
	import type { StackSharedInput } from '#lib/types/swarm.js';
	import { extractApiErrorMessage } from '#lib/utils/api.js';
	import { hasPermission } from '#lib/utils/auth.js';
	import { tryCatch } from '#lib/utils/try-catch.js';

	let {
		environmentId,
		stack,
		serviceSource = false,
		onSaved
	}: {
		environmentId: string;
		stack: string;
		serviceSource?: boolean;
		onSaved?: () => void | Promise<void>;
	} = $props();

	const catalog = createQuery(() => ({
		queryKey: ['swarm', environmentId, 'stack-inputs'],
		queryFn: () => swarmService.listStackInputs(environmentId)
	}));
	const editable = $derived(
		hasPermission('swarm-stacks:update', environmentId) &&
			(!serviceSource || hasPermission('swarm-services:update', environmentId))
	);
	let selectedKey = $state<string | undefined>(undefined);
	const selected = $derived(catalog.data?.find(({ key }) => key === selectedKey));
	let key = $state('');
	let value = $state('');
	let secret = $state(false);
	let file = $state('');
	let external = $state(false);
	let local = $state('');
	let busy = $state(false);
	let error = $state('');
	let saved = $state(false);
	const binding = $derived(
		selected?.bindings?.find(
			(entry) =>
				entry.stack === stack &&
				!!entry.serviceSource === serviceSource &&
				(external ? entry.externalKey === file : entry.path === file)
		)
	);

	function select(input?: StackSharedInput) {
		selectedKey = input?.key ?? '';
		key = input?.key ?? '';
		value = input?.content ?? '';
		secret = input?.secret ?? false;
		const existing = input?.bindings?.find((entry) => entry.stack === stack && !!entry.serviceSource === serviceSource);
		external = !!existing?.externalKey;
		file = existing?.externalKey ?? existing?.path ?? '';
		local = '';
		error = '';
		saved = false;
	}

	$effect(() => {
		if (selectedKey === undefined && catalog.data) select(catalog.data[0]);
	});

	async function save(run: () => Promise<unknown>) {
		busy = true;
		error = '';
		saved = false;
		try {
			const result = await tryCatch(run());
			if (result.error) error = extractApiErrorMessage(result.error);
			else {
				saved = true;
				await onSaved?.();
			}
			await catalog.refetch();
		} finally {
			busy = false;
		}
	}

	async function saveShared() {
		await save(async () => {
			await swarmService.saveStackInput(environmentId, { key, content: value, secret });
			selectedKey = key;
			if (secret) value = '';
		});
	}

	async function bindInput(override?: string, detach = false) {
		if (!selected) return;
		const target = external ? { externalKey: file } : { path: file };
		await save(() =>
			swarmService.saveStackInputBinding(environmentId, stack, { key: selected.key, ...target, override, detach }, serviceSource)
		);
		local = '';
	}
</script>

{#if catalog.isPending}
	<p>{m.common_loading()}</p>
{:else if catalog.isError}
	<Alert.Root variant="destructive"><Alert.Description>{extractApiErrorMessage(catalog.error)}</Alert.Description></Alert.Root>
{:else}
	<div class="grid gap-4 xl:grid-cols-2">
		<Card.Root>
			<Card.Header>
				<Card.Title>{m.stack_input_library()}</Card.Title>
				<Card.Description>{m.stack_input_library_description()}</Card.Description>
				<Card.Description>{m.stack_input_deployment_description()}</Card.Description>
			</Card.Header>
			<Card.Content>
				<div class="space-y-4">
					{#if catalog.data?.length}
						<label class="block text-sm font-medium" for="shared-input-picker">{m.stack_shared_input()}</label>
						<select
							id="shared-input-picker"
							class="h-9 w-full rounded-md border bg-background px-2"
							value={selectedKey}
							disabled={busy}
							onchange={(event) => select(catalog.data?.find((input) => input.key === event.currentTarget.value))}
						>
							<option value="">{m.stack_input_new()}</option>
							{#each catalog.data ?? [] as input (input.key)}
								<option value={input.key}>{input.key}</option>
							{/each}
						</select>
					{/if}
					{#if editable}
						<form
							class="space-y-4"
							onsubmit={(event) => {
								event.preventDefault();
								void saveShared();
							}}
						>
							{#if !selected}<label for="stack-input-key">{m.common_name()}</label>
								<Input id="stack-input-key" bind:value={key} required maxlength={128} />
								<div class="flex items-center gap-2">
									<Switch id="stack-input-secret" bind:checked={secret} /><label for="stack-input-secret">{m.secret()}</label>
								</div>
							{/if}
							<label for="stack-input-value">{m.stack_input_shared_value()}</label>
							{#if secret}
								<Input id="stack-input-value" type="password" bind:value required autocomplete="new-password" />
							{:else}
								<Textarea id="stack-input-value" bind:value spellcheck={false} />
							{/if}
							<ArcaneButton
								action="save"
								type="submit"
								customLabel={m.stack_input_save_shared()}
								loading={busy}
								disabled={!key || busy}
							/>
						</form>
					{/if}
					{#if selected?.bindings?.length}
						<h3 class="text-sm font-semibold">{m.stack_input_consumers()}</h3>
						<ul class="max-h-52 divide-y overflow-auto">
							{#each selected.bindings as entry (entry.stack + ':' + !!entry.serviceSource + ':' + entry.path)}
								<li class="flex flex-wrap items-baseline justify-between gap-x-4 py-2 text-sm">
									<span class="break-all">{entry.stack}</span>
									<code class="break-all text-muted-foreground">{entry.externalName ?? entry.path}</code>
									{#if entry.pending}<span>{m.stack_input_pending()}</span>{/if}
								</li>
							{/each}
						</ul>
					{/if}
				</div>
			</Card.Content>
		</Card.Root>
		{#if selected && editable}
			<Card.Root>
				<Card.Header><Card.Title>{m.stack_input_binding()}</Card.Title></Card.Header>
				<Card.Content>
					<div class="space-y-4">
						<div class="flex items-center gap-2">
							<Switch id="stack-input-external" bind:checked={external} onCheckedChange={() => (file = '')} />
							<label for="stack-input-external">{m.stack_input_external()}</label>
						</div>
						<label for="stack-input-file">{external ? m.stack_input_external_key() : m.stack_input_file()}</label>
						<Input id="stack-input-file" bind:value={file} />
						{#if external}<p class="text-sm text-muted-foreground">{m.stack_input_external_hint()}</p>{/if}
						<div class="flex flex-wrap gap-2">
							<ArcaneButton
								action="save"
								customLabel={m.stack_input_inherit()}
								disabled={!file || busy}
								onclick={() => bindInput()}
							/>
							{#if binding}<ArcaneButton
									action="remove"
									customLabel={m.stack_input_detach()}
									disabled={busy}
									onclick={() => bindInput(undefined, true)}
								/>{/if}
						</div>
						<label for="stack-input-local">{m.stack_input_override()}</label>
						{#if secret}
							<Input id="stack-input-local" type="password" bind:value={local} autocomplete="new-password" />
						{:else}
							<Textarea id="stack-input-local" bind:value={local} spellcheck={false} />
						{/if}
						<div class="flex flex-wrap items-center gap-2">
							<ArcaneButton
								action="save"
								customLabel={m.stack_input_save_override()}
								disabled={!file || busy}
								onclick={() => bindInput(local)}
							/>
							{#if binding?.overridden}<span class="text-sm">{m.stack_input_overridden()}</span>{/if}
						</div>
					</div>
				</Card.Content>
			</Card.Root>
		{/if}
	</div>
	{#if error}<Alert.Root variant="destructive"><Alert.Description>{error}</Alert.Description></Alert.Root>{/if}
	{#if saved}<p role="status" class="mt-2 text-sm">{m.stack_input_saved()}</p>{/if}
{/if}
