import { computed, onScopeDispose, reactive, ref, watch } from 'vue';
import {
  formatVoiceDuration,
  MAX_VOICE_DURATION_MS,
  uploadVoiceAttachment,
  useMessaging,
  type Attachment,
  type UIMessage,
} from '@mgl-messaging';
import {
  XamtApiClient,
  type ChannelIndexItem,
  type ReactionsMap,
  type ReplyRef,
  type ServerMember,
  type UserProfile,
  type XamtChannel,
  type XamtServer,
} from '../api/xamt';
import { uploadChatAttachment } from '../api/storage';

// Follow the page hostname so intranet access (e.g. Windows → macOS) does not
// fall back to 127.0.0.1 when VITE_MESSAGING_URL is missing.
const IS_HTTPS = typeof window !== 'undefined' && window.location.protocol === 'https:';
const DEFAULT_HOST = typeof window !== 'undefined' ? window.location.hostname : '127.0.0.1';
const STORAGE_BASE = (
  import.meta.env.VITE_STORAGE_URL ||
  (IS_HTTPS ? 'https://storage.amjil.net' : `http://${DEFAULT_HOST}:5000`)
).replace(/\/+$/, '');
const MESSAGING_BASE = (
  import.meta.env.VITE_MESSAGING_URL || `http://${DEFAULT_HOST}:4003`
).replace(/\/+$/, '');

interface CachedGrant {
  url: string;
  expiresAtMs: number;
}

function readMapKey(userId: string): string {
  return `xamt_read_cursors:${userId}`;
}

function loadReadCursors(userId: string): Record<string, string> {
  try {
    const raw = localStorage.getItem(readMapKey(userId));
    return raw ? (JSON.parse(raw) as Record<string, string>) : {};
  } catch {
    return {};
  }
}

function lastLocationKey(userId: string): string {
  return `xamt_last_location:${userId}`;
}

function loadLastLocation(userId: string): { serverId: string; channelId: string } {
  try {
    const raw = localStorage.getItem(lastLocationKey(userId));
    if (!raw) return { serverId: '', channelId: '' };
    const parsed = JSON.parse(raw) as { serverId?: string; channelId?: string };
    return {
      serverId: parsed.serverId || '',
      channelId: parsed.channelId || '',
    };
  } catch {
    return { serverId: '', channelId: '' };
  }
}

function saveLastLocation(userId: string, serverId: string, channelId: string): void {
  if (!serverId || !channelId) return;
  try {
    localStorage.setItem(lastLocationKey(userId), JSON.stringify({ serverId, channelId }));
  } catch {
    // Ignore storage quota errors.
  }
}

