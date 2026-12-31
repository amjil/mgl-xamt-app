<script setup lang="ts">
import { onMounted } from 'vue';
import { useAuth } from './composables/useAuth';
import { usePwa } from './composables/usePwa';
import { t } from './i18n/mn';
import WorkspaceView from './components/WorkspaceView.vue';

const auth = useAuth();
usePwa();

onMounted(() => {
  void auth.init();
});
</script>

<template>
  <div v-if="auth.loading.value" class="mn-shell xamt-shell xamt-auth-screen">
    <div class="xamt-loading-card">
      <span class="xamt-spinner" aria-hidden="true" />
      <span class="xamt-loading-label mn-text">{{ t('loading') }}</span>
    </div>
  </div>

  <div v-else-if="!auth.user.value" class="mn-shell xamt-shell xamt-auth-screen">
    <div class="xamt-auth-card">
      <div class="xamt-auth-brand">
        <div class="xamt-hero-badge is-script xamt-auth-badge">ᠬ</div>
        <h1 class="xamt-auth-title mn-text">{{ t('appName') }}</h1>
        <p class="xamt-auth-sub mn-text">{{ t('authSub') }}</p>
      </div>

      <div class="xamt-auth-actions">
        <button type="button" class="xamt-vbtn primary xamt-auth-btn mn-text" @click="auth.login">
          {{ t('login') }}
        </button>
        <span class="xamt-auth-provider">Mgl ID</span>
      </div>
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
