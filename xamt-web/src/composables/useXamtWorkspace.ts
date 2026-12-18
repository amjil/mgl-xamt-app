import { computed, reactive, ref, watch } from 'vue';
import { useMessaging, type Attachment, type UIMessage } from '@mgl-messaging';
import {
  XamtApiClient,
  type ServerMember,
  type UserProfile,
  type XamtChannel,
  type XamtServer,
} from '../api/xamt';
import { uploadChatAttachment } from '../api/storage';

const MESSAGING_BASE = (import.meta.env.VITE_MESSAGING_URL || 'http://127.0.0.1:8080').replace(
  /\/+$/,
  '',
);

interface CachedGrant {
  url: string;
  expiresAtMs: number;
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
  const channelsByServer = reactive<Record<string, XamtChannel[]>>({});
  const membersByServer = reactive<Record<string, ServerMember[]>>({});
  const activeChannelId = ref('');
  const usersById = reactive<Record<string, UserProfile>>({
    [currentUser.user_id]: currentUser,
  });
  const grantCache = new Map<string, CachedGrant>();

  let serverSelectSeq = 0;
  let channelSelectSeq = 0;

  const activeServer = computed(
    () => servers.value.find((s) => s.server_id === activeServerId.value) ?? null,
  );
  const activeChannels = computed(() => channelsByServer[activeServerId.value] ?? []);
  const activeMembers = computed(() => membersByServer[activeServerId.value] ?? []);
  const activeChannel = computed(
    () => activeChannels.value.find((c) => c.channel_id === activeChannelId.value) ?? null,
  );
  const activeMessages = computed<UIMessage[]>(() => {
    const convId = activeChannel.value?.messaging_conversation_id;
    if (!convId) return [];
    return messaging.messagesByConv[convId] ?? [];
  });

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

  watch(
    activeMessages,
    (list) => {
      const ids = list.map((m) => m.sender_id).filter(Boolean);
      void ensureUsersLoaded(ids);
    },
    { immediate: true },
  );

  async function boot(): Promise<void> {
    await messaging.start();
    await loadServers();
  }

  async function loadServers(): Promise<void> {
    servers.value = await api.listServers();
    if (!activeServerId.value && servers.value.length > 0) {
      await selectServer(servers.value[0].server_id);
    }
  }

  async function selectServer(serverId: string): Promise<void> {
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

    // Discard channel switch if the user already clicked another server while loading.
    if (seq !== serverSelectSeq) return;

    if (list.length > 0) {
      await selectChannel(list[0].channel_id);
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
  }

  async function createServer(name: string): Promise<void> {
    const srv = await api.createServer(name);
    servers.value.push(srv);
    await selectServer(srv.server_id);
  }

  async function joinServer(code: string): Promise<void> {
    const { server_id } = await api.joinByInvite(code);
    await loadServers();
    await selectServer(server_id);
  }

  async function createChannel(name: string, topic = ''): Promise<void> {
    if (!activeServerId.value) return;
    const ch = await api.createChannel(activeServerId.value, name, topic);
    const list = channelsByServer[activeServerId.value] ?? [];
    channelsByServer[activeServerId.value] = [...list, ch];
    await selectChannel(ch.channel_id);
  }

  async function sendChannelMessage(
    text: string,
    files: File[] = [],
    rich?: { html?: string; isRich?: boolean },
  ): Promise<void> {
    const convId = activeChannel.value?.messaging_conversation_id;
    if (!convId) return;

    const attachments: Attachment[] = [];
    for (const file of files) {
      attachments.push(await uploadChatAttachment(file, getToken));
    }

    const trimmed = text.trim();
    if (!trimmed && attachments.length === 0) return;

    const content: Record<string, unknown> = trimmed ? { text: trimmed } : {};
    if (rich?.isRich && rich.html) {
      content.format = 'mgl-richtext';
      content.html = rich.html;
    }

    const msgType = attachments.length > 0 && !trimmed ? attachments[0].attachment_type : 'text';
    await messaging.sendOptimistic(convId, msgType, content, { attachments });
  }

  async function loadOlder(): Promise<boolean> {
    const convId = activeChannel.value?.messaging_conversation_id;
    if (!convId) return false;
    return messaging.loadOlderMessages(convId);
  }

  async function resolveAttachmentURL(
    messageId: string,
    attachmentId: string,
    variant?: 'medium' | 'thumbnail',
  ): Promise<string> {
    const key = `${messageId}:${attachmentId}:${variant ?? 'file'}`;
    const cached = grantCache.get(key);
    if (cached && Date.now() < cached.expiresAtMs - 15_000) {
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
    activeChannels,
    activeMembers,
    activeChannelId,
    activeChannel,
    activeMessages,
    usersById,
    boot,
    selectServer,
    selectChannel,
    createServer,
    joinServer,
    createChannel,
    sendChannelMessage,
    loadOlder,
    resolveAttachmentURL,
  };
}