export function useXamtWorkspace(
  getToken: () => Promise<string>,
  currentUser: UserProfile,
) {
  const api = new XamtApiClient(getToken);
  const messaging = useMessaging({
    baseUrl: MESSAGING_BASE,
    appKey: 'xamt',
    getToken,
    currentUserId: currentUser.user_id,
  });

  const servers = ref<XamtServer[]>([]);
  const activeServerId = ref('');
  const allChannels = ref<ChannelIndexItem[]>([]);
  const channelsByServer = reactive<Record<string, XamtChannel[]>>({});
  const membersByServer = reactive<Record<string, ServerMember[]>>({});
  const activeChannelId = ref('');
  const usersById = reactive<Record<string, UserProfile>>({
    [currentUser.user_id]: currentUser,
  });
  const lastReadByConv = reactive<Record<string, string>>(loadReadCursors(currentUser.user_id));
  const grantCache = new Map<string, CachedGrant>();
  const reactionsByMsg = reactive<Record<string, ReactionsMap>>({});
  const REACTION_TTL_MS = 15_000;
  const fetchedReactionAt = new Map<string, number>();

  interface PendingNotifyEntry {
    serverId: string;
    channelId: string;
    convId: string;
    text: string;
    actorName: string;
    replyTo?: ReplyRef | null;
    queuedAt: number;
  }

  const pendingNotifies = new Map<string, PendingNotifyEntry>();

  function tryDispatchConfirmed(msg: {
    message_id: string;
    client_message_id?: string;
    delivery_status?: string;
  }): void {
    const cid = msg.client_message_id;
    if (!cid || !pendingNotifies.has(cid)) return;
    if (msg.delivery_status && msg.delivery_status !== 'sent') return;
    if (!msg.message_id || msg.message_id.startsWith('local:')) return;

    const entry = pendingNotifies.get(cid)!;
    pendingNotifies.delete(cid);
    dispatchMessageNotifications({
      serverId: entry.serverId,
      channelId: entry.channelId,
      messageId: msg.message_id,
      text: entry.text,
      actorName: entry.actorName,
      replyTo: entry.replyTo,
    });
  }

  function scanConfirmedNotifications(): void {
    if (pendingNotifies.size === 0) return;
    const cutoff = Date.now() - 10 * 60 * 1000;
    for (const [cid, entry] of pendingNotifies.entries()) {
      if (entry.queuedAt < cutoff) {
        pendingNotifies.delete(cid);
        continue;
      }
      const list = messaging.messagesByConv[entry.convId];
      if (!list?.length) continue;
      for (let i = list.length - 1; i >= 0; i--) {
        if (list[i].client_message_id === cid) {
          tryDispatchConfirmed(list[i]);
          break;
        }
      }
    }
  }

  const offNotifyMsgNew = messaging.client.on('messageNew', (msg) => {
    tryDispatchConfirmed(msg);
  });

  watch(
    () => Object.values(messaging.messagesByConv),
    () => {
      scanConfirmedNotifications();
    },
  );

  onScopeDispose(() => {
    offNotifyMsgNew();
    pendingNotifies.clear();
    if (typeof document !== 'undefined') {
      document.removeEventListener('visibilitychange', onVisibilityRefresh);
    }
  });

  let serverSelectSeq = 0;
  let channelSelectSeq = 0;

  const activeServer = computed(
    () => servers.value.find((s) => s.server_id === activeServerId.value) ?? null,
  );
  const activeChannels = computed(() => channelsByServer[activeServerId.value] ?? []);
  const activeMembers = computed(() => membersByServer[activeServerId.value] ?? []);
  const activeUsersById = computed<Record<string, UserProfile>>(() => {
    const out: Record<string, UserProfile> = { ...usersById };
    for (const m of activeMembers.value) {
      const base = out[m.user_id];
      out[m.user_id] = {
        user_id: m.user_id,
        username: m.username || base?.username || '',
        display_name: m.nickname || m.display_name || base?.display_name || m.username || '',
        avatar_url: m.avatar_url || base?.avatar_url || '',
        status: base?.status || 'active',
      };
    }
    return out;
  });
  const activeChannel = computed(
    () => activeChannels.value.find((c) => c.channel_id === activeChannelId.value) ?? null,
  );
  const activeConversationId = computed(
    () => activeChannel.value?.messaging_conversation_id ?? '',
  );
  const activeMessages = computed<UIMessage[]>(() => {
    const convId = activeConversationId.value;
    if (!convId) return [];
    return messaging.messagesByConv[convId] ?? [];
  });
  const activeJumpView = computed(() => {
    const convId = activeConversationId.value;
    return convId ? messaging.jumpViewByConv[convId] : undefined;
  });

  /**
   * Unified message list for the timeline: displays the contiguous jump context
   * when inspecting an old search hit, otherwise renders the live conversation.
   */
  const displayedMessages = computed<UIMessage[]>(() => {
    if (activeJumpView.value) {
      return activeJumpView.value.items;
    }
    const convId = activeConversationId.value;
    return convId ? (messaging.messagesByConv[convId] ?? []) : [];
  });

  const allKnownChannels = computed(() => {
    const byId = new Map<string, { server_id: string; channel_id: string; messaging_conversation_id: string }>();
    for (const ch of allChannels.value) {
      byId.set(ch.channel_id, ch);
    }
    for (const list of Object.values(channelsByServer)) {
      for (const ch of list) {
        byId.set(ch.channel_id, ch);
      }
    }
    return Array.from(byId.values());
  });

  const unreadByChannel = computed<Record<string, number>>(() => {
    const result: Record<string, number> = {};
    for (const ch of allKnownChannels.value) {
      if (ch.channel_id === activeChannelId.value) {
        result[ch.channel_id] = 0;
        continue;
      }
      const msgs = messaging.messagesByConv[ch.messaging_conversation_id];
      if (!msgs || msgs.length === 0) {
        result[ch.channel_id] = 0;
        continue;
      }
      const lastReadId = lastReadByConv[ch.messaging_conversation_id];
      if (!lastReadId) {
        result[ch.channel_id] = msgs.filter((m) => m.sender_id !== currentUser.user_id && !m.deleted_at).length;
        continue;
      }
      const idx = msgs.findIndex((m) => m.message_id === lastReadId);
      if (idx === -1) {
        result[ch.channel_id] = msgs.filter((m) => m.sender_id !== currentUser.user_id && !m.deleted_at).length;
      } else {
        result[ch.channel_id] = msgs
          .slice(idx + 1)
          .filter((m) => m.sender_id !== currentUser.user_id && !m.deleted_at).length;
      }
    }
    return result;
  });

  const unreadByServer = computed<Record<string, number>>(() => {
    const out: Record<string, number> = {};
    const byCh = unreadByChannel.value;
    for (const ch of allKnownChannels.value) {
      const cnt = byCh[ch.channel_id] ?? 0;
      if (cnt > 0) {
        out[ch.server_id] = (out[ch.server_id] ?? 0) + cnt;
      }
    }
    return out;
  });

  function persistReadCursors(): void {
    try {
      localStorage.setItem(readMapKey(currentUser.user_id), JSON.stringify(lastReadByConv));
    } catch {
      // Ignore storage quota errors.
    }
  }

  function markConversationRead(convId: string): void {
    const msgs = messaging.messagesByConv[convId];
    const latest = msgs && msgs.length > 0 ? msgs[msgs.length - 1] : null;
    if (latest && latest.delivery_status === 'sent' && lastReadByConv[convId] !== latest.message_id) {
      lastReadByConv[convId] = latest.message_id;
      persistReadCursors();
    }
  }

  async function ensureUsersLoaded(userIds: string[]): Promise<void> {
    const missing = Array.from(new Set(userIds)).filter((id) => id && !usersById[id]);
    if (missing.length === 0) return;
    try {
      const profiles = await api.batchUsers(missing);
      for (const u of profiles) {
        usersById[u.user_id] = u;
      }
    } catch {
      // Fallback to truncated UUID in UI if profile lookup fails temporarily.
    }
  }

  async function ensureReactionsLoaded(
    channelId: string,
    messageIds: string[],
    force = false,
  ): Promise<void> {
    const now = Date.now();
    const targetIds = Array.from(new Set(messageIds)).filter((id) => {
      if (!id) return false;
      if (force) return true;
      const last = fetchedReactionAt.get(`${channelId}:${id}`) ?? 0;
      return now - last >= REACTION_TTL_MS;
    });
    if (targetIds.length === 0) return;

    const batch = targetIds.slice(-200);
    for (const id of batch) fetchedReactionAt.set(`${channelId}:${id}`, now);
    try {
      const map = await api.batchReactions(channelId, batch);
      for (const id of batch) {
        reactionsByMsg[id] = map[id] ?? {};
      }
    } catch {
      for (const id of batch) fetchedReactionAt.delete(`${channelId}:${id}`);
    }
  }

  function refreshActiveReactions(force = false): void {
    const ch = activeChannel.value;
    if (!ch) return;
    const sentIds = displayedMessages.value
      .filter((m) => m.delivery_status === 'sent' && !m.deleted_at)
      .map((m) => m.message_id);
    if (sentIds.length > 0) {
      void ensureReactionsLoaded(ch.channel_id, sentIds, force);
    }
  }

  const onVisibilityRefresh = () => {
    if (document.visibilityState === 'visible') {
      refreshActiveReactions(true);
    }
  };
  if (typeof document !== 'undefined') {
    document.addEventListener('visibilitychange', onVisibilityRefresh);
  }

  watch(
    () => messaging.connectionState.value,
    (next, prev) => {
      if (next === 'connected' && prev && prev !== 'connected') {
        refreshActiveReactions(true);
      }
    },
  );

  async function toggleReaction(messageId: string, emoji: string): Promise<void> {
    const channelId = activeChannelId.value;
    if (!channelId) return;

    const prev: ReactionsMap = {};
    for (const [k, v] of Object.entries(reactionsByMsg[messageId] ?? {})) {
      prev[k] = [...v];
    }

    // Optimistic toggle for instant Discord-like feedback.
    const next: ReactionsMap = { ...prev };
    const list = new Set(next[emoji] ?? []);
    if (list.has(currentUser.user_id)) {
      list.delete(currentUser.user_id);
    } else {
      list.add(currentUser.user_id);
    }
    if (list.size === 0) delete next[emoji];
    else next[emoji] = Array.from(list);
    reactionsByMsg[messageId] = next;

    try {
      reactionsByMsg[messageId] = await api.toggleReaction(channelId, messageId, emoji);
    } catch (err) {
      reactionsByMsg[messageId] = prev;
      throw err;
    }
  }

  watch(
    activeMessages,
    (list) => {
      const ch = activeChannel.value;
      if (ch && list.length > 0) {
        markConversationRead(ch.messaging_conversation_id);
      }
    },
    { immediate: true },
  );

  watch(
    displayedMessages,
    (list) => {
      const ids = list.map((m) => m.sender_id).filter(Boolean);
      void ensureUsersLoaded(ids);
      const ch = activeChannel.value;
      if (ch && list.length > 0) {
        const sentIds = list
          .filter((m) => m.delivery_status === 'sent' && !m.deleted_at)
          .map((m) => m.message_id);
        void ensureReactionsLoaded(ch.channel_id, sentIds);
      }
    },
    { immediate: true },
  );

  async function refreshChannelIndex(): Promise<void> {
    try {
      allChannels.value = await api.listMyChannels();
    } catch {
      // Fallback to currently loaded channels
    }
  }

  async function jumpToChannel(serverId: string, channelId: string): Promise<void> {
    if (!channelId) return;
    const targetServerId =
      serverId || allChannels.value.find((c) => c.channel_id === channelId)?.server_id || '';
    if (targetServerId && targetServerId !== activeServerId.value) {
      await selectServer(targetServerId);
    }
    await selectChannel(channelId);
  }

  async function jumpToChannelMessage(
    serverId: string,
    channelId: string,
    messageId: string,
  ): Promise<{ enteredJumpMode: boolean }> {
    await jumpToChannel(serverId, channelId);
    const convId = activeConversationId.value;
    if (!convId) return { enteredJumpMode: false };

    // If the message is already present in the live timeline, exit any stale jump view and scroll directly
    const liveList = messaging.messagesByConv[convId] ?? [];
    if (liveList.some((m) => m.message_id === messageId)) {
      messaging.exitJumpMode(convId);
      return { enteredJumpMode: false };
    }

    await messaging.jumpToMessage(convId, messageId, 40);
    return { enteredJumpMode: true };
  }

  async function loadActiveOlderMessages(): Promise<boolean> {
    const convId = activeConversationId.value;
    if (!convId) return false;
    if (messaging.jumpViewByConv[convId]) {
      return messaging.loadJumpOlder(convId, 40);
    }
    return messaging.loadOlderMessages(convId, 50);
  }

  async function loadActiveNewerMessages(): Promise<boolean> {
    const convId = activeConversationId.value;
    if (!convId || !messaging.jumpViewByConv[convId]) return false;
    const hasMoreNewer = await messaging.loadJumpNewer(convId, 40);
    // Once caught up to the latest message, seamlessly return to live mode
    if (!hasMoreNewer) {
      messaging.exitJumpMode(convId);
    }
    return hasMoreNewer;
  }

  function exitActiveJumpMode(): void {
    const convId = activeConversationId.value;
    if (!convId) return;
    messaging.exitJumpMode(convId);
    void messaging.openConversation(convId);
  }

  function dispatchMessageNotifications(params: {
    serverId: string;
    channelId: string;
    messageId: string;
    text: string;
    actorName: string;
    replyTo?: ReplyRef | null;
  }): void {
    const members = membersByServer[params.serverId] ?? activeMembers.value;
    const replyRecipients = new Set<string>();
    const mentionRecipients = new Set<string>();

    if (params.replyTo) {
      const refAny = params.replyTo as unknown as Record<string, string | undefined>;
      const directId = refAny.sender_id || refAny.author_id;
      if (directId && directId !== currentUser.user_id) {
        replyRecipients.add(directId);
      } else if (params.replyTo.author_name) {
        const matched = members.find(
          (m) =>
            m.user_id !== currentUser.user_id &&
            (m.nickname === params.replyTo?.author_name ||
              m.display_name === params.replyTo?.author_name ||
              m.username === params.replyTo?.author_name),
        );
        if (matched) replyRecipients.add(matched.user_id);
      }
    }

    // Parse @username mentions against active server members
    const mentionRegex = /@([\p{L}\p{N}_.-]{2,32})/gu;
    let match: RegExpExecArray | null;
    while ((match = mentionRegex.exec(params.text)) !== null) {
      const token = match[1].toLowerCase();
      const matched = members.find(
        (m) =>
          m.user_id !== currentUser.user_id &&
          (m.username.toLowerCase() === token ||
            (m.display_name || '').toLowerCase() === token ||
            (m.nickname || '').toLowerCase() === token),
      );
      if (matched && !replyRecipients.has(matched.user_id)) {
        mentionRecipients.add(matched.user_id);
      }
    }

    if (replyRecipients.size > 0) {
      void api.notifyChannel(params.channelId, {
        type: 'message.reply',
        recipient_user_ids: Array.from(replyRecipients),
        message_id: params.messageId,
        actor_name: params.actorName,
        excerpt: params.text,
      }).catch(() => {});
    }

    if (mentionRecipients.size > 0) {
      void api.notifyChannel(params.channelId, {
        type: 'message.mention',
        recipient_user_ids: Array.from(mentionRecipients),
        message_id: params.messageId,
        actor_name: params.actorName,
        excerpt: params.text,
      }).catch(() => {});
    }

    const excluded = Array.from(new Set([...replyRecipients, ...mentionRecipients]));
    void api.notifyChannel(params.channelId, {
      type: 'message.new',
      exclude_user_ids: excluded,
      message_id: params.messageId,
      actor_name: params.actorName,
      excerpt: params.text,
    }).catch(() => {});
  }

  watch(
    () => [activeServerId.value, activeChannelId.value] as const,
    ([sid, cid]) => {
      if (sid && cid) saveLastLocation(currentUser.user_id, sid, cid);
    },
  );

  async function boot(initial?: { serverId?: string; channelId?: string }): Promise<void> {
    const saved = loadLastLocation(currentUser.user_id);
    const targetServerId = initial?.serverId || saved.serverId;
    const targetChannelId = initial?.channelId || saved.channelId;

    await Promise.all([
      messaging.start(),
      loadServers(targetServerId, targetChannelId),
      refreshChannelIndex(),
    ]);
  }

  async function loadServers(preferredServerId = '', preferredChannelId = ''): Promise<void> {
    servers.value = await api.listServers();
    if (!activeServerId.value && servers.value.length > 0) {
      const target =
        servers.value.find((s) => s.server_id === preferredServerId) ?? servers.value[0];
      await selectServer(
        target.server_id,
        target.server_id === preferredServerId ? preferredChannelId : '',
      );
    }
  }

  async function selectServer(serverId: string, preferredChannelId = ''): Promise<void> {
    const seq = ++serverSelectSeq;
    activeServerId.value = serverId;

    const [list, members] = await Promise.all([
      api.listChannels(serverId),
      api.listMembers(serverId).catch(() => [] as ServerMember[]),
    ]);
    channelsByServer[serverId] = list;
    membersByServer[serverId] = members;
    for (const m of members) {
      usersById[m.user_id] = {
        user_id: m.user_id,
        username: m.username,
        display_name: m.display_name,
        avatar_url: m.avatar_url,
        status: 'active',
      };
    }

    if (seq !== serverSelectSeq) return;

    if (list.length > 0) {
      const target =
        list.find((c) => c.channel_id === preferredChannelId) ?? list[0];
      await selectChannel(target.channel_id);
    } else {
      activeChannelId.value = '';
    }
  }

  async function selectChannel(channelId: string): Promise<void> {
    const seq = ++channelSelectSeq;
    activeChannelId.value = channelId;
    const ch = activeChannels.value.find((c) => c.channel_id === channelId);
    if (!ch) return;
    await messaging.openConversation(ch.messaging_conversation_id);
    if (seq !== channelSelectSeq) return;
    markConversationRead(ch.messaging_conversation_id);
    refreshActiveReactions(true);
  }

  async function createServer(name: string, description = ''): Promise<void> {
    const srv = await api.createServer(name, description);
    servers.value.push(srv);
    await selectServer(srv.server_id);
    await refreshChannelIndex();
  }

  async function updateServer(serverId: string, name: string, description = ''): Promise<void> {
    const updated = await api.updateServer(serverId, name, description);
    const idx = servers.value.findIndex((s) => s.server_id === serverId);
    if (idx !== -1) {
      servers.value[idx] = { ...servers.value[idx], ...updated };
    }
  }

  async function archiveServer(serverId: string): Promise<void> {
    await api.archiveServer(serverId);
    removeLocalServer(serverId);
    await refreshChannelIndex();
  }

  async function leaveServer(serverId: string): Promise<void> {
    await api.removeMember(serverId, currentUser.user_id);
    removeLocalServer(serverId);
    await refreshChannelIndex();
  }

  function removeLocalServer(serverId: string): void {
    servers.value = servers.value.filter((s) => s.server_id !== serverId);
    delete channelsByServer[serverId];
    delete membersByServer[serverId];
    if (activeServerId.value === serverId) {
      if (servers.value.length > 0) {
        void selectServer(servers.value[0].server_id);
      } else {
        activeServerId.value = '';
        activeChannelId.value = '';
      }
    }
  }

  async function joinServer(code: string): Promise<void> {
    const { server_id } = await api.joinByInvite(code);
    await loadServers();
    await selectServer(server_id);
    await refreshChannelIndex();
  }

  async function updateMemberRole(userId: string, role: 'admin' | 'member'): Promise<void> {
    const sid = activeServerId.value;
    if (!sid) return;
    await api.updateMemberRole(sid, userId, role);
    const list = membersByServer[sid] ?? [];
    membersByServer[sid] = list.map((m) => (m.user_id === userId ? { ...m, role } : m));
  }

  async function updateMyNickname(nickname: string): Promise<string> {
    const sid = activeServerId.value;
    if (!sid) return '';
    const res = await api.updateMyNickname(sid, nickname);
    const list = membersByServer[sid] ?? [];
    membersByServer[sid] = list.map((m) =>
      m.user_id === currentUser.user_id ? { ...m, nickname: res.nickname } : m,
    );
    return res.nickname;
  }

  async function kickMember(userId: string): Promise<void> {
    const sid = activeServerId.value;
    if (!sid) return;
    await api.removeMember(sid, userId);
    membersByServer[sid] = (membersByServer[sid] ?? []).filter((m) => m.user_id !== userId);
  }

  async function createChannel(name: string, topic = ''): Promise<void> {
    if (!activeServerId.value) return;
    const ch = await api.createChannel(activeServerId.value, name, topic);
    const list = channelsByServer[activeServerId.value] ?? [];
    channelsByServer[activeServerId.value] = [...list, ch];
    await selectChannel(ch.channel_id);
    await refreshChannelIndex();
  }

  async function updateChannel(channelId: string, name: string, topic = ''): Promise<void> {
    const updated = await api.updateChannel(channelId, name, topic);
    const sid = updated.server_id;
    const list = channelsByServer[sid] ?? [];
    channelsByServer[sid] = list.map((c) => (c.channel_id === channelId ? updated : c));
  }

  async function archiveChannel(channelId: string): Promise<void> {
    const sid = activeServerId.value;
    if (!sid) return;
    await api.archiveChannel(channelId);
    const nextList = (channelsByServer[sid] ?? []).filter((c) => c.channel_id !== channelId);
    channelsByServer[sid] = nextList;
    if (activeChannelId.value === channelId) {
      if (nextList.length > 0) {
        await selectChannel(nextList[0].channel_id);
      } else {
        activeChannelId.value = '';
      }
    }
    await refreshChannelIndex();
  }

  async function sendChannelMessage(
    text: string,
    files: File[] = [],
    opts?: {
      html?: string;
      isRich?: boolean;
      replyTo?: ReplyRef | null;
      voice?: { file: File; durationMs: number; mimeType: string; waveform: number[] } | null;
    },
  ): Promise<void> {
    const convId = activeChannel.value?.messaging_conversation_id;
    if (!convId) return;

    const attachments: Attachment[] = [];
    if (opts?.voice) {
      const safeDuration = Math.min(MAX_VOICE_DURATION_MS, Math.max(0, Math.round(opts.voice.durationMs)));
      attachments.push(
        (await uploadVoiceAttachment(
          opts.voice.file,
          {
            durationMs: safeDuration,
            mimeType: opts.voice.mimeType,
            waveform: opts.voice.waveform,
          },
          {
            storageBase: import.meta.env.DEV ? '/storage' : STORAGE_BASE,
            appName: 'xamt',
            getToken,
          },
        )) as Attachment,
      );
    }
    for (const file of files) {
      attachments.push(await uploadChatAttachment(file, getToken));
    }

    const trimmed = text.trim();
    if (!trimmed && attachments.length === 0) return;

    const content: Record<string, unknown> = trimmed ? { text: trimmed } : {};
    if (opts?.isRich && opts.html) {
      content.format = 'mgl-richtext';
      content.html = opts.html;
    }
    if (opts?.voice) {
      content.voice = {
        duration_ms: Math.min(MAX_VOICE_DURATION_MS, Math.max(0, Math.round(opts.voice.durationMs))),
        mime_type: opts.voice.mimeType,
        waveform: opts.voice.waveform,
      };
    }
    if (opts?.replyTo) {
      content.reply_to = opts.replyTo;
    }

    const msgType = attachments.length > 0 && !trimmed ? attachments[0].attachment_type : 'text';
    const targetServerId = activeServerId.value;
    const targetChannelId = activeChannelId.value;
    const excerpt =
      trimmed ||
      (opts?.voice
        ? `🎤 ${formatVoiceDuration(opts.voice.durationMs)}`
        : attachments.length > 0
          ? '📎'
          : '');
    const clientMsgId = await messaging.sendOptimistic(convId, msgType, content, { attachments });
    if (targetChannelId && excerpt) {
      pendingNotifies.set(clientMsgId, {
        serverId: targetServerId,
        channelId: targetChannelId,
        convId,
        text: excerpt,
        actorName: currentUser.display_name || currentUser.username,
        replyTo: opts?.replyTo,
        queuedAt: Date.now(),
      });
      scanConfirmedNotifications();
    }
    if (messaging.jumpViewByConv[convId]) {
      exitActiveJumpMode();
    }
  }

  async function loadOlder(): Promise<boolean> {
    return loadActiveOlderMessages();
  }

  async function resolveAttachmentURL(
    messageId: string,
    attachmentId: string,
    variant?: 'medium' | 'thumbnail',
    forceRefresh = false,
  ): Promise<string> {
    const key = `${messageId}:${attachmentId}:${variant ?? 'file'}`;
    const cached = grantCache.get(key);
    if (!forceRefresh && cached && Date.now() < cached.expiresAtMs - 15_000) {
      return cached.url;
    }

    const grant = await messaging.client.getAttachmentGrant(messageId, attachmentId, variant);
    grantCache.set(key, {
      url: grant.url,
      expiresAtMs: Date.parse(grant.expires_at),
    });
    return grant.url;
  }

  return {
    api,
    messaging,
    servers,
    activeServerId,
    activeServer,
    allChannels,
    activeChannels,
    activeMembers,
    activeUsersById,
    activeChannelId,
    activeChannel,
    activeConversationId,
    activeMessages,
    activeJumpView,
    displayedMessages,
    searchMessages: messaging.client.searchMessages.bind(messaging.client),
    unreadByChannel,
    unreadByServer,
    usersById,
    ensureUsersLoaded,
    reactionsByMsg,
    toggleReaction,
    boot,
    refreshChannelIndex,
    jumpToChannel,
    jumpToChannelMessage,
    loadActiveOlderMessages,
    loadActiveNewerMessages,
    exitActiveJumpMode,
    dispatchMessageNotifications,
    selectServer,
    selectChannel,
    createServer,
    updateServer,
    archiveServer,
    leaveServer,
    joinServer,
    updateMemberRole,
    updateMyNickname,
    kickMember,
    createChannel,
    updateChannel,
    archiveChannel,
    sendChannelMessage,
    loadOlder,
    resolveAttachmentURL,
  };
}
