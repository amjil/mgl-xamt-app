<script setup lang="ts">
import { computed, nextTick, onBeforeUnmount, onMounted, ref, watch } from 'vue';
import { useXamtWorkspace } from '../composables/useXamtWorkspace';
import { useNotifications } from '../composables/useNotifications';
import { useMessageSearch } from '../composables/useMessageSearch';
import { usePwa } from '../composables/usePwa';
import { useWebPush } from '../composables/useWebPush';
import type {
  AvailableEventSubject,
  ChannelIntegration,
  ReplyRef,
  ServerMember,
  UserProfile,
  XamtChannel,
} from '../api/xamt';
import type { NotificationItem } from '../api/notifications';
import type { MessageSearchHit } from '@mgl-messaging';
import { copyText } from '../utils/clipboard';
import { t } from '../i18n/mn';
import {
  isRecallWindowExpiredError,
  isRecallWindowOpen,
  RECALL_WINDOW_EXPIRED_MESSAGE,
} from '../utils/recallWindow';
import ServerRail from './ServerRail.vue';
import ChannelRail from './ChannelRail.vue';
import MessageTimeline from './MessageTimeline.vue';
import MessageComposer from './MessageComposer.vue';
import MemberPanel from './MemberPanel.vue';
import NotificationDrawer from './NotificationDrawer.vue';
import SearchDrawer from './SearchDrawer.vue';
import VerticalTextInput from './VerticalTextInput.vue';

const props = defineProps<{
  user: UserProfile;
  getAccessToken: () => Promise<string>;
}>();

const emit = defineEmits<{
  logout: [];
}>();

const ws = useXamtWorkspace(props.getAccessToken, props.user);
const pwa = usePwa();
const webPush = useWebPush(ws.api);

const composerRef = ref<InstanceType<typeof MessageComposer> | null>(null);
const primaryInputRef = ref<InstanceType<typeof VerticalTextInput> | null>(null);
const secondaryInputRef = ref<InstanceType<typeof VerticalTextInput> | null>(null);
const drawerOpen = ref(false);
const showMembers = ref(false);
const replyTarget = ref<ReplyRef | null>(null);

type ModalKind =
  | ''
  | 'createServer'
  | 'editServer'
  | 'editNickname'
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
const availableSubjects = ref<AvailableEventSubject[]>([]);
const bindingPresetSubject = ref('');

function isMongolianText(text: string): boolean {
  return /[\u1800-\u18AF]/.test(text);
}

function isSubjectBound(subject: string): boolean {
  return integrations.value.some((i) => i.event_subject === subject);
}

async function applyPresetSubject(subject: string): Promise<void> {
  if (!ws.activeChannelId.value || modalBusy.value || isSubjectBound(subject)) return;
  primaryField.value = subject;
  modalBusy.value = true;
  bindingPresetSubject.value = subject;
  modalError.value = '';
  try {
    const created = await ws.api.bindEventSubject(ws.activeChannelId.value, subject);
    integrations.value = [
      ...integrations.value.filter((i) => i.integration_id !== created.integration_id),
      created,
    ];
    primaryField.value = '';
    showToast(`${t('toastBoundSubject')} · ${subject}`);
  } catch (err) {
    modalError.value = err instanceof Error ? err.message : String(err);
  } finally {
    bindingPresetSubject.value = '';
    modalBusy.value = false;
  }
}

const lightbox = ref<{ urls: string[]; index: number } | null>(null);

interface ConfirmDialogState {
  title: string;
  target: string;
  confirmLabel: string;
  danger?: boolean;
  onConfirm: () => Promise<void>;
}

const confirmDialog = ref<ConfirmDialogState | null>(null);
const confirmBusy = ref(false);
const memberBusy = ref(false);

function openConfirm(state: ConfirmDialogState): void {
  composerRef.value?.hideKeyboard();
  confirmDialog.value = state;
}

async function submitConfirm(): Promise<void> {
  const dialog = confirmDialog.value;
  if (!dialog || confirmBusy.value) return;
  confirmBusy.value = true;
  try {
    await dialog.onConfirm();
    confirmDialog.value = null;
  } finally {
    confirmBusy.value = false;
  }
}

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

const notif = useNotifications({
  getAccessToken: props.getAccessToken,
  activeChannelId: ws.activeChannelId,
  allChannels: ws.allChannels,
  onIncomingAlert: (alert) => {
    showToast(`${alert.title}${alert.body ? ` — ${alert.body}` : ''}`);
  },
});

const highlightedMessageId = ref('');
let highlightTimer: ReturnType<typeof setTimeout> | null = null;

const search = useMessageSearch({
  searchMessages: ws.searchMessages,
  activeServerId: ws.activeServerId,
  activeConversationId: ws.activeConversationId,
  activeChannels: ws.activeChannels,
  allChannels: ws.allChannels,
});

const accountMenuOpen = ref(false);

const currentUserLabel = computed(
  () => props.user.display_name || props.user.username || 'user',
);
const currentUserInitial = computed(
  () => Array.from(currentUserLabel.value.trim())[0]?.toUpperCase() || 'U',
);

const connectionStatusLabel = computed(() => {
  if (ws.messaging.connectionState.value === 'connected') return t('statusConnected');
  if (ws.messaging.connectionState.value === 'disconnected') return t('statusDisconnected');
  return t('statusConnecting');
});

const otherChannelsUnreadCount = computed(() => {
  const ids = new Set<string>([
    ...Object.keys(ws.unreadByChannel.value),
    ...Object.keys(notif.notifyByChannel.value),
  ]);
  let total = 0;
  for (const chId of ids) {
    if (chId === ws.activeChannelId.value) continue;
    total += Math.max(
      ws.unreadByChannel.value[chId] ?? 0,
      notif.notifyByChannel.value[chId] ?? 0,
    );
  }
  return total;
});

const hasOtherChannelAlert = computed(() =>
  Object.entries(notif.notifyByChannel.value).some(
    ([chId, cnt]) => chId !== ws.activeChannelId.value && cnt > 0,
  ),
);

