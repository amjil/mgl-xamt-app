<script setup lang="ts">
defineProps<{
  preview: Record<string, any>
}>()
</script>

<template>
  <div class="xamt-embed-island">
    <div v-if="preview.iframe_src" class="xamt-embed-video">
      <iframe
        :src="preview.iframe_src"
        :title="preview.title || 'Embedded video'"
        allow="accelerometer; autoplay; clipboard-write; encrypted-media; gyroscope; picture-in-picture; fullscreen; web-share"
        allowfullscreen
        referrerpolicy="strict-origin-when-cross-origin"
        loading="lazy"
      />
      <a
        v-if="preview.safe_page_url"
        :href="preview.safe_page_url"
        target="_blank"
        rel="noopener noreferrer"
        class="xamt-embed-video__open"
      >
        Open original
      </a>
    </div>

    <div v-else-if="preview.type === 'audio_book'" class="xamt-embed-audio">
      <img
        v-if="preview.safe_image_url"
        :src="preview.safe_image_url"
        alt=""
        class="xamt-embed-audio__cover"
        loading="lazy"
        referrerpolicy="no-referrer"
      />
      <div class="xamt-embed-audio__body">
        <a
          v-if="preview.title && preview.safe_page_url"
          :href="preview.safe_page_url"
          target="_blank"
          rel="noopener noreferrer"
          class="xamt-embed-audio__title"
        >
          {{ preview.title }}
        </a>
        <p class="xamt-embed-audio__meta">From the audiobook library</p>
        <audio
          v-if="preview.safe_audio_url"
          controls
          preload="none"
          :src="preview.safe_audio_url"
        />
      </div>
    </div>

    <a
      v-else-if="preview.safe_page_url"
      :href="preview.safe_page_url"
      target="_blank"
      rel="noopener noreferrer"
      class="xamt-link-preview"
    >
      <img
        v-if="preview.safe_image_url"
        :src="preview.safe_image_url"
        :alt="preview.title || ''"
        class="xamt-link-preview__img"
        loading="lazy"
        referrerpolicy="no-referrer"
      />
      <div class="xamt-link-preview__body">
        <strong v-if="preview.title" class="xamt-link-preview__title">{{ preview.title }}</strong>
        <p v-if="preview.description" class="xamt-link-preview__desc">{{ preview.description }}</p>
      </div>
    </a>
  </div>
</template>
