<script setup lang="ts">
import { onMounted } from 'vue';
import { useAuth } from './composables/useAuth';
import WorkspaceView from './components/WorkspaceView.vue';

const auth = useAuth();

onMounted(() => {
  void auth.init();
});
</script>

<template>
  <div
    v-if="auth.loading.value"
    class="mn-shell xamt-shell"
    style="align-items: center; justify-content: center; background: var(--xamt-sidebar-bg);"
  >
    <span class="mn-latin" style="color: var(--mn-muted); font-size: 14px;">Loading…</span>
  </div>

  <div
    v-else-if="!auth.user.value"
    class="mn-shell xamt-shell"
    style="align-items: center; justify-content: center; background: radial-gradient(820px 520px at 15% 0%, #dbeafe, transparent 60%), var(--xamt-sidebar-bg);"
  >
    <div class="xamt-modal" style="text-align: center; display: flex; flex-direction: column; gap: 1.25rem; align-items: center; padding: 2rem;">
      <div class="xamt-hero-badge" style="width: 3.5rem; height: 3.5rem; font-size: 26px;">
        <span class="mn-text">ᠬ</span>
      </div>
      <h1 class="mn-h1 mn-text" style="height: 5.5rem; margin: 0;">ᠬᠠᠮᠲᠤ</h1>
      <button
        type="button"
        class="xamt-icon-btn primary"
        style="height: 2.5rem; padding: 0 1.4rem; font-size: 14px;"
        @click="auth.login"
      >
        Sign in with Mgl ID
      </button>
    </div>
  </div>

  <WorkspaceView
    v-else
    :key="auth.user.value.user_id"
    :user="auth.user.value"
    :get-access-token="auth.getAccessToken"
    @logout="auth.logout"
  />
</template>
