<script lang="ts">
  import { onMount } from "svelte";
  import type { Provider } from "@bindings/domain/models.js";
  import { auth } from "../../stores/auth.svelte.js";
  import { m } from "../../paraglide/messages.js";
  import { getLocaleVersion } from "../../stores/locale.svelte.js";
  import { providerRoleLabel } from "$lib/labels.js";
  import { errorCode } from "$lib/error.js";
  import { PracticeConfigService, AuditService } from "@bindings/services/index.js";

  let { onopensettings }: { onopensettings: () => void } = $props();

  let providers = $state<Provider[]>([]);
  let loading = $state(true);
  let loadFailed = $state(false);
  let selectedProvider = $state<Provider | null>(null);
  let pinInput = $state("");
  let errorMsg = $state("");
  let isLoggingIn = $state(false);
  let pinEl = $state<HTMLInputElement | null>(null);

  // Loaded here rather than passed in, so the list is current every time the app locks.
  onMount(async () => {
    try {
      const list = await PracticeConfigService.ListProviders();
      providers = ((list?.filter(Boolean) as Provider[]) || []).filter((p) => p.is_active);
    } catch (e) {
      console.error("Failed to load providers for sign-in:", e);
      loadFailed = true;
    } finally {
      loading = false;
    }
  });

  function selectProvider(p: Provider) {
    selectedProvider = p;
    pinInput = "";
    errorMsg = "";
  }

  $effect(() => {
    pinEl?.focus();
  });

  async function handleLogin(e: Event) {
    e.preventDefault();
    if (!selectedProvider || isLoggingIn) return;

    const currentAttemptProvider = selectedProvider;
    const currentPin = pinInput;
    isLoggingIn = true;

    try {
      const token = await AuditService.CreateSession(currentAttemptProvider.id, currentPin);

      if (selectedProvider !== currentAttemptProvider) {
        AuditService.DestroySession(token).catch(console.error);
        return;
      }

      auth.commitSession(currentAttemptProvider, token);
    } catch (err: any) {
      if (selectedProvider !== currentAttemptProvider) return;
      if (errorCode(err) === "incorrect_pin") {
        errorMsg = m.staff_login_incorrect_pin();
      } else {
        errorMsg = m.staff_login_failed();
      }
      pinInput = "";
    } finally {
      isLoggingIn = false;
    }
  }
</script>

<div
  class="min-h-screen flex items-center justify-center bg-slate-950 text-slate-100 p-4 dark-app-wrapper"
  data-locale={getLocaleVersion()}
