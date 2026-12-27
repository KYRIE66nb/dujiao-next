<template>
  <section class="storefront-block" @click="onClick" v-html="content"></section>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import { useRouter } from 'vue-router'
import { processHtmlForDisplay } from '../utils/content'
import { withUploadBase } from '../utils/storefrontTheme'

const props = defineProps<{ html: string }>()

const router = useRouter()

// 服务端入库前已按白名单过滤；预览里是未保存的内容，这里再过滤一次
const content = computed(() =>
  withUploadBase(processHtmlForDisplay(props.html), import.meta.env.VITE_API_BASE_URL || ''),
)

/** 站内链接走路由，不整页刷新；新窗口、下载和外部链接交给浏览器。 */
const onClick = (event: MouseEvent) => {
  if (event.defaultPrevented || event.button !== 0 || event.metaKey || event.ctrlKey || event.shiftKey || event.altKey) return
  const link = (event.target as Element | null)?.closest('a')
  if (!link || link.target === '_blank') return
  const href = link.getAttribute('href') ?? ''
  if (!href.startsWith('/') || href.startsWith('//') || href.startsWith('/uploads/')) return
  event.preventDefault()
  void router.push(href)
}
</script>
