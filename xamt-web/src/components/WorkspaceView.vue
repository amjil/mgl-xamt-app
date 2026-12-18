<script setup lang="ts">
import { onBeforeUnmount, onMounted, ref } from 'vue';
import { useXamtWorkspace } from '../composables/useXamtWorkspace';
import type { ChannelIntegration, ReplyRef, ServerMember, UserProfile, XamtChannel } from '../api/xamt';
import { copyText } from '../utils/clipboard';
import ServerRail from './ServerRail.vue';
import ChannelRail from './ChannelRail.vue';
import MessageTimeline from './MessageTimeline.vue';
import MessageComposer from './MessageComposer.vue';
import MemberPanel from './MemberPanel.vue';
import VerticalTextInput from './VerticalTextInput.vue';

const props = defineProps<{
  user: UserProfile;
  getAccessToken: () => Promise<string>;
}>();

const emit = defineEmits<{
  logout: [];
}>();

const ws = useXamtWorkspace(props.getAccessToken, props.user);

const composerRef = ref<InstanceType<typeof MessageComposer> | null>(null);
const drawerOpen = ref(false);
const showMembers = ref(false);
const replyTarget = ref<ReplyRef | null>(null);

type ModalKind =
  | ''
  | 'createServer'
  | 'editServer'
  | 'joinServer'
  | 'createChannel'
  | 'editChannel'
  | 'integrations';

const modalMode = ref<ModalKind>('');
const editingChannel = ref<XamtChannel | null>(null);
const primaryField = ref('');
const secondaryField = ref('');
const modalError = ref('');
const modalBusy = ref(false);

const toast = ref<{ text: string; kind: 'error' | 'info' } | null>(null);
const inviteBanner = ref<{ code: string; url: string } | null>(null);
const integrations = ref<ChannelIntegration[]>([]);
const lightbox = ref<{ urls: string[]; index: number } | null>(null);

let toastTimer = 0;

function showToast(text: string, kind: 'error' | 'info' = 'info'): void {
  toast.value = { text, kind };
  window.clearTimeout(toastTimer);
  toastTimer = window.setTimeout(() => {
    toast.value = null;
  }, 3800);
}

function showError(err: unknown): void {
  showToast(err instanceof Error ? err.message : String(err), 'error');
}

function onGlobalKeydown(e: KeyboardEvent): void {
  if (lightbox.value) {
    if (e.key === 'Escape') {
      lightbox.value = null;
    } else if (e.key === 'ArrowLeft' && lightbox.value.index > 0) {
      lightbox.value.index -= 1;
    } else if (e.key === 'ArrowRight' && lightbox.value.index < lightbox.value.urls.length - 1) {
      lightbox.value.index += 1;
    }
    return;
  }
  if (e.key !== 'Escape') return;
  if (modalMode.value) modalMode.value = '';
  else if (drawerOpen.value) drawerOpen.value = false;
  else if (replyTarget.value) replyTarget.value = null;
}

onMounted(async () => {
  window.addEventListener('keydown', onGlobalKeydown);
  try {
    await ws.boot();
    // Auto-open join modal when landing from a shared ?invite=CODE URL.
    const params = new URLSearchParams(window.location.search);
    const inviteCode = params.get('invite')?.trim();
    if (inviteCode) {
      params.delete('invite');
      const nextUrl = `${window.location.pathname}${params.toString() ? '?' + params.toString() : ''}`;
      window.history.replaceState({}, '', nextUrl);
      primaryField.value = inviteCode.toUpperCase();
      modalError.value = '';
      modalMode.value = 'joinServer';
    }
  } catch (err) {
    showError(err);
  }
});

onBeforeUnmount(() => {
  window.removeEventListener('keydown', onGlobalKeydown);
  window.clearTimeout(toastTimer);
});

function openDrawer(): void {
  composerRef.value?.hideKeyboard();
  showMembers.value = false;
  drawerOpen.value = true;
}