watch(
  () => search.hits.value,
  (list) => {
    const senderIds = list.map((h) => h.sender_id).filter(Boolean);
    if (senderIds.length > 0) {
      void ws.ensureUsersLoaded(senderIds);
    }
  },
);

function resolveAuthorName(userId: string): string {
  const active = ws.activeUsersById.value[userId];
  if (active) return active.display_name || active.username || userId.slice(0, 8);
  if (userId === props.user.user_id) {
    return props.user.display_name || props.user.username || 'Me';
  }
  return userId.slice(0, 8);
}

function pulseHighlightMessage(messageId: string): void {
  if (highlightTimer) clearTimeout(highlightTimer);
  // Reset first so clicking the same hit twice replays the CSS keyframe
  highlightedMessageId.value = '';
  requestAnimationFrame(() => {
    highlightedMessageId.value = messageId;
    const selector = `[data-message-id="${CSS.escape(messageId)}"]`;
    const el = document.querySelector<HTMLElement>(selector);
    el?.scrollIntoView({ behavior: 'smooth', block: 'center', inline: 'center' });
    highlightTimer = setTimeout(() => {
      highlightedMessageId.value = '';
      highlightTimer = null;
    }, 1800);
  });
}

async function handleSelectSearchHit(hit: MessageSearchHit): Promise<void> {
  composerRef.value?.hideKeyboard();
  const target = search.channelByConvId.value[hit.conversation_id];
  const serverId = target?.server_id ?? ws.activeServerId.value;
  const channelId = target?.channel_id ?? ws.activeChannelId.value;
  if (!channelId) return;

  search.closeDrawer();
  try {
    await ws.jumpToChannelMessage(serverId, channelId, hit.message_id);
    await nextTick();
    pulseHighlightMessage(hit.message_id);
  } catch (err) {
    showError(err);
  }
}

function handleReturnToLatest(): void {
  ws.exitActiveJumpMode();
  nextTick(() => {
    // Scroll timeline to the newest (rightmost) edge
    const scroller = document.querySelector<HTMLElement>('.xamt-timeline');
    if (scroller) {
      scroller.scrollTo({ left: scroller.scrollWidth, behavior: 'smooth' });
    }
  });
}

function closeFloatingPanels(except?: 'nav' | 'members' | 'notifications' | 'search' | 'account'): void {
  if (except !== 'nav') drawerOpen.value = false;
  if (except !== 'members') showMembers.value = false;
  if (except !== 'notifications') notif.drawerOpen.value = false;
  if (except !== 'search' && search.drawerOpen.value) search.closeDrawer();
  if (except !== 'account') accountMenuOpen.value = false;
}

function toggleAccountMenu(): void {
  if (!accountMenuOpen.value) {
    composerRef.value?.hideKeyboard();
    closeFloatingPanels('account');
  }
  accountMenuOpen.value = !accountMenuOpen.value;
}

function postToServiceWorker(msg: Record<string, unknown>): void {
  if (typeof navigator === 'undefined' || !('serviceWorker' in navigator)) return;
  if (navigator.serviceWorker.controller) {
    navigator.serviceWorker.controller.postMessage(msg);
    return;
  }
  void navigator.serviceWorker.ready
    .then((reg) => reg.active?.postMessage(msg))
    .catch(() => {});
}

async function navigateByPath(rawUrl: string): Promise<void> {
  let parsed: URL;
  try {
    parsed = new URL(rawUrl, window.location.origin);
  } catch {
    return;
  }
  const m = parsed.pathname.match(/^\/servers\/([0-9a-f-]{36})\/channels\/([0-9a-f-]{36})$/i);
  if (!m) return;
  const [, serverId, channelId] = m;
  const messageId = parsed.searchParams.get('message_id')?.trim() || '';

  closeFloatingPanels();
  if (messageId) {
    try {
      await ws.jumpToChannelMessage(serverId, channelId, messageId);
      await nextTick();
      pulseHighlightMessage(messageId);
      return;
    } catch {
      // Fallback to channel open
    }
  }
  await ws.jumpToChannel(serverId, channelId);
}

function onServiceWorkerMessage(event: MessageEvent): void {
  const data = event.data as { type?: string; url?: string; notificationId?: string } | undefined;
  if (data?.type !== 'XAMT_NAVIGATE') return;

  if (data.notificationId) {
    const existing = notif.items.value.find((n) => n.notification_id === data.notificationId);
    if (existing) void notif.markItemRead(existing);
  }
  if (data.url) void navigateByPath(data.url);
}

// Keep browser URL synchronized with active server/channel so SW push suppression matches accurately
watch(
  () => [ws.activeServerId.value, ws.activeChannelId.value] as const,
  ([sid, cid]) => {
    if (!sid || !cid) return;
    const nextPath = `/servers/${sid}/channels/${cid}`;
    if (window.location.pathname !== nextPath) {
      window.history.replaceState({}, '', nextPath);
    }
  },
);

// Keep OS PWA app icon badge synchronized with unread total
watch(
  () => Math.max(notif.totalUnread.value, otherChannelsUnreadCount.value),
  (count) => {
    postToServiceWorker({ type: count > 0 ? 'SET_BADGE' : 'CLEAR_BADGE', count });
  },
  { immediate: true },
);

async function handleLogout(): Promise<void> {
  await webPush.disablePush(true);
  postToServiceWorker({ type: 'CLEAR_BADGE' });
  emit('logout');
}

function openSearchDrawer(scope: 'channel' | 'server' = 'channel'): void {
  composerRef.value?.hideKeyboard();
  closeFloatingPanels('search');
  search.openDrawer(scope);
}

async function handleJumpToRemoteMessage(messageId: string): Promise<void> {
  if (!ws.activeChannelId.value || !messageId) return;
  try {
    await ws.jumpToChannelMessage(ws.activeServerId.value, ws.activeChannelId.value, messageId);
    await nextTick();
    pulseHighlightMessage(messageId);
  } catch (err) {
    showError(err);
  }
}

