<script lang="ts">
	import { ArcaneButton } from '#lib/components/arcane-button/index.js';
	import TableIdentityCell from '#lib/components/arcane-table/table-identity-cell.svelte';
	import * as Accordion from '#lib/components/ui/accordion/index.js';
	import { Badge } from '#lib/components/ui/badge/index.js';
	import * as Card from '#lib/components/ui/card/index.js';
	import { Checkbox } from '#lib/components/ui/checkbox/index.js';
	import { Input } from '#lib/components/ui/input/index.js';
	import { ApiKeyIcon, type IconType } from '#lib/icons/index.js';
	import { m } from '#lib/paraglide/messages.js';

	type Entry = { id: string; name: string; match: string; files: string[]; needsDeploymentKey: string[] };
	let {
		entries,
		icon,
		canReplace,
		canKeepKey,
		project,
		busy,
		error,
		key = $bindable(''),
		keepKey = $bindable(false),
		replacements = $bindable({}),
		checkKey
	}: {
		entries: Entry[];
		icon: IconType;
		canReplace: (filename: string) => boolean;
		canKeepKey: boolean;
		project: boolean;
		busy: boolean;
		error: string;
		key: string;
		keepKey: boolean;
		replacements: Record<string, Record<string, string>>;
		checkKey: () => void;
	} = $props();
	let expanded = $state<string[]>([]);
	let autoExpanded = false;
	const hasLockedSecrets = $derived(entries.some(({ files }) => files.some(canReplace)));
	$effect(() => {
		const first = entries.find(({ files }) => files.length);
		if (first && !autoExpanded) {
			expanded = [first.id];
			autoExpanded = true;
		}
	});
</script>

<div class="grid min-w-0 grid-cols-1 gap-4">
	<Accordion.Root type="multiple" bind:value={expanded} class="grid min-w-0">
		{#each entries as entry (entry.id)}
			{@const missing = entry.files.filter((file) => !replacements[entry.id]?.[file]).length}
			{#snippet summary()}
				<TableIdentityCell {icon}>
					{entry.name}
					{#snippet secondary()}<span class="text-xs text-muted-foreground">{entry.match}</span>{/snippet}
				</TableIdentityCell>
				<Badge size="sm" variant={missing ? 'amber' : 'green'} class="ml-auto">
					{missing === 0
						? m.repository_review_ready()
						: entry.files.every(canReplace)
							? missing === 1
								? m.repository_review_secret_one()
								: m.repository_review_secret_count({ count: missing })
							: missing === 1
								? m.repository_review_file_one()
								: m.repository_review_file_count({ count: missing })}
				</Badge>
			{/snippet}
			<Card.Root class="mb-3 last:mb-0">
				{#if entry.files.length}
					<div class="px-4">
						<Accordion.Item value={entry.id} variant="plain">
							<Accordion.Trigger size="sm" level={2} class="text-left">
								{@render summary()}
							</Accordion.Trigger>
							<Accordion.Content>
								<section class="grid gap-2 sm:pl-12">
									<h3 class="font-semibold">
										{entry.files.every(canReplace) ? m.repository_review_secret_values() : m.repository_review_backing_files()}
									</h3>
									{#each entry.files as file (file)}
										{#if entry.needsDeploymentKey.includes(file)}
											<div class="grid gap-1">
												<code class="text-xs-plus break-all">{file}</code>
												<p class="text-sm text-warning">{m.git_stack_review_deployment_key_needed()}</p>
											</div>
										{:else if canReplace(file)}
											<label class="grid items-center gap-1 sm:max-w-2xl sm:grid-cols-2 sm:gap-3">
												<code class="text-xs-plus break-all">{file}</code>
												<Input
													type="password"
													aria-label={m.git_stack_review_replacement({ file })}
													placeholder={m.git_stack_review_replacement_placeholder()}
													autocomplete="new-password"
													disabled={busy}
													value={replacements[entry.id]?.[file] ?? ''}
													oninput={(event) => {
														replacements[entry.id] = { ...replacements[entry.id], [file]: event.currentTarget.value };
													}}
												/>
											</label>
										{:else}
											<code class="break-all">{file}</code>
										{/if}
									{/each}
								</section>
							</Accordion.Content>
						</Accordion.Item>
					</div>
				{:else}
					<div class="flex items-center gap-2 py-2 pr-10 pl-4 text-sm font-medium">
						{@render summary()}
					</div>
				{/if}
			</Card.Root>
		{/each}
	</Accordion.Root>
	{#if hasLockedSecrets}
		<Card.Root>
			<Card.Header>
				<Card.Title
					><span class="flex items-center gap-2"><ApiKeyIcon class="size-4" /> {m.repository_review_unlock()}</span></Card.Title
				>
				<Card.Description
					>{project ? m.repository_review_project_unlock_hint() : m.git_stack_review_locked_secrets()}</Card.Description
				>
			</Card.Header>
			<Card.Content>
				<form
					class="grid gap-3"
					onsubmit={(event) => {
						event.preventDefault();
						checkKey();
					}}
				>
					<div class="flex flex-wrap items-end gap-2">
						<label class="grid w-full max-w-sm gap-1">
							<span class="text-sm font-medium">{m.git_stack_import_age_identity()}</span>
							<Input type="password" bind:value={key} autocomplete="new-password" disabled={busy} />
						</label>
						<ArcaneButton
							action="base"
							tone="outline"
							customLabel={keepKey ? m.git_stack_review_save_key_action() : m.git_stack_review_with_key()}
							type="submit"
							disabled={busy || !key.trim()}
						/>
					</div>
					{#if canKeepKey}
						<div class="flex items-center gap-2">
							<Checkbox id="repository-import-keep-key" bind:checked={keepKey} disabled={busy} />
							<label for="repository-import-keep-key" class="text-sm">{m.git_stack_review_save_key()}</label>
						</div>
					{/if}
				</form>
			</Card.Content>
		</Card.Root>
	{/if}
	{#if error}<p role="alert" class="text-sm text-destructive">{error}</p>{/if}
</div>
