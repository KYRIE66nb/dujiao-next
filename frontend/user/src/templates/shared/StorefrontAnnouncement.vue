<template>
  <AnnouncementModal
    v-if="announcement"
    :announcement="announcement"
    :visible="visible"
    @update:visible="visible = $event"
  />
</template>

<script setup lang="ts">
import { onMounted, ref } from 'vue'
import AnnouncementModal from '../../components/AnnouncementModal.vue'
import { useAnnouncement, type HomeAnnouncement } from '../../composables/useAnnouncement'
import { useAppStore } from '../../stores/app'

const appStore = useAppStore()
const { shouldShow } = useAnnouncement()
const announcement = ref<HomeAnnouncement | null>(null)
const visible = ref(false)

onMounted(() => {
  const current = appStore.config?.announcement as HomeAnnouncement | undefined
  if (current && shouldShow(current)) {
    announcement.value = current
    visible.value = true
  }
})
</script>
