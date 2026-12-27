<template>
  <div class="min-h-screen">
    <MarketCatalog home-route-name="home" />
    <StorefrontAnnouncement />
  </div>
</template>

<script setup lang="ts">
import StorefrontAnnouncement from '../shared/StorefrontAnnouncement.vue'
import MarketCatalog from './components/MarketCatalog.vue'
</script>
