<script lang="ts">
	import { goto } from '$app/navigation';
	import { resolve } from '$app/paths';
	import { page } from '$app/state';
	import { createMutation, useQueryClient } from '@tanstack/svelte-query';
	import { untrack } from 'svelte';
	import { toast } from 'svelte-sonner';
	import { z } from 'zod/v4';

	import FormInput from '#lib/components/form/form-input.svelte';
	import SwitchWithLabel from '#lib/components/form/labeled-switch.svelte';
	import { Checkbox } from '#lib/components/ui/checkbox/index.js';
	import { Label } from '#lib/components/ui/label/index.js';
	import * as Select from '#lib/components/ui/select/index.js';
	import { GitBranchIcon } from '#lib/icons/index.js';
	import { ResourceDetailLayout } from '#lib/layouts/index.js';
	import { m } from '#lib/paraglide/messages.js';
	import { queryKeys } from '#lib/query/query-keys.js';
	import { gitRepositoryService } from '#lib/services/git-repository-service.js';
	import type { GitRepository, GitRepositoryUse } from '#lib/types/gitops.js';
	import type { GitRepositoryCreate, GitRepositoryUpdate } from '#lib/types/ui/gitops.js';
	import { extractApiErrorMessage } from '#lib/utils/api.js';
	import { changedFields } from '#lib/utils/payload.js';
	import { previousResourcePath } from '#lib/utils/resource-navigation.js';
	import { createForm, preventDefault } from '#lib/utils/settings.svelte.js';

	let { repositoryToEdit = null }: { repositoryToEdit?: GitRepository | null } = $props();

	let clearToken = $state(false);
	let clearSshKey = $state(false);
	let clearSigningKey = $state(false);
	let formElement = $state<HTMLFormElement>();
	const queryClient = useQueryClient();
	const backUrl = $derived(
		previousResourcePath(
			page.url.href,
			repositoryToEdit
				? resolve('/(app)/gitops/repositories/[id]', { id: repositoryToEdit.id })
				: resolve('/(app)/gitops/repositories')
		)
	);
	const saveRepository = createMutation(() => ({
		mutationFn: (payload: GitRepositoryCreate | GitRepositoryUpdate) =>
			repositoryToEdit
				? gitRepositoryService.updateRepository(repositoryToEdit.id, payload)
				: gitRepositoryService.createRepository(payload as GitRepositoryCreate),
		onSuccess: async () => {
			toast.success(
				repositoryToEdit
					? m.common_update_success({ resource: m.resource_repository() })
					: m.common_create_success({ resource: m.resource_repository() })
			);
			await queryClient.invalidateQueries({ queryKey: queryKeys.gitRepositories.all });
			await goto(backUrl);
		},
		onError: (error) => {
			toast.error(m.common_save_failed(), { description: extractApiErrorMessage(error) });
		}
	}));

	type GitProvider = '' | 'github' | 'gitlab' | 'gitea' | 'bitbucket';

	const useOptions: { id: GitRepositoryUse; label: () => string }[] = [
		{ id: 'import', label: m.git_import_source },
		{ id: 'storage', label: m.managed_storage },
		{ id: 'backup', label: m.git_backup_destination }
	];
	let uses = $state<GitRepositoryUse[]>(untrack(() => repositoryToEdit?.uses ?? []));

	function setUse(use: GitRepositoryUse, checked: boolean | 'indeterminate') {
		uses = checked === true ? [...uses, use] : uses.filter((item) => item !== use);
	}

	const providerLabels: Record<GitProvider, string> = {
		'': m.detect_from_url(),
		github: m.common_github(),
		gitlab: m.gitlab(),
		gitea: m.gitea_forgejo(),
		bitbucket: m.bitbucket()
	};

	let isEditMode = $derived(!!repositoryToEdit);

	const formSchema = z.object({
		name: z.string().min(1, m.common_name_required()),
		url: z.string().min(1, m.common_url_required()),
		provider: z.enum(['', 'github', 'gitlab', 'gitea', 'bitbucket']).default(''),
		authType: z.enum(['none', 'http', 'ssh']),
		username: z.string().optional(),
		token: z.string().optional(),
		sshKey: z.string().optional(),
		sshHostKeyVerification: z.enum(['strict', 'accept_new', 'skip']).default('accept_new'),
		commitAuthorName: z.string().optional(),
		commitAuthorEmail: z.union([z.literal(''), z.email(m.common_invalid_email())]).optional(),
		signingKey: z.string().optional(),
		signingKeyPassphrase: z.string().optional(),
		description: z.string().optional(),
		enabled: z.boolean().default(true)
	});

	const formData = untrack(() => ({
		name: repositoryToEdit?.name ?? '',
		url: repositoryToEdit?.url ?? '',
		provider: (repositoryToEdit?.provider ?? '') as GitProvider,
		authType: (repositoryToEdit?.authType ?? 'http') as 'none' | 'http' | 'ssh',
		username: repositoryToEdit?.username || '',
		token: '',
		sshKey: '',
		sshHostKeyVerification: (repositoryToEdit?.sshHostKeyVerification || 'accept_new') as 'strict' | 'accept_new' | 'skip',
		commitAuthorName: repositoryToEdit?.commitAuthorName || '',
		commitAuthorEmail: repositoryToEdit?.commitAuthorEmail || '',
		signingKey: '',
		signingKeyPassphrase: '',
		description: repositoryToEdit?.description || '',
		enabled: repositoryToEdit?.enabled ?? true
	}));

	const form = createForm<typeof formSchema>(formSchema, formData);
	let inputs = $derived(form.inputs);

	let hasToken = $derived(!!repositoryToEdit?.hasToken);
	let hasSshKey = $derived(!!repositoryToEdit?.hasSshKey);
	let hasSigningKey = $derived(!!repositoryToEdit?.hasSigningKey);
	let urlChanged = $derived(isEditMode && inputs.url.value.trim() !== repositoryToEdit?.url);
	let tokenNeedsAttention = $derived(urlChanged && hasToken && !clearToken && !inputs.token?.value?.trim());
	let sshKeyNeedsAttention = $derived(urlChanged && hasSshKey && !clearSshKey && !inputs.sshKey?.value?.trim());

	let selectedAuthType = $state<{ value: string; label: string }>({
		value: formData.authType,
		label: getAuthTypeLabel(formData.authType)
	});

	let selectedSshHostKeyVerification = $state<{ value: string; label: string }>({
		value: formData.sshHostKeyVerification,
		label: getSshHostKeyVerificationLabel(formData.sshHostKeyVerification)
	});

	function getAuthTypeLabel(type: string): string {
		switch (type) {
			case 'http':
				return m.git_repository_auth_http();
			case 'ssh':
				return m.git_repository_auth_ssh();
			default:
				return m.none();
		}
	}

	function getSshHostKeyVerificationLabel(mode: string): string {
		switch (mode) {
			case 'strict':
				return m.git_repository_ssh_host_key_strict();
			case 'skip':
				return m.git_repository_ssh_host_key_skip();
			default:
				return m.git_repository_ssh_host_key_accept_new();
		}
	}

	function clearCredentialErrors() {
		if (inputs.token) inputs.token.error = null;
		if (inputs.sshKey) inputs.sshKey.error = null;
	}

	function repositoryFields(
		values: z.infer<typeof formSchema>,
		authType: string,
		sshHostKeyVerification: string
	): GitRepositoryCreate {
		return {
			name: values.name,
			url: values.url,
			provider: values.provider,
			authType,
			username: authType === 'http' ? values.username : undefined,
			sshHostKeyVerification: authType === 'ssh' ? sshHostKeyVerification : undefined,
			commitAuthorName: values.commitAuthorName?.trim() ?? '',
			commitAuthorEmail: values.commitAuthorEmail?.trim() ?? '',
			description: values.description,
			enabled: values.enabled
		};
	}

	function getPayload(data: z.infer<typeof formSchema>): GitRepositoryCreate | GitRepositoryUpdate {
		const fields = repositoryFields(data, selectedAuthType.value, selectedSshHostKeyVerification.value);
		const payload: GitRepositoryCreate | GitRepositoryUpdate = isEditMode
			? changedFields(repositoryFields(formData, formData.authType, formData.sshHostKeyVerification), fields)
			: fields;

		if (!isEditMode || uses.join(',') !== (repositoryToEdit?.uses ?? []).join(',')) payload.uses = uses;

		if (hasToken && clearToken) payload.token = '';
		else if ((selectedAuthType.value === 'http' || hasToken) && data.token) payload.token = data.token;
		if (hasSshKey && clearSshKey) payload.sshKey = '';
		else if ((selectedAuthType.value === 'ssh' || hasSshKey) && data.sshKey) payload.sshKey = data.sshKey;

		if (hasSigningKey && clearSigningKey) payload.signingKey = '';
		else {
			if (data.signingKey) payload.signingKey = data.signingKey;
			if (data.signingKeyPassphrase) payload.signingKeyPassphrase = data.signingKeyPassphrase;
		}

		return payload;
	}

	const canSave = $derived(!isEditMode || Object.keys(getPayload(form.data())).length > 0);

	function handleSubmit() {
		if (saveRepository.isPending || !canSave) return;
		const data = form.validate();
		if (tokenNeedsAttention && inputs.token) inputs.token.error = m.git_repository_token_url_change();
		if (sshKeyNeedsAttention && inputs.sshKey) inputs.sshKey.error = m.git_repository_ssh_key_url_change();
		if (!data || tokenNeedsAttention || sshKeyNeedsAttention) return;
		saveRepository.mutate(getPayload(data));
	}