>
  <button
    type="button"
    onclick={onopensettings}
    class="fixed top-4 right-4 flex h-9 w-9 items-center justify-center rounded-xl border border-slate-700/80 bg-slate-800/90 text-slate-300 hover:bg-slate-700 hover:text-white transition-all shadow-sm cursor-pointer"
    title={m.settings_title()}
    aria-label={m.header_settings_label()}
  >
    <svg
      viewBox="0 0 24 24"
      fill="none"
      stroke="currentColor"
      stroke-width="2"
      stroke-linecap="round"
      stroke-linejoin="round"
      class="h-5 w-5"
    >
      <circle cx="12" cy="12" r="3"></circle>
      <path
        d="M19.4 15a1.65 1.65 0 0 0 .33 1.82l.06.06a2 2 0 0 1 0 2.83 2 2 0 0 1-2.83 0l-.06-.06a1.65 1.65 0 0 0-1.82-.33 1.65 1.65 0 0 0-1 1.51V21a2 2 0 0 1-2 2 2 2 0 0 1-2-2v-.09A1.65 1.65 0 0 0 9 19.4a1.65 1.65 0 0 0-1.82.33l-.06.06a2 2 0 0 1-2.83 0 2 2 0 0 1 0-2.83l.06-.06a1.65 1.65 0 0 0 .33-1.82 1.65 1.65 0 0 0-1.51-1H3a2 2 0 0 1-2-2 2 2 0 0 1 2-2h.09A1.65 1.65 0 0 0 4.6 9a1.65 1.65 0 0 0-.33-1.82l-.06-.06a2 2 0 0 1 0-2.83 2 2 0 0 1 2.83 0l.06.06a1.65 1.65 0 0 0 1.82.33H9a1.65 1.65 0 0 0 1-1.51V3a2 2 0 0 1 2-2 2 2 0 0 1 2 2v.09a1.65 1.65 0 0 0 1 1.51 1.65 1.65 0 0 0 1.82-.33l.06-.06a2 2 0 0 1 2.83 0 2 2 0 0 1 0 2.83l-.06.06a1.65 1.65 0 0 0-.33 1.82V9a1.65 1.65 0 0 0 1.51 1H21a2 2 0 0 1 2 2 2 2 0 0 1-2 2h-.09a1.65 1.65 0 0 0-1.51 1z"
      ></path>
    </svg>
  </button>

  <div class="w-full max-w-md rounded-2xl border border-slate-700/80 bg-slate-900 p-8 shadow-2xl">
    <div class="flex items-center gap-4 mb-6">
      <img
        src="/sourceicon.svg"
        alt={m.header_logo_alt()}
        class="h-10 w-10 rounded-xl shadow-md shadow-purple-500/20 object-contain"
      />
      <div>
        <h1 class="m-0 text-2xl font-bold text-slate-100 tracking-tight">
          {m.staff_login_title()}
        </h1>
        <p class="m-0 mt-1 text-sm text-slate-400">{m.staff_login_subtitle()}</p>
      </div>
    </div>

    {#if loading}
      <p class="text-slate-400 text-sm text-center py-4">{m.common_loading()}</p>
    {:else if !selectedProvider}
      <div class="grid grid-cols-1 gap-2 max-h-[400px] overflow-y-auto pr-2 custom-scrollbar">
        {#each providers as p}
          <button
            type="button"
            onclick={() => selectProvider(p)}
            class="flex items-center gap-3 w-full rounded-xl border border-slate-700 bg-slate-800/50 p-3 hover:bg-slate-700 hover:border-slate-600 transition-colors text-left"
          >
            <div
              class="flex h-10 w-10 items-center justify-center rounded-full text-white font-bold text-sm shadow-md flex-shrink-0"
              style="background-color: {p.color || '#3b82f6'};"
            >
              {p.name.charAt(0)}
            </div>
            <div>
              <h4 class="font-bold text-slate-100">{p.name}</h4>
              <p class="text-xs font-medium text-sky-400 capitalize">{providerRoleLabel(p.role)}</p>
            </div>
          </button>
        {/each}
        {#if providers.length === 0}
          <p class="text-slate-400 text-sm text-center py-4">
            {loadFailed ? m.staff_login_load_error() : m.staff_login_no_providers()}
          </p>
        {/if}
      </div>
    {:else}
      <form onsubmit={handleLogin} class="space-y-4">
        <div
          class="flex items-center gap-3 mb-6 p-3 rounded-xl bg-slate-800/50 border border-slate-700"
        >
          <button
            type="button"
            onclick={() => (selectedProvider = null)}
            class="text-slate-400 hover:text-white mr-2"
            aria-label={m.common_back()}
          >
            <svg
              viewBox="0 0 24 24"
              fill="none"
              stroke="currentColor"
              stroke-width="2"
              class="w-5 h-5"
            >
              <line x1="19" y1="12" x2="5" y2="12"></line>
              <polyline points="12 19 5 12 12 5"></polyline>
            </svg>
          </button>
          <div
            class="flex h-10 w-10 items-center justify-center rounded-full text-white font-bold text-sm shadow-md"
            style="background-color: {selectedProvider.color || '#3b82f6'};"
          >
            {selectedProvider.name.charAt(0)}
          </div>
          <div>
            <h4 class="font-bold text-slate-100">{selectedProvider.name}</h4>
            <p class="text-xs font-medium text-sky-400 capitalize">
              {providerRoleLabel(selectedProvider.role)}
            </p>
          </div>
        </div>

        <div>
          <label for="pin-input" class="block text-sm font-semibold text-slate-300 mb-2">
            {m.staff_login_enter_pin()}
          </label>
          <input
            bind:this={pinEl}
            id="pin-input"
            type="password"
            bind:value={pinInput}
            disabled={isLoggingIn}
            placeholder="****"
            maxlength="4"
            inputmode="numeric"
            pattern="[0-9]*"
            class="w-full rounded-xl border {errorMsg
              ? 'border-rose-500'
              : 'border-slate-700'} bg-slate-900 px-4 py-3 text-lg tracking-[0.5em] text-center text-white focus:border-sky-500 focus:outline-none disabled:opacity-50 disabled:cursor-not-allowed"
          />
          {#if errorMsg}
            <p class="text-rose-400 text-xs font-semibold mt-2 text-center">{errorMsg}</p>
          {/if}
        </div>

        <button
          type="submit"
          disabled={isLoggingIn}
          class="w-full btn btn-primary justify-center py-3 font-bold text-sm shadow-md shadow-sky-500/20 mt-4 disabled:opacity-50 disabled:cursor-not-allowed"
        >
          {isLoggingIn ? m.common_loading() : m.staff_login_signin()}
        </button>
      </form>
    {/if}
  </div>
</div>
