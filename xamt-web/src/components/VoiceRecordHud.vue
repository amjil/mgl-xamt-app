<script setup lang="ts">
import { computed } from 'vue';
import { formatVoiceDuration, type VoiceGestureMode } from '@mgl-messaging';
import { t } from '../i18n/mn';

const props = defineProps<{
  mode: VoiceGestureMode;
  elapsedMs: number;
  maxDurationMs: number;
  remainingSec: number;
  isNearLimit: boolean;
  bars: number[];
  previewPlaying: boolean;
  cancelProgress: number;
  lockProgress: number;
  sending: boolean;
  hint: string;
}>();

const emit = defineEmits<{
  cancel: [];
  stopToPreview: [];
  togglePreview: [];
  send: [];
}>();

const isInteractive = computed(() => props.mode === 'locked' || props.mode === 'preview');
const isRecording = computed(
  () => props.mode === 'holding' || props.mode === 'cancelling' || props.mode === 'locked',
);

const statusText = computed(() => {
  if (props.mode === 'cancelling') return t('voiceReleaseCancel');
  if (props.mode === 'preview') return t('voicePreviewSend');
  return t('voiceRecording');
});
</script>

<template>
  <Teleport to="body">
    <div v-if="hint && mode === 'idle'" class="mgl-voice-hint-toast mn-text" role="status">
      {{ hint }}
    </div>

    <div
      v-if="mode !== 'idle'"
      class="mgl-voice-hud-backdrop"
      :class="{ 'is-interactive': isInteractive }"
    >
      <div
        class="mgl-voice-hud-card"
        :class="{
          'is-cancelling': mode === 'cancelling',
          'is-warning': isNearLimit && mode !== 'cancelling',
        }"
        role="dialog"
        aria-label="Voice recording"
      >
        <!-- Column 1: Recording indicator, timer & Mongolian status -->
        <div class="mgl-voice-hud-status-col">
          <span v-if="isRecording" class="mgl-voice-rec-dot" aria-hidden="true" />
          <span class="mgl-voice-hud-timer">
            {{ formatVoiceDuration(elapsedMs) }}
            <small>/ {{ formatVoiceDuration(maxDurationMs) }}</small>
          </span>
          <span v-if="isNearLimit && isRecording" class="mgl-voice-hud-countdown">
            -{{ remainingSec }}s
          </span>
          <span class="mgl-voice-hud-label mn-text">{{ statusText }}</span>
        </div>

        <!-- Column 2: Sleek vertical waveform -->
        <div class="mgl-voice-hud-wave" aria-hidden="true">
          <span
            v-for="(amp, idx) in bars"
            :key="idx"
            class="mgl-voice-hud-bar"
            :class="{ 'is-live': isRecording || previewPlaying }"
            :style="{ width: `${Math.round(22 + amp * 78)}%` }"
          />
        </div>

        <!-- Column 3A: Holding gesture guides (slide left cancel / slide up lock) -->
        <div v-if="mode === 'holding' || mode === 'cancelling'" class="mgl-voice-hud-guides">
          <div
            class="mgl-voice-guide-pill"
            :class="{ 'is-cancel-hot': mode === 'cancelling' || cancelProgress > 0.75 }"
          >
            <span class="mgl-voice-guide-ico" aria-hidden="true">
              <svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.2" stroke-linecap="round" stroke-linejoin="round">
                <line x1="19" y1="12" x2="5" y2="12" />
                <polyline points="11 18 5 12 11 6" />
              </svg>
            </span>
            <span class="mn-text">
              {{ mode === 'cancelling' ? t('voiceReleaseCancel') : t('cancel') }}
            </span>
          </div>

          <div
            class="mgl-voice-guide-pill"
            :class="{ 'is-lock-hot': lockProgress > 0.65 }"
          >
            <span class="mgl-voice-guide-ico" aria-hidden="true">
              <svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.2" stroke-linecap="round" stroke-linejoin="round">
                <line x1="12" y1="19" x2="12" y2="5" />
                <polyline points="6 11 12 5 18 11" />
              </svg>
            </span>
            <span class="mn-text">{{ t('voiceLock') }}</span>
          </div>
        </div>

        <!-- Column 3B: Hands-free Locked / Preview vertical action buttons -->
        <div v-else class="mgl-voice-hud-actions">
          <button
            type="button"
            class="mgl-voice-hud-btn is-danger"
            :disabled="sending"
            @click="emit('cancel')"
          >
            <span class="mgl-voice-guide-ico" aria-hidden="true">
              <svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.2" stroke-linecap="round">
                <line x1="18" y1="6" x2="6" y2="18" />
                <line x1="6" y1="6" x2="18" y2="18" />
              </svg>
            </span>
            <span class="mn-text">{{ t('cancel') }}</span>
          </button>

          <button
            v-if="mode === 'locked'"
            type="button"
            class="mgl-voice-hud-btn"
            :disabled="sending"
            @click="emit('stopToPreview')"
          >
            <span class="mgl-voice-guide-ico" aria-hidden="true">
              <svg width="12" height="12" viewBox="0 0 24 24" fill="currentColor">
                <rect x="5" y="5" width="14" height="14" rx="2.5" />
              </svg>
            </span>
            <span class="mn-text">{{ t('voiceListen') }}</span>
          </button>

          <button
            v-else
            type="button"
            class="mgl-voice-hud-btn"
            :disabled="sending"
            @click="emit('togglePreview')"
          >
            <span class="mgl-voice-guide-ico" aria-hidden="true">
              <svg v-if="previewPlaying" width="13" height="13" viewBox="0 0 24 24" fill="currentColor">
                <rect x="6" y="4" width="4" height="16" rx="1" />
                <rect x="14" y="4" width="4" height="16" rx="1" />
              </svg>
              <svg v-else width="13" height="13" viewBox="0 0 24 24" fill="currentColor">
                <polygon points="6 4 20 12 6 20 6 4" />
              </svg>
            </span>
            <span class="mn-text">{{ previewPlaying ? t('voicePause') : t('voiceListen') }}</span>
          </button>

          <button
            type="button"
            class="mgl-voice-hud-btn is-primary"
            :disabled="sending"
            @click="emit('send')"
          >
            <span class="mgl-voice-guide-ico" aria-hidden="true">
              <svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.1" stroke-linecap="round" stroke-linejoin="round">
                <line x1="22" y1="2" x2="11" y2="13" />
                <polygon points="22 2 15 22 11 13 2 9 22 2" />
              </svg>
            </span>
            <span class="mn-text">{{ sending ? '…' : t('sendTip') }}</span>
          </button>
        </div>
      </div>
    </div>
  </Teleport>
</template>
