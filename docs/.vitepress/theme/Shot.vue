<script setup lang="ts">
import { withBase } from 'vitepress'

// One screenshot per colour scheme; the site's own light/dark switch decides which one shows.
defineProps<{ name: string; alt: string }>()
</script>

<template>
  <span class="shot">
    <img class="shot-light" :src="withBase(`/screenshots/${name}-light.png`)" :alt="alt" loading="lazy" />
    <img class="shot-dark" :src="withBase(`/screenshots/${name}-dark.png`)" :alt="alt" loading="lazy" />
  </span>
</template>

<style>
.shot { display: block; margin: 16px 0; }
.shot img { display: block; width: 100%; border-radius: 8px; border: 1px solid var(--vp-c-divider); }
.shot-dark { display: none !important; }
.dark .shot-dark { display: block !important; }
.dark .shot-light { display: none !important; }
</style>
