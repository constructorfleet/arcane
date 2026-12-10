<script lang="ts">
	import { ArcaneButton } from '#lib/components/arcane-button/index.js';
	import TableIdentityCell from '#lib/components/arcane-table/table-identity-cell.svelte';
	import * as Accordion from '#lib/components/ui/accordion/index.js';
	import { Badge } from '#lib/components/ui/badge/index.js';
	import * as Card from '#lib/components/ui/card/index.js';
	import { Checkbox } from '#lib/components/ui/checkbox/index.js';
	import { Input } from '#lib/components/ui/input/index.js';
	import * as Table from '#lib/components/ui/table/index.js';
	import { ApiKeyIcon, FileTextIcon, type IconType } from '#lib/icons/index.js';
	import { m } from '#lib/paraglide/messages.js';

	type Entry = { id: string; name: string; match: string; files: string[]; needsDeploymentKey: string[] };
	let {
		entries,
		icon,
		canReplace,
		canKeepKey = false,
		project = false,
		busy,
		error = '',
		retention,
		key = $bindable(''),
		keepKey = $bindable(false),
		replacements = $bindable({}),
		checkKey
	}: {
		entries: Entry[];
		icon: IconType;
		canReplace: (filename: string) => boolean;
		canKeepKey?: boolean;
		project?: boolean;
		busy: boolean;
		error?: string;
		retention?: { eligible: string[]; selected: string[]; onChange: (files: string[]) => void };
		key?: string;
		keepKey?: boolean;
		replacements?: Record<string, Record<string, string>>;
		checkKey?: () => void;
	} = $props();
	let expanded = $state<string[]>([]);
	let autoExpanded = false;
	const hasLockedSecrets = $derived(!!checkKey && entries.some(({ files }) => files.some(canReplace)));
	$effect(() => {
		const first = entries.find(({ files }) => files.length);
		if (first && !autoExpanded) {
			expanded = [first.id];
			autoExpanded = true;
		}
	});
</script>

{#snippet replacement(entry: Entry, file: string)}
	{#if entry.needsDeploymentKey.includes(file)}
		<p class="text-sm text-warning">{m.git_stack_review_deployment_key_needed()}</p>
	{:else if canReplace(file)}
		<Input
			type="password"
			aria-label={m.git_stack_review_replacement({ file })}
			placeholder={m.git_stack_review_replacement_placeholder()}
			autocomplete="new-password"
			disabled={busy || retention?.selected.includes(file)}
			value={replacements[entry.id]?.[file] ?? ''}
			oninput={(event) => {
				replacements[entry.id] = { ...replacements[entry.id], [file]: event.currentTarget.value };
			}}
		/>
	{/if}
{/snippet}

<div class="grid min-w-0 grid-cols-1 gap-4">
	<Accordion.Root type="multiple" bind:value={expanded} class="grid min-w-0">
		{#each entries as entry (entry.id)}
			{@const eligible = entry.files.filter((file) => retention?.eligible.includes(file))}
			{@const keepCount = eligible.filter((file) => retention?.selected.includes(file)).length}
			{@const missing = entry.files.filter(
				(file) => !retention?.selected.includes(file) && !replacements[entry.id]?.[file]
			).length}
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
									{#if retention}
										<p class="text-sm text-muted-foreground">{m.keep_existing_secrets_hint()}</p>
									{/if}
									<Table.Root contract="import-review-files">
										<Table.Header>
											<Table.Row>
												{#if retention}
													<Table.Head class="w-36">
														<label class="flex items-center gap-2">
															<Checkbox
																aria-label={m.keep_all_existing_secrets()}
																checked={eligible.length > 0 && keepCount === eligible.length}
																indeterminate={keepCount > 0 && keepCount < eligible.length}
																disabled={busy || eligible.length === 0}
																onCheckedChange={(checked) => retention.onChange(checked ? eligible : [])}
															/>
															{m.keep_existing()}
														</label>
													</Table.Head>
												{/if}
												<Table.Head>{m.workspace_upload_file_label()}</Table.Head>
												<Table.Head>{m.podman_secrets_new_value_label()}</Table.Head>
											</Table.Row>
										</Table.Header>
										<Table.Body>
											{#each entry.files as file (file)}
												<Table.Row>
													{#if retention}
														<Table.Cell>
															{#if eligible.includes(file)}
																<Checkbox
																	aria-label={m.keep_existing_secret({ file })}
																	checked={retention.selected.includes(file)}
																	disabled={busy}
																	onCheckedChange={(checked) =>
																		retention.onChange(
																			checked ? [...retention.selected, file] : retention.selected.filter((item) => item !== file)
																		)}
																/>
															{/if}
														</Table.Cell>
													{/if}
													<Table.Cell data-column-id="file"
														><TableIdentityCell icon={FileTextIcon}
															><code class="text-xs-plus break-all">{file}</code></TableIdentityCell
														></Table.Cell
													>
													<Table.Cell>{@render replacement(entry, file)}</Table.Cell>
												</Table.Row>
											{/each}
										</Table.Body>
									</Table.Root>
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
						checkKey?.();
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
