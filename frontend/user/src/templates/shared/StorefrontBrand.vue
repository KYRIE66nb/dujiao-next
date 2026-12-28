<template>
  <router-link to="/" class="flex min-w-0 items-center gap-2.5 focus-visible:outline-2 focus-visible:outline-offset-4 focus-visible:outline-primary" :title="brandSiteName">
    <img v-if="brandLogo" :src="brandLogo" alt="" class="h-8 max-w-[140px] shrink-0 object-contain" />
    <span class="truncate">{{ brandSiteName }}</span>
  </router-link>
</template>

<script setup lang="ts">
import { useFooterConfig } from '../../composables/useFooterConfig'

const { brandLogo, brandSiteName } = useFooterConfig()
</script>
