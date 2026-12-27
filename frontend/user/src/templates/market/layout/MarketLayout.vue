<template>
  <div class="market-scope">
    <header class="fixed inset-x-0 top-0 z-50 border-b bg-card">
      <div class="container mx-auto flex h-16 items-center gap-3 px-4 lg:gap-6">
        <StorefrontBrand class="max-w-[52vw] text-lg font-bold tracking-tight lg:max-w-56" />

        <nav class="flex min-w-0 items-center gap-1 max-lg:hidden">
          <component
            :is="item.type === 'route' ? RouterLink : 'a'"
            v-for="item in primaryNavItems"
            :key="item.key"
            v-bind="item.type === 'route'
              ? { to: item.path, exactActiveClass: '!text-foreground' }
              : { href: item.path, target: item.target, rel: 'noopener noreferrer' }"
            class="whitespace-nowrap rounded-lg px-2.5 py-2 text-sm font-medium text-muted-foreground transition-colors hover:text-foreground focus-visible:outline-2 focus-visible:outline-primary"
          >
            {{ item.label }}
          </component>
        </nav>

        <form class="ml-auto flex h-10 min-w-0 flex-1 max-lg:hidden lg:max-w-lg" role="search" @submit.prevent="search">
          <input
            v-model="keyword"
            type="search"
            class="h-full min-w-0 flex-1 rounded-l-[6px] border border-r-0 bg-background px-3.5 text-sm transition-colors placeholder:text-muted-foreground focus:border-primary focus:outline-none"
            :placeholder="t('products.searchBoxPlaceholder')"
            :aria-label="t('products.searchLabel')"
          />
          <button type="submit" class="inline-flex shrink-0 items-center gap-1.5 rounded-r-[6px] bg-primary px-5 text-sm font-semibold text-primary-foreground transition-colors hover:bg-primary-hover focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-primary">
            <Search class="h-4 w-4" aria-hidden="true" />
            {{ t('products.searchLabel') }}
          </button>
        </form>

        <StorefrontTopbarActions class="max-lg:ml-auto" />
      </div>
    </header>

    <main class="flex-1 pb-14 lg:pb-0">
      <slot />
    </main>

    <Footer />
    <BackToTop />
    <MobileBottomNav />
  </div>
</template>

<script setup lang="ts">
import { ref, watch } from 'vue'
import { RouterLink, useRoute, useRouter } from 'vue-router'
import { useI18n } from 'vue-i18n'
import { Search } from 'lucide-vue-next'
import BackToTop from '../../../components/BackToTop.vue'
import Footer from '../../../components/Footer.vue'
import MobileBottomNav from '../../../components/MobileBottomNav.vue'
import { useNavConfig } from '../../../composables/useNavConfig'
import StorefrontBrand from '../../shared/StorefrontBrand.vue'
import StorefrontTopbarActions from '../../shared/StorefrontTopbarActions.vue'
import { useTemplateTokens } from '../../shared/useTemplateTokens'
import '../../shared/fallback.css'
import '../styles/market.css'

const { t } = useI18n()
const route = useRoute()
const router = useRouter()
const { primaryNavItems, isListMode } = useNavConfig()
useTemplateTokens('market-tokens')

const keyword = ref('')
watch(() => route.query.q, (value) => { keyword.value = typeof value === 'string' ? value : '' }, { immediate: true })

// 已经在商品列表里就原地搜索并保留所选分类，否则跳到商品页
const search = () => {
  const q = keyword.value.trim()
  const query = q ? { q } : {}
  const onList = ['home', 'products', 'category-products'].includes(String(route.name))
  void router.push(onList ? { path: route.path, query } : { path: isListMode.value ? '/' : '/products', query })
}
</script>
