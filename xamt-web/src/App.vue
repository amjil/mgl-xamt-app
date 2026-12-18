<script setup lang="ts">
import { onMounted, ref } from 'vue';
import { useAuth } from './composables/useAuth';
import { useXamtWorkspace } from './composables/useXamtWorkspace';
import type { ChannelIntegration } from './api/xamt';
import ServerRail from './components/ServerRail.vue';
import ChannelRail from './components/ChannelRail.vue';
import MessageTimeline from './components/MessageTimeline.vue';
import MessageComposer from './components/MessageComposer.vue';
import MemberPanel from './components/MemberPanel.vue';

const auth = useAuth();
const ws = useXamtWorkspace(auth.getAccessToken, () => auth.user.value);

const composerRef = ref<InstanceType<typeof MessageComposer> | null>(null);
const drawerOpen = ref(false);
const showMembers = ref(false);
const modalMode = ref<'' | 'createServer' | 'joinServer' | 'createChannel' | 'integrations'>('');
const inputValue = ref('');
const inviteCodeBanner = ref('');
const integrations = ref<ChannelIntegration[]>([]);
const previewImgUrl = ref('');

onMounted(async () => {
  const authed = await auth.init();
  if (authed) {
    await ws.boot();
  }
});

function openDrawer(): void {
  composerRef.value?.hideKeyboard();
  drawerOpen.value = true;
}

function openModal(mode: 'createServer' | 'joinServer' | 'createChannel'): void {
  composerRef.value?.hideKeyboard();
  drawerOpen.value = false;
  inputValue.value = '';
  modalMode.value = mode;
}

async function handleSelectChannel(channelId: string): Promise<void> {
  drawerOpen.value = false;
  await ws.selectChannel(channelId);
}

async function handleCreateInvite(): Promise<void> {
  if (!ws.activeServerId.value) return;
  drawerOpen.value = false;
  const inv = await ws.api.createInvite(ws.activeServerId.value);
  inviteCodeBanner.value = inv.code;
  await navigator.clipboard?.writeText(inv.code).catch(() => {});
}

async function openIntegrationsModal(): Promise<void> {
  if (!ws.activeChannelId.value) return;
  composerRef.value?.hideKeyboard();
  drawerOpen.value = false;
  integrations.value = await ws.api.listIntegrations(ws.activeChannelId.value);
  inputValue.value = '';
  modalMode.value = 'integrations';
}

async function submitModal(): Promise<void> {
  const val = inputValue.value.trim();
  if (!val) return;

  if (modalMode.value === 'createServer') {
    await ws.createServer(val);
    modalMode.value = '';
  } else if (modalMode.value === 'joinServer') {
    await ws.joinServer(val);
    modalMode.value = '';
  } else if (modalMode.value === 'createChannel') {
    await ws.createChannel(val);
    modalMode.value = '';
  } else if (modalMode.value === 'integrations' && ws.activeChannelId.value) {
    const created = await ws.api.bindEventSubject(ws.activeChannelId.value, val);
    integrations.value = [...integrations.value.filter((i) => i.integration_id !== created.integration_id), created];
    inputValue.value = '';
    return;
  }
  inputValue.value = '';
}

async function removeIntegration(id: string): Promise<void> {
  if (!ws.activeChannelId.value) return;
  await ws.api.unbindEventSubject(ws.activeChannelId.value, id);
  integrations.value = integrations.value.filter((i) => i.integration_id !== id);
}

async function handleRecall(msgId: string): Promise<void> {
  await ws.messaging.client.recallMessage(msgId);
}
</script>