function toggleMembers(): void {
  if (!showMembers.value) {
    composerRef.value?.hideKeyboard();
    drawerOpen.value = false;
  }
  showMembers.value = !showMembers.value;
}

function openModal(mode: 'createServer' | 'joinServer' | 'createChannel'): void {
  composerRef.value?.hideKeyboard();
  drawerOpen.value = false;
  showMembers.value = false;
  editingChannel.value = null;
  primaryField.value = '';
  secondaryField.value = '';
  modalError.value = '';
  modalMode.value = mode;
}

function openEditServerModal(): void {
  const srv = ws.activeServer.value;
  if (!srv) return;
  composerRef.value?.hideKeyboard();
  drawerOpen.value = false;
  primaryField.value = srv.name;
  secondaryField.value = srv.description || '';
  modalError.value = '';
  modalMode.value = 'editServer';
}

function openEditChannelModal(ch?: XamtChannel | null): void {
  const target = ch ?? ws.activeChannel.value;
  if (!target) return;
  composerRef.value?.hideKeyboard();
  drawerOpen.value = false;
  editingChannel.value = target;
  primaryField.value = target.name;
  secondaryField.value = target.topic || '';
  modalError.value = '';
  modalMode.value = 'editChannel';
}

async function handleSelectServer(serverId: string): Promise<void> {
  replyTarget.value = null;
  try {
    await ws.selectServer(serverId);
  } catch (err) {
    showError(err);
  }
}

async function handleSelectChannel(channelId: string): Promise<void> {
  drawerOpen.value = false;
  replyTarget.value = null;
  try {
    await ws.selectChannel(channelId);
  } catch (err) {
    showError(err);
  }
}

async function handleCreateInvite(): Promise<void> {
  if (!ws.activeServerId.value) return;
  drawerOpen.value = false;
  try {
    const inv = await ws.api.createInvite(ws.activeServerId.value);
    const shareUrl = `${window.location.origin}/?invite=${encodeURIComponent(inv.code)}`;
    inviteBanner.value = { code: inv.code, url: shareUrl };
    await copyText(shareUrl);
    showToast('Copied invite link');
  } catch (err) {
    showError(err);
  }
}

async function copyInvite(text: string): Promise<void> {
  try {
    await copyText(text);
    showToast('Copied');
  } catch (err) {
    showError(err);
  }
}

async function openIntegrationsModal(): Promise<void> {
  if (!ws.activeChannelId.value) return;
  composerRef.value?.hideKeyboard();
  drawerOpen.value = false;
  modalError.value = '';
  primaryField.value = '';
  try {
    integrations.value = await ws.api.listIntegrations(ws.activeChannelId.value);
    modalMode.value = 'integrations';
  } catch (err) {
    showError(err);
  }
}

async function submitModal(): Promise<void> {
  const val = primaryField.value.trim();
  if (!val || modalBusy.value) return;

  modalBusy.value = true;
  modalError.value = '';
  try {
    if (modalMode.value === 'createServer') {
      await ws.createServer(val, secondaryField.value.trim());
      modalMode.value = '';
    } else if (modalMode.value === 'editServer' && ws.activeServer.value) {
      await ws.updateServer(ws.activeServer.value.server_id, val, secondaryField.value.trim());
      modalMode.value = '';
    } else if (modalMode.value === 'joinServer') {
      const code = val.includes('invite=')
        ? new URL(val, window.location.origin).searchParams.get('invite') || val
        : val;
      await ws.joinServer(code);
      modalMode.value = '';
    } else if (modalMode.value === 'createChannel') {
      await ws.createChannel(val, secondaryField.value.trim());
      modalMode.value = '';
    } else if (modalMode.value === 'editChannel' && editingChannel.value) {
      await ws.updateChannel(editingChannel.value.channel_id, val, secondaryField.value.trim());
      modalMode.value = '';
    } else if (modalMode.value === 'integrations' && ws.activeChannelId.value) {
      const created = await ws.api.bindEventSubject(ws.activeChannelId.value, val);
      integrations.value = [
        ...integrations.value.filter((i) => i.integration_id !== created.integration_id),
        created,
      ];
      primaryField.value = '';
      return;
    }
    primaryField.value = '';
    secondaryField.value = '';
  } catch (err) {
    modalError.value = err instanceof Error ? err.message : String(err);
  } finally {
    modalBusy.value = false;
  }
}

