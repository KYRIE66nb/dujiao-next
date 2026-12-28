<template>
  <div class="min-h-screen">
    <ArcadeCatalog home-route-name="home" />
    <StorefrontAnnouncement />
  </div>
</template>

<script setup lang="ts">
import StorefrontAnnouncement from '../shared/StorefrontAnnouncement.vue'
import ArcadeCatalog from './components/ArcadeCatalog.vue'
</script>
