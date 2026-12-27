<template>
  <Card class="overflow-hidden p-0">
    <div class="flex flex-wrap items-center gap-2 border-b px-4 py-3">
      <h2 class="mr-auto text-sm font-bold">{{ t('resellerConsole.theme.preview.title') }}</h2>
      <ResellerSegmented v-model="device" :options="devices" :label="t('resellerConsole.theme.preview.device')" />
      <Button type="button" variant="ghost" size="icon-sm" :aria-label="t('resellerConsole.theme.preview.reload')" @click="reload">
        <RotateCw />
      </Button>
    </div>
    <div ref="stage" class="relative overflow-hidden bg-muted" :style="{ height: `${STAGE_HEIGHT}px` }">
      <!-- 桌面预览按真实宽度渲染再整体缩小，断点和线上一致 -->
      <iframe
        v-if="stageWidth > 0"
        :key="`${base}-${generation}`"
        ref="frame"
        :src="`/?theme_preview=1&base=${base}`"
        :title="t('resellerConsole.theme.preview.title')"
        class="absolute left-1/2 top-0 origin-top border-0 bg-background"
        :style="frameStyle"
      ></iframe>
    </div>
    <p class="border-t px-4 py-2.5 text-xs text-muted-foreground">{{ t('resellerConsole.theme.preview.hint') }}</p>
  </Card>
</template>

<script setup lang="ts">
import { computed, onMounted, onUnmounted, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { Monitor, RotateCw, Smartphone } from 'lucide-vue-next'
import { Button } from '@/components/ui/button'
import { Card } from '@/components/ui/card'
import type { StorefrontThemeData } from '../../../api'
import { THEME_PREVIEW_MESSAGE, THEME_PREVIEW_READY, type ThemePreviewMessage } from '../../../composables/useStorefrontTheme'
import ResellerSegmented from '../ResellerSegmented.vue'

const props = defineProps<{ theme: StorefrontThemeData; base: string; mode: 'light' | 'dark' }>()

const { t } = useI18n()

const STAGE_HEIGHT = 640
const DEVICE_WIDTH = { desktop: 1280, mobile: 390 } as const

const device = ref<keyof typeof DEVICE_WIDTH>('desktop')
const devices = computed(() => [
  { value: 'desktop' as const, label: t('resellerConsole.theme.preview.desktop'), icon: Monitor },
  { value: 'mobile' as const, label: t('resellerConsole.theme.preview.mobile'), icon: Smartphone },
])

const stage = ref<HTMLElement | null>(null)
const frame = ref<HTMLIFrameElement | null>(null)
const stageWidth = ref(0)
const generation = ref(0)
const reload = () => { generation.value++ }

const frameStyle = computed(() => {
  const width = DEVICE_WIDTH[device.value]
  const scale = Math.min(1, stageWidth.value / width)
  return { width: `${width}px`, height: `${STAGE_HEIGHT / scale}px`, transform: `translateX(-50%) scale(${scale})` }
})

const send = () => {
  const message: ThemePreviewMessage = {
    type: THEME_PREVIEW_MESSAGE,
    // 响应式代理不能被 postMessage 复制
    theme: JSON.parse(JSON.stringify(props.theme)),
    mode: props.mode,
  }
  frame.value?.contentWindow?.postMessage(message, window.location.origin)
}

const onMessage = (event: MessageEvent) => {
  if (event.origin !== window.location.origin || event.source !== frame.value?.contentWindow) return
  if (event.data?.type === THEME_PREVIEW_READY) send()
}

let sendTimer: ReturnType<typeof setTimeout> | undefined
watch(() => [props.theme, props.mode], () => {
  clearTimeout(sendTimer)
  sendTimer = setTimeout(send, 120)
})

let observer: ResizeObserver | undefined
onMounted(() => {
  window.addEventListener('message', onMessage)
  observer = new ResizeObserver(([entry]) => { stageWidth.value = entry?.contentRect.width ?? 0 })
  if (stage.value) observer.observe(stage.value)
})
onUnmounted(() => {
  window.removeEventListener('message', onMessage)
  observer?.disconnect()
  clearTimeout(sendTimer)
})
</script>