async function handleDeleteChannel(): Promise<void> {
  const ch = editingChannel.value;
  if (!ch || modalBusy.value) return;
  if (!window.confirm(`Archive #${ch.name}?`)) return;
  modalBusy.value = true;
  try {
    await ws.archiveChannel(ch.channel_id);
    modalMode.value = '';
  } catch (err) {
    modalError.value = err instanceof Error ? err.message : String(err);
  } finally {
    modalBusy.value = false;
  }
}

async function handleArchiveServer(): Promise<void> {
  const srv = ws.activeServer.value;
  if (!srv || modalBusy.value) return;
  if (!window.confirm(`Archive server "${srv.name}"?`)) return;
  modalBusy.value = true;
  try {
    await ws.archiveServer(srv.server_id);
    modalMode.value = '';
  } catch (err) {
    modalError.value = err instanceof Error ? err.message : String(err);
  } finally {
    modalBusy.value = false;
  }
}

async function handleLeaveServer(): Promise<void> {
  const srv = ws.activeServer.value;
  if (!srv) return;
  if (!window.confirm(`Leave server "${srv.name}"?`)) return;
  try {
    await ws.leaveServer(srv.server_id);
    drawerOpen.value = false;
  } catch (err) {
    showError(err);
  }
}

async function handleToggleAdmin(member: ServerMember): Promise<void> {
  try {
    const nextRole = member.role === 'admin' ? 'member' : 'admin';
    await ws.updateMemberRole(member.user_id, nextRole);
  } catch (err) {
    showError(err);
  }
}

async function handleKickMember(member: ServerMember): Promise<void> {
  if (!window.confirm(`Remove ${member.display_name || member.username}?`)) return;
  try {
    await ws.kickMember(member.user_id);
  } catch (err) {
    showError(err);
  }
}

async function removeIntegration(id: string): Promise<void> {
  if (!ws.activeChannelId.value) return;
  try {
    await ws.api.unbindEventSubject(ws.activeChannelId.value, id);
    integrations.value = integrations.value.filter((i) => i.integration_id !== id);
  } catch (err) {
    modalError.value = err instanceof Error ? err.message : String(err);
  }
}

async function handleSend(payload: {
  text: string;
  html?: string;
  isRich: boolean;
  files: File[];
  replyTo?: ReplyRef | null;
}): Promise<boolean> {
  try {
    await ws.sendChannelMessage(payload.text, payload.files, {
      html: payload.html,
      isRich: payload.isRich,
      replyTo: payload.replyTo,
    });
    return true;
  } catch (err) {
    showError(err);
    return false;
  }
}

async function handleCopyMessage(text: string): Promise<void> {
  try {
    await copyText(text);
    showToast('Copied');
  } catch {
    showToast('Copy failed', 'error');
  }
}

async function handleToggleReaction(payload: { messageId: string; emoji: string }): Promise<void> {
  try {
    await ws.toggleReaction(payload.messageId, payload.emoji);
  } catch (err) {
    showError(err);
  }
}

async function handleRecall(msgId: string): Promise<void> {
  try {
    await ws.messaging.client.recallMessage(msgId);
  } catch (err) {
    showError(err);
  }
}

function isMongolianModal(mode: ModalKind): boolean {
  return (
    mode === 'createServer' ||
    mode === 'editServer' ||
    mode === 'createChannel' ||
    mode === 'editChannel'
  );
}
</script>