async function handleOpenNotification(item: NotificationItem): Promise<void> {
  await notif.markItemRead(item);
  notif.drawerOpen.value = false;

  if (item.app_id === 'xamt') {
    let serverId = String(item.metadata?.server_id || '');
    let channelId = String(item.metadata?.channel_id || '');
    let messageId = String(item.metadata?.message_id || '');

    if (item.deep_link) {
      try {
        const parsed = new URL(item.deep_link, window.location.origin);
        const m = parsed.pathname.match(
          /^\/servers\/([0-9a-f-]{36})\/channels\/([0-9a-f-]{36})$/i,
        );
        if (m) {
          if (!serverId) serverId = m[1];
          if (!channelId) channelId = m[2];
        }
        if (!messageId) {
          messageId = parsed.searchParams.get('message_id')?.trim() || '';
        }
      } catch {
        // Ignore malformed deep_link
      }
    }

    if (!channelId && item.scope_key?.startsWith('ch:')) {
      channelId = item.scope_key.slice(3);
    }
    if (!channelId && item.deep_link) {
      const m = item.deep_link.match(/\/channels\/([0-9a-f-]{36})/i);
      if (m) channelId = m[1];
    }

    if (channelId) {
      if (messageId) {
        try {
          await ws.jumpToChannelMessage(serverId, channelId, messageId);
          await nextTick();
          pulseHighlightMessage(messageId);
          return;
        } catch {
          // Fall back to opening channel when target message is unavailable
        }
      }
      await ws.jumpToChannel(serverId, channelId);
      return;
    }
  }

  if (item.deep_link && /^https?:\/\//i.test(item.deep_link)) {
    window.open(item.deep_link, '_blank', 'noopener,noreferrer');
  }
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

  if ((e.metaKey || e.ctrlKey) && e.key.toLowerCase() === 'k') {
    e.preventDefault();
    if (search.drawerOpen.value) {
      search.closeDrawer();
    } else {
      openSearchDrawer();
    }
    return;
  }

  if (e.key !== 'Escape') return;
  if (confirmDialog.value) {
    if (!confirmBusy.value) confirmDialog.value = null;
    return;
  }
  if (modalMode.value) modalMode.value = '';
  else if (search.drawerOpen.value) search.closeDrawer();
  else if (notif.drawerOpen.value) notif.drawerOpen.value = false;
  else if (showMembers.value) showMembers.value = false;
  else if (accountMenuOpen.value) accountMenuOpen.value = false;
  else if (drawerOpen.value) drawerOpen.value = false;
  else if (replyTarget.value) replyTarget.value = null;
}

onMounted(async () => {
  window.addEventListener('keydown', onGlobalKeydown);
  const initialDeepLink = window.location.pathname + window.location.search;
  const initialMatch = window.location.pathname.match(
    /^\/servers\/([0-9a-f-]{36})\/channels\/([0-9a-f-]{36})$/i,
  );
  const initialMessageId =
    new URLSearchParams(window.location.search).get('message_id')?.trim() || '';
  const initialInvite =
    new URLSearchParams(window.location.search).get('invite')?.trim() || '';
  if ('serviceWorker' in navigator) {
    navigator.serviceWorker.addEventListener('message', onServiceWorkerMessage);
  }
  try {
    await ws.boot(
      initialMatch
        ? { serverId: initialMatch[1], channelId: initialMatch[2] }
        : undefined,
    );
    if (initialMatch && initialMessageId) {
      await navigateByPath(initialDeepLink);
    }
    if (initialInvite) {
      primaryField.value = initialInvite.toUpperCase();
      modalError.value = '';
      modalMode.value = 'joinServer';
    }
  } catch (err) {
    showError(err);
  }
});

onBeforeUnmount(() => {
  window.removeEventListener('keydown', onGlobalKeydown);
  if ('serviceWorker' in navigator) {
    navigator.serviceWorker.removeEventListener('message', onServiceWorkerMessage);
  }
  window.clearTimeout(toastTimer);
  if (highlightTimer) clearTimeout(highlightTimer);
});

function openDrawer(): void {
  composerRef.value?.hideKeyboard();
  closeFloatingPanels('nav');
  drawerOpen.value = true;
}

function toggleMembers(): void {
  if (!showMembers.value) {
    composerRef.value?.hideKeyboard();
    closeFloatingPanels('members');
  }
  showMembers.value = !showMembers.value;
}

function openNotificationsDrawer(): void {
  composerRef.value?.hideKeyboard();
  closeFloatingPanels('notifications');
  void notif.openDrawer();
}

function openModal(mode: 'createServer' | 'joinServer' | 'createChannel'): void {
  composerRef.value?.hideKeyboard();
  closeFloatingPanels();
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
  closeFloatingPanels();
  primaryField.value = srv.name;
  secondaryField.value = srv.description || '';
  modalError.value = '';
  modalMode.value = 'editServer';
}

function openEditNicknameModal(): void {
  if (!ws.activeServer.value) return;
  composerRef.value?.hideKeyboard();
  closeFloatingPanels();
  const me = ws.activeMembers.value.find((m) => m.user_id === props.user.user_id);
  primaryField.value = me?.nickname || '';
  secondaryField.value = '';
  modalError.value = '';
  modalMode.value = 'editNickname';
}

function openEditChannelModal(ch?: XamtChannel | null): void {
  const target = ch ?? ws.activeChannel.value;
  if (!target) return;
  composerRef.value?.hideKeyboard();
  closeFloatingPanels();
  editingChannel.value = target;
  primaryField.value = target.name;
  secondaryField.value = target.topic || '';
  modalError.value = '';
  modalMode.value = 'editChannel';
}

async function handleSelectServer(serverId: string): Promise<void> {
  try {
    await ws.selectServer(serverId);
  } catch (err) {
    showError(err);
  }
}