</script>

<ResourceDetailLayout
	title={repositoryToEdit?.name ?? m.git_repository_add_title()}
	icon={GitBranchIcon}
	{backUrl}
	actions={[
		{
			id: 'save',
			action: isEditMode ? 'save' : 'create',
			placement: 'primary',
			label: isEditMode ? m.common_save_changes() : m.common_add_button({ resource: m.resource_repository_cap() }),
			onclick: () => formElement?.requestSubmit(),
			loading: saveRepository.isPending,
			disabled: saveRepository.isPending || !canSave
		}
	]}
>
	<form bind:this={formElement} onsubmit={preventDefault(handleSubmit)} class="grid max-w-3xl gap-5 border-t pt-5">
		<button type="submit" hidden disabled={saveRepository.isPending || !canSave}>{m.common_save_changes()}</button>
		<FormInput label={m.git_repository_name()} type="text" placeholder={m.common_name_placeholder()} bind:input={inputs.name} />

		<FormInput
			label={m.git_repository_url()}
			type="text"
			placeholder={m.git_repository_url_placeholder()}
			oninput={clearCredentialErrors}
			bind:input={inputs.url}
		/>

		<div class="space-y-2">
			<Label for="provider">{m.git_provider()}</Label>
			<Select.Root type="single" bind:value={inputs.provider.value}>
				<Select.Trigger id="provider" class="w-full">
					<span>{providerLabels[inputs.provider.value]}</span>
				</Select.Trigger>
				<Select.Content>
					{#each Object.entries(providerLabels) as [value, label] (value)}
						<Select.Item {value}>{label}</Select.Item>
					{/each}
				</Select.Content>
			</Select.Root>
			<p class="text-xs text-muted-foreground">{m.git_provider_description()}</p>
		</div>

		<div class="space-y-2">
			<Label for="authType">{m.git_repository_auth_type()}</Label>
			<Select.Root
				type="single"
				bind:value={selectedAuthType.value}
				onValueChange={(v) => {
					if (v === 'none' || v === 'http' || v === 'ssh') {
						selectedAuthType = { value: v, label: getAuthTypeLabel(v) };
						inputs.authType.value = v;
					}
				}}
			>
				<Select.Trigger id="authType" class="w-full">
					<span>{selectedAuthType.label}</span>
				</Select.Trigger>
				<Select.Content>
					<Select.Item value="none">{m.none()}</Select.Item>
					<Select.Item value="http">{m.git_repository_auth_http()}</Select.Item>
					<Select.Item value="ssh">{m.git_repository_auth_ssh()}</Select.Item>
				</Select.Content>
			</Select.Root>
		</div>

		{#if selectedAuthType.value === 'http'}
			<FormInput label={m.common_username()} type="text" bind:input={inputs.username} />
		{/if}
		{#if selectedAuthType.value === 'http' || hasToken}
			<FormInput
				label={m.common_token()}
				type="password"
				placeholder={hasToken && !urlChanged ? m.common_keep_placeholder() : m.common_token_placeholder()}
				warningText={tokenNeedsAttention ? m.git_repository_token_url_change() : undefined}
				disabled={clearToken}
				oninput={clearCredentialErrors}
				bind:input={inputs.token}
			/>
			{#if hasToken}
				<SwitchWithLabel
					id="clearRepositoryToken"
					label={m.git_repository_clear_token()}
					onCheckedChange={clearCredentialErrors}
					bind:checked={clearToken}
				/>
			{/if}
		{/if}
		{#if selectedAuthType.value === 'ssh' || hasSshKey}
			<FormInput
				label={m.git_repository_ssh_key_label()}
				type="textarea"
				placeholder={hasSshKey && !urlChanged ? m.common_keep_placeholder() : m.git_repository_ssh_key_placeholder()}
				warningText={sshKeyNeedsAttention ? m.git_repository_ssh_key_url_change() : undefined}
				disabled={clearSshKey}
				rows={6}
				oninput={clearCredentialErrors}
				bind:input={inputs.sshKey}
			/>
			{#if hasSshKey}
				<SwitchWithLabel
					id="clearRepositorySshKey"
					label={m.git_repository_clear_ssh_key()}
					onCheckedChange={clearCredentialErrors}
					bind:checked={clearSshKey}
				/>
			{/if}
		{/if}
		{#if selectedAuthType.value === 'ssh'}
			<div class="space-y-2">
				<Label for="sshHostKeyVerification">{m.git_repository_ssh_host_key_verification()}</Label>
				<Select.Root
					type="single"
					bind:value={selectedSshHostKeyVerification.value}
					onValueChange={(v) => {
						if (v === 'strict' || v === 'accept_new' || v === 'skip') {
							selectedSshHostKeyVerification = { value: v, label: getSshHostKeyVerificationLabel(v) };
							inputs.sshHostKeyVerification.value = v;
						}
					}}
				>
					<Select.Trigger id="sshHostKeyVerification" class="w-full">
						<span>{selectedSshHostKeyVerification.label}</span>
					</Select.Trigger>
					<Select.Content>
						<Select.Item value="accept_new">
							<div class="flex flex-col">
								<span>{m.git_repository_ssh_host_key_accept_new()}</span>
								<span class="text-xs text-muted-foreground">{m.git_repository_ssh_host_key_accept_new_description()}</span>
							</div>
						</Select.Item>
						<Select.Item value="strict">
							<div class="flex flex-col">
								<span>{m.git_repository_ssh_host_key_strict()}</span>
								<span class="text-xs text-muted-foreground">{m.git_repository_ssh_host_key_strict_description()}</span>
							</div>
						</Select.Item>
						<Select.Item value="skip">
							<div class="flex flex-col">
								<span>{m.git_repository_ssh_host_key_skip()}</span>
								<span class="text-xs text-muted-foreground">{m.git_repository_ssh_host_key_skip_description()}</span>
							</div>
						</Select.Item>
					</Select.Content>
				</Select.Root>
				<p class="text-xs text-muted-foreground">{m.git_repository_ssh_host_key_verification_description()}</p>
			</div>
		{/if}

		<div class="space-y-3 border-t border-border/50 pt-4">
			<div>
				<p class="text-sm font-medium">{m.commit_identity()}</p>
				<p class="text-xs text-muted-foreground">{m.commit_identity_description()}</p>
			</div>
			<div class="grid gap-3 sm:grid-cols-2">
				<FormInput
					label={m.commit_author_name()}
					type="text"
					placeholder={m.layout_title()}
					bind:input={inputs.commitAuthorName}
				/>
				<FormInput
					label={m.commit_author_email()}
					type="text"
					placeholder="arcane@localhost"
					bind:input={inputs.commitAuthorEmail}
				/>
			</div>
			<FormInput
				label={m.signing_key()}
				type="textarea"
				placeholder={hasSigningKey ? m.common_keep_placeholder() : m.signing_key_placeholder()}
				disabled={clearSigningKey}
				rows={4}
				bind:input={inputs.signingKey}
			/>
			{#if hasSigningKey}
				<SwitchWithLabel
					id="clearRepositorySigningKey"
					label={m.git_repository_clear_signing_key()}
					bind:checked={clearSigningKey}
				/>
			{/if}
			{#if !clearSigningKey}
				<FormInput
					label={m.signing_key_passphrase()}
					type="password"
					placeholder={hasSigningKey ? m.common_keep_placeholder() : ''}
					bind:input={inputs.signingKeyPassphrase}
				/>
			{/if}
		</div>

		<FormInput
			label={m.common_description()}
			type="text"
			placeholder={m.common_description_placeholder()}
			bind:input={inputs.description}
		/>

		<fieldset class="space-y-2">
			<legend class="text-sm font-medium">{m.repository_use()}</legend>
			{#each useOptions as { id, label } (id)}
				<div class="flex min-h-11 items-center gap-3">
					<Checkbox id={`repository-use-${id}`} checked={uses.includes(id)} onCheckedChange={(checked) => setUse(id, checked)} />
					<Label for={`repository-use-${id}`}>{label()}</Label>
				</div>
			{/each}
		</fieldset>

		<SwitchWithLabel
			id="isEnabledSwitch"
			label={m.common_enabled()}
			description={m.common_enabled_description()}
			bind:checked={inputs.enabled.value}
		/>
	</form>
</ResourceDetailLayout>
