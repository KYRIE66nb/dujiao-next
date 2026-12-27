<template>
  <div class="container mx-auto px-4 pb-14 pt-[var(--page-top,5.5rem)] lg:flex lg:items-start lg:gap-5">
    <h1 class="sr-only">{{ selectedName || t('nav.products') }}</h1>

    <aside class="lg:sticky lg:top-20 lg:w-56 lg:shrink-0">
      <!-- 顶栏搜索框只在大屏显示 -->
      <div class="relative mb-3 lg:hidden">
        <Search class="pointer-events-none absolute left-3 top-1/2 h-4 w-4 -translate-y-1/2 text-muted-foreground" aria-hidden="true" />
        <input
          v-model="searchQuery"
          type="search"
          class="h-11 w-full rounded-lg border bg-card pl-9 pr-3 text-sm placeholder:text-muted-foreground focus:border-primary focus:outline-none"
          :placeholder="t('products.searchBoxPlaceholder')"
          :aria-label="t('products.searchLabel')"
          @keydown.enter="onSearch"
        />
      </div>

      <nav
        class="flex gap-2 max-lg:-mx-4 max-lg:overflow-x-auto max-lg:px-4 max-lg:pb-3 max-lg:[scrollbar-width:none] lg:max-h-[calc(100vh-6.5rem)] lg:flex-col lg:gap-0 lg:overflow-y-auto lg:rounded-xl lg:border lg:bg-card lg:py-2"
        :aria-label="t('products.categoryLabel')"
      >
        <button type="button" :class="categoryClass(selectedCategory === null)" :aria-pressed="selectedCategory === null" @click="selectCategory(null)">
          {{ t('products.allCategories') }}
        </button>
        <template v-for="group in categoryGroups" :key="group.id">
          <button type="button" :class="categoryClass(activeGroup?.id === group.id)" :aria-pressed="activeGroup?.id === group.id" @click="selectCategory(group.id)">
            <img v-if="group.icon" :src="getImageUrl(group.icon)" alt="" loading="lazy" class="h-5 w-5 shrink-0 rounded-[4px] object-cover" />
            <span class="truncate">{{ getLocalizedText(group.name) }}</span>
          </button>
          <div v-if="activeGroup?.id === group.id && group.children.length" class="contents lg:block lg:pb-1">
            <button
              v-for="child in group.children"
              :key="child.id"
              type="button"
              :class="[categoryClass(selectedCategory === child.id), 'lg:h-8 lg:pl-7 lg:text-[13px]']"
              :aria-pressed="selectedCategory === child.id"
              @click="selectCategory(child.id)"
            >
              <span class="truncate">{{ getLocalizedText(child.name) }}</span>
            </button>
          </div>
        </template>
      </nav>
    </aside>

    <div class="min-w-0 flex-1">
      <div v-if="loading" class="grid gap-px overflow-hidden rounded-xl border bg-border xl:grid-cols-2" aria-hidden="true">
        <div v-for="i in 12" :key="i" class="flex items-center gap-3 bg-card px-3 py-2.5">
          <div class="theme-skeleton h-12 w-12 shrink-0"></div>
          <div class="theme-skeleton h-4 w-1/2"></div>
          <div class="theme-skeleton ml-auto h-5 w-16"></div>
        </div>
      </div>

      <template v-else-if="groups.length > 0">
        <section v-for="group in groups" :key="group.categoryId ?? 'uncategorized'" class="mb-5">
          <div class="mb-2 flex items-baseline gap-2">
            <h2 class="min-w-0 truncate text-lg font-bold">{{ group.categoryName }}</h2>
            <button
              v-if="group.categoryId && selectedCategory !== group.categoryId"
              type="button"
              class="ml-auto inline-flex shrink-0 items-center gap-0.5 text-sm font-medium text-muted-foreground transition-colors hover:text-primary focus-visible:outline-2 focus-visible:outline-primary"
              @click="selectCategory(group.categoryId)"
            >
              {{ t('home.featured.viewAll') }}
              <ChevronRight class="h-4 w-4" aria-hidden="true" />
            </button>
          </div>
          <!-- 网格间隙透出底色当分隔线；最后一行缺一格时由最后一个商品占满 -->
          <div class="market-rows grid gap-px overflow-hidden rounded-xl border bg-border xl:grid-cols-2">
            <MarketRow v-for="product in group.products" :key="product.id" :product="product" @open="goToProduct" @quick-buy="openQuickBuy" />
          </div>
        </section>
        <PaginationNav :current-page="currentPage" :total-pages="totalPages" :loading="loading" compact :scroll-top="false" @change-page="changePage" />
      </template>

      <EmptyState v-else size="lg" :icon="isFiltered ? 'search' : 'package'" :title="isFiltered ? t('products.emptyFiltered') : t('products.empty')">
        <template v-if="isFiltered" #action>
          <Button variant="secondary" @click="clearFilters">{{ t('products.clearFilters') }}</Button>
        </template>
      </EmptyState>
    </div>

    <ProductQuickBuy v-if="quickBuyProduct" :product="quickBuyProduct" :visible="quickBuyVisible" @update:visible="quickBuyVisible = $event" />
  </div>
</template>

<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import { ChevronRight, Search } from 'lucide-vue-next'
import { Button } from '@/components/ui/button'
import EmptyState from '../../../components/EmptyState.vue'
import PaginationNav from '../../../components/PaginationNav.vue'
import ProductQuickBuy from '../../../components/ProductQuickBuy.vue'
import { getImageUrl } from '../../../utils/image'
import { useCatalogPage } from '../../shared/useCatalogPage'
import MarketRow from './MarketRow.vue'

const props = defineProps<{
  /** 取消分类筛选后回到的路由 */
  homeRouteName: string
}>()

const { t } = useI18n()
const {
  loading, searchQuery, onSearch, selectedCategory, selectCategory, categoryGroups, activeGroup, selectedName,
  groups, currentPage, totalPages, changePage, isFiltered, clearFilters,
  quickBuyProduct, quickBuyVisible, openQuickBuy, goToProduct, getLocalizedText,
} = useCatalogPage(props.homeRouteName, 40)

const categoryClass = (active: boolean) => [
  'flex h-9 shrink-0 items-center gap-2 whitespace-nowrap text-left text-sm transition-colors focus-visible:outline-2 focus-visible:-outline-offset-2 focus-visible:outline-primary',
  'max-lg:rounded-lg max-lg:border max-lg:px-3 lg:w-full lg:px-4',
  active
    ? 'bg-primary/10 font-semibold text-primary max-lg:border-primary'
    : 'text-foreground hover:bg-secondary max-lg:bg-card',
]
</script>

<style scoped>
@media (min-width: 1280px) {
  .market-rows > :last-child:nth-child(odd) {
    grid-column: 1 / -1;
  }
}
</style>
