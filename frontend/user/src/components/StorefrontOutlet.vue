<template>
  <div class="contents" :style="showHomeTop ? { '--page-top': '1.5rem' } : undefined">
    <StorefrontBlock v-if="showHomeTop" :html="blocks!.home_top" :class="fixedHeader && 'pt-22'" />
    <ErrorBoundary>
      <RouterView v-slot="{ Component }">
        <Transition name="page-fade" mode="out-in">
          <component :is="Component" />
        </Transition>
      </RouterView>
    </ErrorBoundary>
    <StorefrontBlock v-if="isHome && blocks?.home_bottom" :html="blocks.home_bottom" />
    <StorefrontBlock v-if="blocks?.footer" :html="blocks.footer" />
  </div>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import { useRoute } from 'vue-router'
import ErrorBoundary from './ErrorBoundary.vue'
import StorefrontBlock from './StorefrontBlock.vue'
import { useStorefrontTheme } from '../composables/useStorefrontTheme'

defineProps<{
  /** 顶栏是 fixed 的模板：首页顶部区块要让出顶栏高度，首页自己的顶部留白相应收窄 */
  fixedHeader?: boolean
}>()

const route = useRoute()
const { blocks } = useStorefrontTheme()

const isHome = computed(() => route.name === 'home')
const showHomeTop = computed(() => isHome.value && !!blocks.value?.home_top)
</script>