<template>
  <div v-if="auth.loading.value" class="mn-shell xamt-shell" style="align-items: center; justify-content: center; background: var(--xamt-sidebar-bg);">
    <span class="mn-latin" style="color: var(--mn-muted); font-size: 14px;">Loading…</span>
  </div>

  <div v-else-if="!auth.user.value" class="mn-shell xamt-shell" style="align-items: center; justify-content: center; background: radial-gradient(820px 520px at 15% 0%, #dbeafe, transparent 60%), var(--xamt-sidebar-bg);">
    <div class="xamt-modal" style="text-align: center; display: flex; flex-direction: column; gap: 1.25rem; align-items: center; padding: 2rem;">
      <div class="xamt-hero-badge" style="width: 3.5rem; height: 3.5rem; font-size: 26px;">
        <span class="mn-text">ᠬ</span>
      </div>
      <h1 class="mn-h1 mn-text" style="height: 5.5rem; margin: 0;">ᠬᠠᠮᠲᠤ</h1>
      <button type="button" class="xamt-icon-btn primary" style="height: 2.5rem; padding: 0 1.4rem; font-size: 14px;" @click="auth.login">
        Sign in with Mgl ID
      </button>
    </div>
  </div>

  <div v-else class="mn-shell xamt-shell">
    <!-- Mobile-only slim left vertical rail -->
    <aside class="xamt-mobile-rail">
      <button type="button" class="xamt-icon-btn" aria-label="Open navigation" @click="openDrawer">
        <svg width="18" height="18" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round">
          <line x1="3" y1="6" x2="21" y2="6" />
          <line x1="3" y1="12" x2="21" y2="12" />
          <line x1="3" y1="18" x2="21" y2="18" />
        </svg>
      </button>

      <div class="xamt-mobile-channel-title mn-text" @click="openDrawer">
        # {{ ws.activeChannel.value?.name || 'ᠬᠠᠮᠲᠤ' }}
      </div>

      <span class="xamt-status-dot" :class="ws.messaging.connectionState.value" />
    </aside>

    <!-- Mobile drawer backdrop -->
    <div v-if="drawerOpen" class="xamt-drawer-backdrop" @click="drawerOpen = false" />

    <!-- Left navigation panes (inline on desktop, slide-out drawer on mobile) -->
    <div class="xamt-nav-group" :class="{ 'is-open': drawerOpen }">
      <ServerRail
        :servers="ws.servers.value"
        :active-server-id="ws.activeServerId.value"
        @select="ws.selectServer"
        @create="openModal('createServer')"
        @join="openModal('joinServer')"
      />

      <ChannelRail
        :server="ws.activeServer.value"
        :channels="ws.activeChannels.value"
        :active-channel-id="ws.activeChannelId.value"
        :user="auth.user.value"
        :connection-state="ws.messaging.connectionState.value"
        @select="handleSelectChannel"
        @create-channel="openModal('createChannel')"
        @create-invite="handleCreateInvite"
        @manage-integrations="openIntegrationsModal"
        @logout="auth.logout"
      />
    </div>

    <!-- Main Discord-like chat workspace -->
    <div class="xamt-workspace">
      <header class="xamt-topbar">
        <div class="xamt-topbar-left">
          <span class="xamt-conn-pill">
            <span class="xamt-status-dot" :class="ws.messaging.connectionState.value" />
            <span>{{ ws.messaging.connectionState.value }}</span>
          </span>
        </div>

        <div class="xamt-topbar-right">
          <button
            v-if="ws.activeServer.value && (ws.activeServer.value.my_role === 'owner' || ws.activeServer.value.my_role === 'admin')"
            type="button"
            class="xamt-icon-btn"
            title="Channel Event Routes"
            @click="openIntegrationsModal"
          >
            <svg width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round">
              <polygon points="13 2 3 14 12 14 11 22 21 10 12 10 13 2" />
            </svg>
          </button>

          <button
            type="button"
            class="xamt-icon-btn"
            :class="{ active: showMembers }"
            title="Toggle member list"
            @click="showMembers = !showMembers"
          >
            <svg width="17" height="17" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round">
              <path d="M17 21v-2a4 4 0 0 0-4-4H5a4 4 0 0 0-4 4v2" />
              <circle cx="9" cy="7" r="4" />
              <path d="M23 21v-2a4 4 0 0 0-3-3.87" />
              <path d="M16 3.13a4 4 0 0 1 0 7.75" />
            </svg>
          </button>
        </div>
      </header>

      <div class="xamt-main">
        <MessageTimeline
          :channel="ws.activeChannel.value"
          :messages="ws.activeMessages.value"
          :users-by-id="ws.usersById"
          :current-user-id="auth.user.value.user_id"
          :load-older="ws.loadOlder"
          :resolve-attachment-u-r-l="ws.resolveAttachmentURL"
          @retry="ws.messaging.retryMessage"
          @recall="handleRecall"
          @preview-image="previewImgUrl = $event"
        />

        <MessageComposer
          ref="composerRef"
          :disabled="!ws.activeChannel.value"
          @send="({ text, html, isRich, files }) => ws.sendChannelMessage(text, files, { html, isRich })"
        />

        <MemberPanel v-if="showMembers" :members="ws.activeMembers.value" />
      </div>
    </div>
  </div>

  <!-- Modals -->
  <div v-if="modalMode" class="mn-overlay xamt-modal-backdrop" @click.self="modalMode = ''">
    <div class="xamt-modal">
      <h3 style="margin: 0 0 0.85rem; font-size: 15px; color: var(--mn-text);">
        {{
          modalMode === 'createServer' ? 'Create Server' :
          modalMode === 'joinServer' ? 'Join Server' :
          modalMode === 'createChannel' ? 'Create Channel' :
          'Bind Event Subject'
        }}
      </h3>

      <form style="display: flex; gap: 0.5rem;" @submit.prevent="submitModal">
        <input
          v-model="inputValue"
          type="text"
          class="xamt-field-input"
          :placeholder="modalMode === 'integrations' ? 'mgl.<domain>.<aggregate>.<event>' : 'Enter name or code...'"
          required
        />
        <button type="submit" class="xamt-icon-btn primary" style="height: auto; padding: 0 1rem;">OK</button>
      </form>

      <ul v-if="modalMode === 'integrations' && integrations.length" style="margin: 0.9rem 0 0; padding: 0; list-style: none;">
        <li
          v-for="item in integrations"
          :key="item.integration_id"
          style="display: flex; justify-content: space-between; align-items: center; padding: 0.4rem 0; border-top: 1px solid var(--mn-line); font-size: 13px;"
        >
          <code>{{ item.event_subject }}</code>
          <button type="button" class="xamt-icon-btn danger" @click="removeIntegration(item.integration_id)">×</button>
        </li>
      </ul>
    </div>
  </div>

  <!-- Invite code toast -->
  <div
    v-if="inviteCodeBanner"
    class="mn-overlay"
    style="position: fixed; bottom: 1rem; left: 5rem; z-index: 10040; background: #152238; color: #fff; padding: 0.6rem 1rem; border-radius: 0.65rem; font-size: 13px; box-shadow: var(--xamt-shadow-lg);"
  >
    Invite Code: <strong>{{ inviteCodeBanner }}</strong>
    <button type="button" style="margin-left: 0.7rem; background: transparent; border: 0; color: #93c5fd; cursor: pointer;" @click="inviteCodeBanner = ''">×</button>
  </div>

  <!-- Image lightbox -->
  <div v-if="previewImgUrl" class="mn-overlay xamt-modal-backdrop" @click="previewImgUrl = ''">
    <img :src="previewImgUrl" style="max-width: 90vw; max-height: 90vh; border-radius: 0.75rem; box-shadow: var(--xamt-shadow-lg);" />
  </div>
</template>