async function handleSelectChannel(channelId: string): Promise<void> {
  drawerOpen.value = false;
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
    showToast(t('toastCopiedInvite'));
  } catch (err) {
    showError(err);
  }
}

async function copyInvite(text: string): Promise<void> {
  try {
    await copyText(text);
    showToast(t('toastCopied'));
  } catch (err) {
    showError(err);
  }
}

async function openIntegrationsModal(): Promise<void> {
  if (!ws.activeChannelId.value) return;
  composerRef.value?.hideKeyboard();
  closeFloatingPanels();
  modalError.value = '';
  primaryField.value = '';
  try {
    const [bound, presets] = await Promise.all([
      ws.api.listIntegrations(ws.activeChannelId.value),
      ws.api.listEventSubjects().catch(() => [] as AvailableEventSubject[]),
    ]);
    integrations.value = bound;
    availableSubjects.value = presets;
    modalMode.value = 'integrations';
  } catch (err) {
    showError(err);
  }
}

function onAsciiInput(e: Event): void {
  const el = e.target as HTMLTextAreaElement;
  const cleaned = el.value.replace(/[\r\n]+/g, '');
  if (el.value !== cleaned) el.value = cleaned;
  primaryField.value = cleaned;
}

function onAsciiKeydown(e: KeyboardEvent): void {
  if (e.key !== 'Enter' || e.isComposing || e.keyCode === 229) return;
  e.preventDefault();
  void submitModal();
}