<template>
  <div class="mn-shell xamt-shell">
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

      <button
        v-if="ws.activeServer.value"
        type="button"
        class="xamt-icon-btn"
        :class="{ active: showMembers }"
        aria-label="Members"
        @click="toggleMembers"
      >
        <svg width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round">
          <path d="M17 21v-2a4 4 0 0 0-4-4H5a4 4 0 0 0-4 4v2" />
          <circle cx="9" cy="7" r="4" />
        </svg>
      </button>

      <span class="xamt-status-dot" :class="ws.messaging.connectionState.value" />
    </aside>

    <!-- Mobile backdrops -->
    <div v-if="drawerOpen" class="xamt-drawer-backdrop" @click="drawerOpen = false" />
    <div v-if="showMembers" class="xamt-member-backdrop" @click="showMembers = false" />

    <!-- Left navigation panes (inline on desktop, slide-out drawer on mobile) -->
    <div class="xamt-nav-group" :class="{ 'is-open': drawerOpen }">
      <ServerRail
        :servers="ws.servers.value"
        :active-server-id="ws.activeServerId.value"
        :user="user"
        :connection-state="ws.messaging.connectionState.value"
        @select="handleSelectServer"
        @create="openModal('createServer')"
        @join="openModal('joinServer')"
        @logout="emit('logout')"
      />

      <ChannelRail
        :server="ws.activeServer.value"
        :channels="ws.activeChannels.value"
        :active-channel-id="ws.activeChannelId.value"
        :unread-by-channel="ws.unreadByChannel.value"
        @select="handleSelectChannel"
        @create-channel="openModal('createChannel')"
        @edit-channel="openEditChannelModal"
        @edit-server="openEditServerModal"
        @leave-server="handleLeaveServer"
        @create-invite="handleCreateInvite"
        @manage-integrations="openIntegrationsModal"
      />
    </div>

    <!-- Main Discord-like chat workspace (vertical-lr native: left channel bar | timeline | composer | members) -->
    <div class="xamt-workspace">
      <aside class="xamt-channel-bar" aria-label="Channel bar">
        <span
          class="xamt-status-dot xamt-channel-bar__dot"
          :class="ws.messaging.connectionState.value"
          :title="ws.messaging.connectionState.value"
        />

        <div class="xamt-channel-bar__title mn-text" :title="ws.activeChannel.value?.topic || ws.activeChannel.value?.name">
          <span v-if="ws.activeChannel.value" class="xamt-channel-hash">#</span>
          <span>{{ ws.activeChannel.value?.name || 'ᠬᠠᠮᠲᠤ' }}</span>
        </div>

        <div class="xamt-channel-bar__actions">
          <button
            v-if="ws.activeChannel.value && ws.activeServer.value && (ws.activeServer.value.my_role === 'owner' || ws.activeServer.value.my_role === 'admin')"
            type="button"
            class="xamt-icon-btn"
            title="ᠰᠤᠪᠠᠭ ᠵᠠᠰᠠᠬᠤ (Edit Channel)"
            @click="openEditChannelModal(ws.activeChannel.value)"
          >
            <svg width="15" height="15" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round">
              <path d="M12 20h9" />
              <path d="M16.5 3.5a2.121 2.121 0 0 1 3 3L7 19l-4 1 1-4L16.5 3.5z" />
            </svg>
          </button>

          <button
            v-if="ws.activeChannel.value && ws.activeServer.value && (ws.activeServer.value.my_role === 'owner' || ws.activeServer.value.my_role === 'admin')"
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
            v-if="ws.activeServer.value"
            type="button"
            class="xamt-icon-btn"
            :class="{ active: showMembers }"
            title="ᠭᠡᠰᠢᠭᠦᠳ (Members)"
            @click="toggleMembers"
          >
            <svg width="17" height="17" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round">
              <path d="M17 21v-2a4 4 0 0 0-4-4H5a4 4 0 0 0-4 4v2" />
              <circle cx="9" cy="7" r="4" />
              <path d="M23 21v-2a4 4 0 0 0-3-3.87" />
              <path d="M16 3.13a4 4 0 0 1 0 7.75" />
            </svg>
          </button>
        </div>
      </aside>

      <div class="xamt-main">
        <MessageTimeline
          :channel="ws.activeChannel.value"
          :messages="ws.activeMessages.value"
          :reactions-by-msg="ws.reactionsByMsg"
          :users-by-id="ws.usersById"
          :current-user-id="user.user_id"
          :load-older="ws.loadOlder"
          :resolve-attachment-u-r-l="ws.resolveAttachmentURL"
          @create-server="openModal('createServer')"
          @join-server="openModal('joinServer')"
          @reply="replyTarget = $event"
          @copy="handleCopyMessage"
          @toggle-reaction="handleToggleReaction"
          @retry="ws.messaging.retryMessage"
          @recall="handleRecall"
          @open-lightbox="lightbox = $event"
        />

        <MessageComposer
          ref="composerRef"
          :disabled="!ws.activeChannel.value"
          :reply-to="replyTarget"
          :send-message="handleSend"
          @cancel-reply="replyTarget = null"
        />

        <MemberPanel
          v-if="showMembers"
          :members="ws.activeMembers.value"
          :current-user-id="user.user_id"
          :my-role="ws.activeServer.value?.my_role"
          @toggle-admin="handleToggleAdmin"
          @kick="handleKickMember"
          @close="showMembers = false"
        />
      </div>
    </div>
  </div>

  <!-- Modals -->
  <Teleport to="body">
    <div v-if="modalMode" class="mn-overlay xamt-modal-backdrop" @click.self="modalMode = ''">
      <div class="xamt-modal" :class="{ 'is-vertical-form': isMongolianModal(modalMode) }">
        <h3 style="margin: 0 0 0.85rem; font-size: 15px; color: var(--mn-text);">
          {{
            modalMode === 'createServer' ? 'Create Server' :
            modalMode === 'editServer' ? 'Server Settings' :
            modalMode === 'joinServer' ? 'Join Server' :
            modalMode === 'createChannel' ? 'Create Channel' :
            modalMode === 'editChannel' ? 'Channel Settings' :
            'Bind Event Subject'
          }}
        </h3>

        <!-- Native Traditional Mongolian vertical-lr form for Server & Channel names/topics -->
        <form v-if="isMongolianModal(modalMode)" class="xamt-vform" @submit.prevent="submitModal">
          <div class="xamt-vform-columns">
            <div class="xamt-vform-col">
              <label class="xamt-vform-label mn-text">ᠨᠡᠷ᠎ᠡ</label>
              <VerticalTextInput
                v-model="primaryField"
                :disabled="modalBusy"
                :autofocus="true"
                placeholder="ᠨᠡᠷ᠎ᠡ ᠪᠢᠴᠢᠬᠦ…"
                @submit="submitModal"
              />
            </div>

            <div class="xamt-vform-col">
              <label class="xamt-vform-label mn-text">
                {{ modalMode === 'createChannel' || modalMode === 'editChannel' ? 'ᠰᠡᠳᠦᠪ' : 'ᠲᠠᠢᠯᠪᠤᠷᠢ' }}
              </label>
              <VerticalTextInput
                v-model="secondaryField"
                :disabled="modalBusy"
                :multiline="true"
                placeholder="ᠲᠠᠢᠯᠪᠤᠷᠢ…"
              />
            </div>
          </div>

          <p v-if="modalError" style="margin: 0; font-size: 12.5px; color: var(--mn-danger);">
            {{ modalError }}
          </p>

          <div class="xamt-modal-footer">
            <button
              v-if="modalMode === 'editChannel'"
              type="button"
              class="xamt-icon-btn danger bordered"
              :disabled="modalBusy"
              @click="handleDeleteChannel"
            >
              Archive Channel
            </button>
            <button
              v-else-if="modalMode === 'editServer' && ws.activeServer.value?.my_role === 'owner'"
              type="button"
              class="xamt-icon-btn danger bordered"
              :disabled="modalBusy"
              @click="handleArchiveServer"
            >
              Archive Server
            </button>
            <div style="margin-left: auto; display: flex; gap: 0.45rem;">
              <button type="button" class="xamt-icon-btn bordered" @click="modalMode = ''">Cancel</button>
              <button type="submit" class="xamt-icon-btn primary" style="padding: 0 1rem;" :disabled="modalBusy || !primaryField.trim()">
                Save
              </button>
            </div>
          </div>
        </form>

        <!-- Latin ASCII form for Invite Codes & Event Bus Subjects -->
        <template v-else>
          <form style="display: flex; gap: 0.5rem;" @submit.prevent="submitModal">
            <input
              v-model="primaryField"
              type="text"
              class="xamt-field-input"
              :disabled="modalBusy"
              :placeholder="modalMode === 'integrations' ? 'mgl.<domain>.<aggregate>.<event>' : 'Invite code or URL...'"
              required
            />
            <button type="submit" class="xamt-icon-btn primary" style="height: auto; padding: 0 1rem;" :disabled="modalBusy">
              OK
            </button>
          </form>

          <p v-if="modalError" style="margin: 0.6rem 0 0; font-size: 12.5px; color: var(--mn-danger);">
            {{ modalError }}
          </p>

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
        </template>
      </div>
    </div>
  </Teleport>

  <!-- Toast -->
  <div
    v-if="toast"
    class="mn-overlay"
    :style="{
      position: 'fixed',
      top: '1rem',
      right: '1rem',
      zIndex: 550,
      background: toast.kind === 'error' ? '#991b1b' : '#152238',
      color: '#fff',
      padding: '0.6rem 0.95rem',
      borderRadius: '0.65rem',
      fontSize: '13px',
      maxWidth: '22rem',
      boxShadow: 'var(--xamt-shadow-lg)',
    }"
  >
    {{ toast.text }}
  </div>

  <!-- Invite code / share link toast -->
  <div
    v-if="inviteBanner"
    class="mn-overlay"
    style="position: fixed; bottom: 1rem; left: 5rem; z-index: 550; background: #152238; color: #fff; padding: 0.65rem 1rem; border-radius: 0.7rem; font-size: 13px; display: flex; align-items: center; gap: 0.6rem; box-shadow: var(--xamt-shadow-lg);"
  >
    <span>Invite: <strong>{{ inviteBanner.code }}</strong></span>
    <button type="button" class="xamt-icon-btn primary" style="height: 1.7rem; font-size: 11px;" @click="copyInvite(inviteBanner.url)">
      Copy Link
    </button>
    <button type="button" style="background: transparent; border: 0; color: #93c5fd; cursor: pointer;" @click="inviteBanner = null">×</button>
  </div>

  <!-- Gallery Lightbox -->
  <div v-if="lightbox" class="mn-overlay xamt-lightbox" @click.self="lightbox = null">
    <button type="button" class="xamt-lightbox__close" aria-label="Close" @click="lightbox = null">×</button>
    <button
      v-if="lightbox.urls.length > 1 && lightbox.index > 0"
      type="button"
      class="xamt-lightbox__nav xamt-lightbox__nav--prev"
      aria-label="Previous"
      @click="lightbox.index -= 1"
    >
      ‹
    </button>
    <img :src="lightbox.urls[lightbox.index]" class="xamt-lightbox__img" alt="" />
    <button
      v-if="lightbox.urls.length > 1 && lightbox.index < lightbox.urls.length - 1"
      type="button"
      class="xamt-lightbox__nav xamt-lightbox__nav--next"
      aria-label="Next"
      @click="lightbox.index += 1"
    >
      ›
    </button>
    <div v-if="lightbox.urls.length > 1" class="xamt-lightbox__counter">
      {{ lightbox.index + 1 }} / {{ lightbox.urls.length }}
    </div>
  </div>
</template>