async function submitModal(): Promise<void> {
  const mode = modalMode.value;
  if (modalBusy.value) return;
  composerRef.value?.hideKeyboard();

  if (isMongolianModal(mode)) {
    if (primaryInputRef.value) {
      primaryField.value = await primaryInputRef.value.commitAndRelease();
    }
    if (secondaryInputRef.value) {
      secondaryField.value = await secondaryInputRef.value.commitAndRelease();
    }
    await nextTick();
  }

  const val = primaryField.value.trim();
  if (!val && mode !== 'editNickname') return;

  modalBusy.value = true;
  modalError.value = '';
  try {
    if (mode === 'editNickname') {
      await ws.updateMyNickname(val);
      if (modalMode.value === 'editNickname') modalMode.value = '';
      showToast(val ? t('toastNicknameUpdated') : t('toastNicknameReset'));
    } else if (mode === 'createServer') {
      await ws.createServer(val, secondaryField.value.trim());
      if (modalMode.value === 'createServer') modalMode.value = '';
    } else if (mode === 'editServer' && ws.activeServer.value) {
      await ws.updateServer(ws.activeServer.value.server_id, val, secondaryField.value.trim());
      if (modalMode.value === 'editServer') modalMode.value = '';
    } else if (mode === 'joinServer') {
      const code = val.includes('invite=')
        ? new URL(val, window.location.origin).searchParams.get('invite') || val
        : val;
      await ws.joinServer(code);
      if (modalMode.value === 'joinServer') modalMode.value = '';
    } else if (mode === 'createChannel') {
      await ws.createChannel(val, secondaryField.value.trim());
      if (modalMode.value === 'createChannel') modalMode.value = '';
    } else if (mode === 'editChannel' && editingChannel.value) {
      await ws.updateChannel(editingChannel.value.channel_id, val, secondaryField.value.trim());
      if (modalMode.value === 'editChannel') modalMode.value = '';
    } else if (mode === 'integrations' && ws.activeChannelId.value) {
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

function handleDeleteChannel(): void {
  const ch = editingChannel.value;
  if (!ch || modalBusy.value) return;
  openConfirm({
    title: t('archiveChannel'),
    target: `# ${ch.name}`,
    confirmLabel: t('close'),
    danger: true,
    onConfirm: async () => {
      modalBusy.value = true;
      try {
        await ws.archiveChannel(ch.channel_id);
        modalMode.value = '';
      } catch (err) {
        modalError.value = err instanceof Error ? err.message : String(err);
      } finally {
        modalBusy.value = false;
      }
    },
  });
}

function handleArchiveServer(): void {
  const srv = ws.activeServer.value;
  if (!srv || modalBusy.value) return;
  openConfirm({
    title: t('archiveCommunity'),
    target: srv.name,
    confirmLabel: t('close'),
    danger: true,
    onConfirm: async () => {
      modalBusy.value = true;
      try {
        await ws.archiveServer(srv.server_id);
        modalMode.value = '';
      } catch (err) {
        modalError.value = err instanceof Error ? err.message : String(err);
      } finally {
        modalBusy.value = false;
      }
    },
  });
}

function handleLeaveServer(): void {
  const srv = ws.activeServer.value;
  if (!srv) return;
  openConfirm({
    title: t('leaveCommunity'),
    target: srv.name,
    confirmLabel: t('logout'),
    danger: true,
    onConfirm: async () => {
      try {
        await ws.leaveServer(srv.server_id);
        drawerOpen.value = false;
        showMembers.value = false;
        replyTarget.value = null;
      } catch (err) {
        showError(err);
      }
    },
  });
}

async function handleToggleAdmin(member: ServerMember): Promise<void> {
  if (memberBusy.value) return;
  memberBusy.value = true;
  try {
    const nextRole = member.role === 'admin' ? 'member' : 'admin';
    await ws.updateMemberRole(member.user_id, nextRole);
    showToast(nextRole === 'admin' ? t('toastPromotedAdmin') : t('toastDemotedMember'));
  } catch (err) {
    showError(err);
  } finally {
    memberBusy.value = false;
  }
}

function handleKickMember(member: ServerMember): void {
  if (memberBusy.value) return;
  openConfirm({
    title: t('kickMemberTitle'),
    target: member.nickname || member.display_name || member.username,
    confirmLabel: t('kickAction'),
    danger: true,
    onConfirm: async () => {
      memberBusy.value = true;
      try {
        await ws.kickMember(member.user_id);
        showToast(t('toastMemberRemoved'));
      } catch (err) {
        showError(err);
      } finally {
        memberBusy.value = false;
      }
    },
  });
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
  voice?: { file: File; durationMs: number; mimeType: string; waveform: number[] } | null;
  replyTo?: ReplyRef | null;
}): Promise<boolean> {
  try {
    await ws.sendChannelMessage(payload.text, payload.files, {
      html: payload.html,
      isRich: payload.isRich,
      replyTo: payload.replyTo,
      voice: payload.voice,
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
    showToast(t('toastCopied'));
  } catch {
    showToast(t('toastCopyFailed'), 'error');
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
  const msg = ws.displayedMessages.value.find((item) => item.message_id === msgId);
  if (msg && !isRecallWindowOpen(msg.created_at)) {
    showToast(RECALL_WINDOW_EXPIRED_MESSAGE, 'error');
    return;
  }
  try {
    await ws.messaging.client.recallMessage(msgId);
  } catch (err) {
    if (isRecallWindowExpiredError(err)) {
      showToast(RECALL_WINDOW_EXPIRED_MESSAGE, 'error');
      return;
    }
    showError(err);
  }
}

function isMongolianModal(mode: ModalKind): boolean {
  return (
    mode === 'createServer' ||
    mode === 'editServer' ||
    mode === 'editNickname' ||
    mode === 'createChannel' ||
    mode === 'editChannel'
  );
}
</script>

<template>
  <div class="mn-shell xamt-shell">
    <!-- Mobile-only slim left vertical rail -->
    <aside class="xamt-mobile-rail">
      <button
        type="button"
        class="xamt-icon-btn xamt-mobile-nav-btn"
        aria-label="Open navigation"
        @click="openDrawer"
      >
        <svg width="18" height="18" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round">
          <line x1="3" y1="6" x2="21" y2="6" />
          <line x1="3" y1="12" x2="21" y2="12" />
          <line x1="3" y1="18" x2="21" y2="18" />
        </svg>
        <span
          v-if="otherChannelsUnreadCount > 0"
          class="xamt-mobile-notif-dot"
          :class="{ 'is-msg': !hasOtherChannelAlert }"
        >
          {{ otherChannelsUnreadCount > 9 ? '9+' : otherChannelsUnreadCount }}
        </span>
      </button>

      <div class="xamt-mobile-channel-title mn-text" @click="openDrawer">
        # {{ ws.activeChannel.value?.name || t('appName') }}
      </div>

      <button
        v-if="ws.activeChannel.value && ws.activeServer.value && (ws.activeServer.value.my_role === 'owner' || ws.activeServer.value.my_role === 'admin')"
        type="button"
        class="xamt-icon-btn"
        :aria-label="t('eventRoutes')"
        :title="t('eventRoutes')"
        @click="openIntegrationsModal"
      >
        <svg width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round">
          <polygon points="13 2 3 14 12 14 11 22 21 10 12 10 13 2" />
        </svg>
      </button>

      <button
        type="button"
        class="xamt-icon-btn"
        :class="{ active: search.drawerOpen.value }"
        :aria-label="t('search')"
        :title="t('search')"
        @click="openSearchDrawer('channel')"
      >
        <svg width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round">
          <circle cx="11" cy="11" r="7" />
          <line x1="20" y1="20" x2="16.65" y2="16.65" />
        </svg>
      </button>

      <button
        type="button"
        class="xamt-icon-btn xamt-mobile-notif-btn"
        :aria-label="t('notifications')"
        :title="t('notifications')"
        @click="openNotificationsDrawer"
      >
        <svg width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round">
          <path d="M18 8A6 6 0 0 0 6 8c0 7-3 9-3 9h18s-3-2-3-9" />
          <path d="M13.73 21a2 2 0 0 1-3.46 0" />
        </svg>
        <span v-if="notif.totalUnread.value > 0" class="xamt-mobile-notif-dot">
          {{ notif.totalUnread.value > 9 ? '9+' : notif.totalUnread.value }}
        </span>
      </button>

      <button
        v-if="ws.activeServer.value"
        type="button"
        class="xamt-icon-btn"
        :class="{ active: showMembers }"
        :aria-label="t('members')"
        :title="t('members')"
        @click="toggleMembers"
      >
        <svg width="17" height="17" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round">
          <path d="M17 21v-2a4 4 0 0 0-4-4H5a4 4 0 0 0-4 4v2" />
          <circle cx="9" cy="7" r="4" />
          <path d="M23 21v-2a4 4 0 0 0-3-3.87" />
          <path d="M16 3.13a4 4 0 0 1 0 7.75" />
        </svg>
      </button>

      <button
        type="button"
        class="xamt-mobile-account-btn"
        :title="`${currentUserLabel} (@${user.username}) · ${connectionStatusLabel}`"
        aria-label="Current user"
        @click="toggleAccountMenu"
      >
        <img v-if="user.avatar_url" :src="user.avatar_url" class="xamt-mobile-account-img" alt="" />
        <span v-else>{{ currentUserInitial }}</span>
        <span class="xamt-mobile-account-dot" :class="ws.messaging.connectionState.value" />
      </button>
    </aside>

    <!-- Mobile backdrops -->
    <div v-if="drawerOpen" class="xamt-drawer-backdrop" @click="drawerOpen = false" />

    <!-- Left navigation panes (inline on desktop, slide-out drawer on mobile) -->
    <div class="xamt-nav-group" :class="{ 'is-open': drawerOpen }">
      <ServerRail
        :servers="ws.servers.value"
        :active-server-id="ws.activeServerId.value"
        :user="user"
        :connection-state="ws.messaging.connectionState.value"
        :notify-by-server="notif.notifyByServer.value"
        :unread-by-server="ws.unreadByServer.value"
        :total-unread="notif.totalUnread.value"
        @select="handleSelectServer"
        @create="openModal('createServer')"
        @join="openModal('joinServer')"
        @logout="handleLogout"
        @open-notifications="openNotificationsDrawer"
      />

      <ChannelRail
        :server="ws.activeServer.value"
        :channels="ws.activeChannels.value"
        :active-channel-id="ws.activeChannelId.value"
        :unread-by-channel="ws.unreadByChannel.value"
        :notify-by-channel="notif.notifyByChannel.value"
        @select="handleSelectChannel"
        @create-channel="openModal('createChannel')"
        @edit-channel="openEditChannelModal"
        @edit-server="openEditServerModal"
        @edit-nickname="openEditNicknameModal"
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
          :title="connectionStatusLabel"
        />

        <div class="xamt-channel-bar__title mn-text" :title="ws.activeChannel.value?.topic || ws.activeChannel.value?.name">
          <span v-if="ws.activeChannel.value" class="xamt-channel-hash">#</span>
          <span>{{ ws.activeChannel.value?.name || t('appName') }}</span>
        </div>

        <div class="xamt-channel-bar__actions">
          <button
            type="button"
            class="xamt-icon-btn"
            :class="{ active: search.drawerOpen.value }"
            :aria-label="t('search')"
            :title="`${t('search')} (Cmd/Ctrl+K)`"
            @click="openSearchDrawer('channel')"
          >
            <svg width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round">
              <circle cx="11" cy="11" r="7" />
              <line x1="20" y1="20" x2="16.65" y2="16.65" />
            </svg>
          </button>

          <button
            v-if="ws.activeChannel.value && ws.activeServer.value && (ws.activeServer.value.my_role === 'owner' || ws.activeServer.value.my_role === 'admin')"
            type="button"
            class="xamt-icon-btn"
            :title="t('editChannel')"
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
            :title="t('eventRoutes')"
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
            :title="t('members')"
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
          :messages="ws.displayedMessages.value"
          :reactions-by-msg="ws.reactionsByMsg"
          :users-by-id="ws.activeUsersById.value"
          :current-user-id="user.user_id"
          :highlighted-message-id="highlightedMessageId"
          :jump-active="Boolean(ws.activeJumpView.value)"
          :jump-has-newer="Boolean(ws.activeJumpView.value?.hasNewer)"
          :load-older="ws.loadActiveOlderMessages"
          :load-newer="ws.loadActiveNewerMessages"
          :resolve-attachment-u-r-l="ws.resolveAttachmentURL"
          @create-server="openModal('createServer')"
          @join-server="openModal('joinServer')"
          @reply="replyTarget = $event"
          @copy="handleCopyMessage"
          @toggle-reaction="handleToggleReaction"
          @retry="ws.messaging.retryMessage"
          @recall="handleRecall"
          @open-lightbox="lightbox = $event"
          @return-to-latest="handleReturnToLatest"
          @jump-to-remote="handleJumpToRemoteMessage"
        />

        <MessageComposer
          ref="composerRef"
          :channel-id="ws.activeChannelId.value"
          :disabled="!ws.activeChannel.value"
          :reply-to="replyTarget"
          :members="ws.activeMembers.value"
          :current-user-id="user.user_id"
          :send-message="handleSend"
          @cancel-reply="replyTarget = null"
          @restore-reply="replyTarget = $event"
        />
      </div>
    </div>
  </div>

  <Teleport to="body">
    <!-- Floating right-edge member drawer (Desktop & Mobile) -->
    <template v-if="showMembers">
      <div class="xamt-member-backdrop" @click="showMembers = false" />
      <MemberPanel
        :members="ws.activeMembers.value"
        :current-user-id="user.user_id"
        :my-role="ws.activeServer.value?.my_role"
        :busy="memberBusy"
        @toggle-admin="handleToggleAdmin"
        @kick="handleKickMember"
        @edit-nickname="openEditNicknameModal"
        @close="showMembers = false"
      />
    </template>

    <template v-if="notif.drawerOpen.value">
      <div class="xamt-member-backdrop" @click="notif.drawerOpen.value = false" />
      <NotificationDrawer
        :mode="notif.drawerMode.value"
        :items="notif.items.value"
        :total-unread="notif.totalUnread.value"
        :loading="notif.loading.value"
        :loading-more="notif.loadingMore.value"
        :has-more="Boolean(notif.nextCursor.value)"
        :prefs-loading="notif.prefsLoading.value"
        :prefs-error="notif.prefsError.value"
        :saving-pref-keys="notif.savingPrefKeys.value"
        :resolve-preference="notif.resolvePreference"
        :push-supported="webPush.supported.value"
        :push-server-enabled="webPush.serverEnabled.value"
        :push-permission="webPush.permission.value"
        :push-subscribed="webPush.subscribed.value"
        :push-busy="webPush.busy.value"
        :push-error="webPush.error.value"
        :is-ios-safari="pwa.isIosSafari.value"
        :is-standalone="pwa.isStandalone.value"
        :can-install-pwa="pwa.canInstall.value"
        @close="notif.drawerOpen.value = false"
        @set-mode="(m) => { notif.setDrawerMode(m); if (m === 'preferences') void webPush.refreshState(); }"
        @open-item="handleOpenNotification"
        @delete-item="notif.deleteItem"
        @mark-all-read="notif.markAllRead"
        @load-more="notif.loadInbox(false)"
        @update-preference="notif.updatePreference"
        @toggle-push="webPush.togglePush"
        @install-app="pwa.installApp"
      />
    </template>

    <template v-if="search.drawerOpen.value">
      <div class="xamt-member-backdrop" @click="search.closeDrawer()" />
      <SearchDrawer
        v-model:query="search.query.value"
        :scope="search.scope.value"
        :hits="search.hits.value"
        :matched-tokens="search.matchedTokens.value"
        :loading="search.loading.value"
        :loading-more="search.loadingMore.value"
        :has-more="Boolean(search.nextCursor.value)"
        :has-searched="search.hasSearched.value"
        :error="search.error.value"
        :resolve-channel-name="search.channelNameFor"
        :resolve-author-name="resolveAuthorName"
        @close="search.closeDrawer()"
        @set-scope="search.setScope"
        @search-now="search.searchNow"
        @clear="search.clearQuery"
        @load-more="search.loadMore"
        @select-hit="handleSelectSearchHit"
      />
    </template>

    <template v-if="accountMenuOpen">
      <div class="xamt-member-backdrop" @click="accountMenuOpen = false" />
      <div class="xamt-account-popover" role="dialog" aria-label="Account menu">
        <!-- Column 1: current user avatar and name -->
        <div class="xamt-account-popover__head">
          <div class="xamt-avatar xamt-account-popover__avatar">
            <img v-if="user.avatar_url" :src="user.avatar_url" class="xamt-mobile-account-img" alt="" />
            <span v-else>{{ currentUserInitial }}</span>
          </div>
          <span
            class="xamt-account-popover__name"
            :class="isMongolianText(currentUserLabel) ? 'mn-text' : 'is-latin'"
          >
            {{ currentUserLabel }}
          </span>
          <span
            v-if="user.username && user.username !== currentUserLabel"
            class="xamt-account-popover__handle"
          >
            @{{ user.username }}
          </span>
        </div>

        <!-- Column 2: connection status -->
        <div class="xamt-account-popover__status">
          <span class="xamt-status-dot" :class="ws.messaging.connectionState.value" />
          <span class="mn-text">{{ connectionStatusLabel }}</span>
        </div>

        <!-- Column 3: log out -->
        <button
          type="button"
          class="xamt-account-popover__logout mn-text"
          @click="accountMenuOpen = false; handleLogout()"
        >
          {{ t('logout') }}
        </button>
      </div>
    </template>
  </Teleport>

  <!-- Modals: right-side full-height vertical-lr sheet -->
  <Teleport to="body">
    <div
      v-if="modalMode"
      class="mn-overlay xamt-modal-backdrop xamt-sheet-backdrop"
      @click.self="modalMode = ''"
    >
      <div
        class="xamt-sheet-panel"
        :class="{ 'is-vertical-form': isMongolianModal(modalMode) }"
        role="dialog"
        aria-modal="true"
      >
        <!-- Leftmost column: vertical title -->
        <header class="xamt-sheet-title-col">
          <h3 class="xamt-sheet-title mn-text">
            {{
              modalMode === 'createServer' ? t('createCommunity') :
              modalMode === 'editServer' ? t('editCommunity') :
              modalMode === 'editNickname' ? t('editNickname') :
              modalMode === 'joinServer' ? t('joinByInvite') :
              modalMode === 'createChannel' ? t('createChannel') :
              modalMode === 'editChannel' ? t('editChannel') :
              t('eventRoutes')
            }}
          </h3>
        </header>

        <!-- Native Traditional Mongolian vertical-lr form -->
        <form
          v-if="isMongolianModal(modalMode)"
          class="xamt-sheet-form"
          @submit.prevent="submitModal"
        >
          <div class="xamt-sheet-fields" data-mn-scroll-x>
            <div class="xamt-vform-col">
              <label class="xamt-vform-label mn-text">{{ t('nameLabel') }}</label>
              <VerticalTextInput
                ref="primaryInputRef"
                v-model="primaryField"
                :disabled="modalBusy"
                :autofocus="true"
                :placeholder="modalMode === 'editNickname' ? (user.display_name || user.username) : t('namePlaceholder')"
                @submit="submitModal"
              />
            </div>

            <div v-if="modalMode !== 'editNickname'" class="xamt-vform-col">
              <label class="xamt-vform-label mn-text">
                {{ modalMode === 'createChannel' || modalMode === 'editChannel' ? t('topicLabel') : t('descLabel') }}
              </label>
              <VerticalTextInput
                ref="secondaryInputRef"
                v-model="secondaryField"
                :disabled="modalBusy"
                :multiline="true"
                :placeholder="t('descPlaceholder')"
              />
            </div>

            <p v-if="modalError" class="xamt-sheet-error" role="alert">
              {{ modalError }}
            </p>
          </div>

          <!-- Rightmost column: stacked vertical action buttons (top -> bottom) -->
          <div class="xamt-sheet-actions">
            <button
              type="submit"
              class="xamt-sheet-btn primary mn-text"
              :disabled="modalBusy || (modalMode !== 'editNickname' && !primaryField.trim())"
              @pointerdown.stop
              @mousedown.prevent
            >
              {{ t('save') }}
            </button>

            <button
              type="button"
              class="xamt-sheet-btn mn-text"
              @click="modalMode = ''"
            >
              {{ t('cancel') }}
            </button>

            <button
              v-if="modalMode === 'editChannel'"
              type="button"
              class="xamt-sheet-btn danger mn-text"
              :disabled="modalBusy"
              @click="handleDeleteChannel"
            >
              {{ t('archiveAction') }}
            </button>
            <button
              v-else-if="modalMode === 'editServer' && ws.activeServer.value?.my_role === 'owner'"
              type="button"
              class="xamt-sheet-btn danger mn-text"
              :disabled="modalBusy"
              @click="handleArchiveServer"
            >
              {{ t('archiveAction') }}
            </button>
          </div>
        </form>

        <!-- Latin ASCII form (Invite code / Event bus subject) in native vertical-lr layout -->
        <form
          v-else
          class="xamt-sheet-form"
          @submit.prevent="submitModal"
        >
          <div class="xamt-sheet-fields" data-mn-scroll-x>
            <div class="xamt-vform-col">
              <label class="xamt-vform-label mn-text">
                {{ modalMode === 'integrations' ? t('eventSubject') : t('inviteCode') }}
              </label>
              <div class="xamt-vfield-wrap">
                <textarea
                  :value="primaryField"
                  class="xamt-vfield-input xamt-vfield-input--ascii"
                  :disabled="modalBusy"
                  :placeholder="modalMode === 'integrations' ? 'mgl.nomio.card.submitted' : 'CODE / https://...'"
                  autocapitalize="off"
                  autocomplete="off"
                  autocorrect="off"
                  spellcheck="false"
                  enterkeyhint="done"
                  required
                  @input="onAsciiInput"
                  @keydown="onAsciiKeydown"
                />
              </div>
            </div>

            <p v-if="modalError" class="xamt-sheet-error" role="alert">
              {{ modalError }}
            </p>

            <div
              v-if="modalMode === 'integrations' && availableSubjects.length > 0"
              class="xamt-vform-col xamt-preset-col"
            >
              <span class="xamt-vform-label mn-text">{{ t('quickPresets') }}</span>
              <div class="xamt-preset-list">
                <button
                  v-for="preset in availableSubjects"
                  :key="preset.subject"
                  type="button"
                  class="xamt-preset-chip"
                  :class="{
                    'is-bound': isSubjectBound(preset.subject),
                    'is-loading': bindingPresetSubject === preset.subject,
                  }"
                  :disabled="modalBusy || isSubjectBound(preset.subject)"
                  :title="`${preset.stream ? `[${preset.stream}] ` : ''}${preset.subject}`"
                  @click="applyPresetSubject(preset.subject)"
                >
                  <span
                    class="xamt-preset-label"
                    :class="isMongolianText(preset.label) ? 'mn-text' : 'xamt-preset-label--latin'"
                  >
                    {{ preset.label }}
                  </span>
                  <span v-if="preset.admin_only" class="xamt-preset-admin-tag mn-text">{{ t('roleAdmin') }}</span>
                  <code class="xamt-preset-subject">{{ preset.subject }}</code>
                  <span class="xamt-preset-state" aria-hidden="true">
                    {{
                      isSubjectBound(preset.subject) ? '✓' :
                      bindingPresetSubject === preset.subject ? '…' : '+'
                    }}
                  </span>
                </button>
              </div>
            </div>

            <div
              v-if="modalMode === 'integrations' && integrations.length"
              class="xamt-vform-col xamt-sheet-integrations-col"
            >
              <span class="xamt-vform-label mn-text">{{ t('boundList') }}</span>
              <ul class="xamt-sheet-integrations">
                <li
                  v-for="item in integrations"
                  :key="item.integration_id"
                  class="xamt-sheet-integration-row"
                >
                  <code class="xamt-integration-code">{{ item.event_subject }}</code>
                  <button
                    type="button"
                    class="xamt-icon-btn danger xamt-integration-remove"
                    :aria-label="t('delete')"
                    @click="removeIntegration(item.integration_id)"
                  >
                    ×
                  </button>
                </li>
              </ul>
            </div>
          </div>

          <div class="xamt-sheet-actions">
            <button
              type="submit"
              class="xamt-sheet-btn primary mn-text"
              :disabled="modalBusy || !primaryField.trim()"
            >
              {{ t('confirm') }}
            </button>
            <button
              type="button"
              class="xamt-sheet-btn mn-text"
              @click="modalMode = ''"
            >
              {{ t('cancel') }}
            </button>
          </div>
        </form>
      </div>
    </div>

    <!-- Native vertical-lr confirmation dialog (replaces window.confirm) -->
    <div
      v-if="confirmDialog"
      class="mn-overlay xamt-confirm-backdrop"
      @click.self="!confirmBusy && (confirmDialog = null)"
    >
      <div class="xamt-confirm-card" role="alertdialog" aria-modal="true">
        <header class="xamt-confirm-head">
          <h4 class="xamt-confirm-title mn-text">{{ confirmDialog.title }}</h4>
        </header>

        <div class="xamt-confirm-body">
          <p class="xamt-confirm-target mn-text">{{ confirmDialog.target }}</p>
        </div>

        <div class="xamt-confirm-actions">
          <button
            type="button"
            class="xamt-sheet-btn mn-text"
            :class="confirmDialog.danger ? 'danger-solid' : 'primary'"
            :disabled="confirmBusy"
            @click="submitConfirm"
          >
            {{ confirmDialog.confirmLabel }}
          </button>
          <button
            type="button"
            class="xamt-sheet-btn mn-text"
            :disabled="confirmBusy"
            @click="confirmDialog = null"
          >
            {{ t('cancel') }}
          </button>
        </div>
      </div>
    </div>
  </Teleport>

  <div v-if="!pwa.isOnline.value" class="mn-overlay xamt-pwa-banner is-offline" role="status">
    <span class="mn-text">{{ t('offlineBanner') }}</span>
  </div>
  <div v-else-if="pwa.needRefresh.value" class="mn-overlay xamt-pwa-banner" role="status">
    <span class="mn-text">{{ t('updateReady') }}</span>
    <button type="button" class="xamt-banner-btn primary mn-text" @click="pwa.applyUpdate">
      {{ t('reload') }}
    </button>
    <button type="button" class="xamt-banner-close" :aria-label="t('close')" @click="pwa.dismissUpdate">×</button>
  </div>

  <!-- Toast -->
  <div
    v-if="toast"
    class="mn-overlay xamt-toast mn-text"
    :class="`is-${toast.kind}`"
    role="status"
    aria-live="polite"
  >
    {{ toast.text }}
  </div>

  <!-- Invite code / share link banner -->
  <div v-if="inviteBanner" class="mn-overlay xamt-invite-banner" role="status">
    <span class="xamt-invite-label mn-text">{{ t('invite') }}</span>
    <strong class="xamt-invite-code">{{ inviteBanner.code }}</strong>
    <button
      type="button"
      class="xamt-banner-btn primary mn-text"
      @click="copyInvite(inviteBanner.url)"
    >
      {{ t('copyLink') }}
    </button>
    <button
      type="button"
      class="xamt-banner-close"
      :aria-label="t('close')"
      @click="inviteBanner = null"
    >
      ×
    </button>
  </div>

  <!-- Gallery Lightbox -->
  <div v-if="lightbox" class="mn-overlay xamt-lightbox" @click.self="lightbox = null">
    <button type="button" class="xamt-lightbox__close" :aria-label="t('close')" @click="lightbox = null">×</button>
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
