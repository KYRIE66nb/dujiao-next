<template>
  <div class="container mx-auto px-4 pb-16 pt-[var(--page-top,6rem)]">
    <div class="flex flex-wrap items-end justify-between gap-x-8 gap-y-4">
      <h1 class="ac-display min-w-0 text-3xl font-bold leading-tight md:text-[42px]">{{ heading }}</h1>
      <div class="relative w-full sm:w-80">
        <Search class="pointer-events-none absolute left-3.5 top-1/2 h-4 w-4 -translate-y-1/2 text-muted-foreground" aria-hidden="true" />
        <input
          v-model="searchQuery"
          type="search"
          class="h-11 w-full rounded-lg border bg-card pl-10 pr-3 text-sm placeholder:text-muted-foreground focus:border-primary focus:outline-none"
          :placeholder="t('products.searchPlaceholder')"
          :aria-label="t('products.searchLabel')"
          @keydown.enter="onSearch"
        />
      </div>
    </div>

    <nav class="mt-6 flex gap-2 max-md:-mx-4 max-md:overflow-x-auto max-md:px-4 max-md:[scrollbar-width:none] md:flex-wrap" :aria-label="t('products.categoryLabel')">
      <button type="button" :class="tabClass(selectedCategory === null)" :aria-pressed="selectedCategory === null" @click="selectCategory(null)">
        {{ t('products.allCategories') }}
      </button>
      <button
        v-for="group in categoryGroups"
        :key="group.id"
        type="button"
        :class="tabClass(activeGroup?.id === group.id)"
        :aria-pressed="activeGroup?.id === group.id"
        @click="selectCategory(group.id)"
      >
        <img v-if="group.icon" :src="getImageUrl(group.icon)" alt="" loading="lazy" class="h-5 w-5 shrink-0 object-cover" />
        {{ getLocalizedText(group.name) }}
      </button>
    </nav>
    <div v-if="activeGroup?.children.length" class="mt-2 flex flex-wrap gap-x-5 gap-y-1">
      <button
        v-for="child in activeGroup.children"
        :key="child.id"
        type="button"
        class="h-9 border-b-2 text-sm font-medium transition-colors focus-visible:outline-2 focus-visible:outline-primary"
        :class="selectedCategory === child.id ? 'border-primary text-foreground' : 'border-transparent text-muted-foreground hover:text-foreground'"
        :aria-pressed="selectedCategory === child.id"
        @click="selectCategory(child.id)"
      >
        {{ getLocalizedText(child.name) }}
      </button>
    </div>

    <div v-if="loading" :class="[gridClass, 'mt-8']" aria-hidden="true">
      <div v-for="i in 10" :key="i" class="ac-cut bg-card">
        <div class="theme-skeleton aspect-[4/3]"></div>
        <div class="space-y-3 p-4">
          <div class="theme-skeleton h-4 w-4/5"></div>
          <div class="theme-skeleton h-7 w-24"></div>
        </div>
      </div>
    </div>

    <template v-else-if="groups.length > 0">
      <section v-for="group in groups" :key="group.categoryId ?? 'uncategorized'" class="mt-8">
        <!-- 已经选了分类时标题就是分类名，不再重复 -->
        <div v-if="!selectedCategory" class="mb-4 flex items-center gap-4">
          <h2 class="ac-display min-w-0 truncate text-xl font-bold">{{ group.categoryName }}</h2>
          <button
            v-if="group.categoryId"
            type="button"
            class="ml-auto inline-flex shrink-0 items-center gap-1 text-sm font-semibold text-primary hover:underline focus-visible:outline-2 focus-visible:outline-primary"
            @click="selectCategory(group.categoryId)"
          >
            {{ t('home.featured.viewAll') }}
            <ChevronRight class="h-4 w-4" aria-hidden="true" />
          </button>
        </div>
        <div :class="gridClass">
          <ArcadeCard v-for="product in group.products" :key="product.id" :product="product" @open="goToProduct" @quick-buy="openQuickBuy" />
        </div>
      </section>
      <PaginationNav :current-page="currentPage" :total-pages="totalPages" :loading="loading" compact :scroll-top="false" @change-page="changePage" />
    </template>

    <EmptyState v-else class="mt-8" size="lg" :icon="isFiltered ? 'search' : 'package'" :title="isFiltered ? t('products.emptyFiltered') : t('products.empty')">
      <template v-if="isFiltered" #action>
        <Button variant="secondary" @click="clearFilters">{{ t('products.clearFilters') }}</Button>
      </template>
    </EmptyState>

    <ProductQuickBuy v-if="quickBuyProduct" :product="quickBuyProduct" :visible="quickBuyVisible" @update:visible="quickBuyVisible = $event" />
  </div>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import { ChevronRight, Search } from 'lucide-vue-next'
import { Button } from '@/components/ui/button'
import EmptyState from '../../../components/EmptyState.vue'
import PaginationNav from '../../../components/PaginationNav.vue'
import ProductQuickBuy from '../../../components/ProductQuickBuy.vue'
import { useFooterConfig } from '../../../composables/useFooterConfig'
import { getImageUrl } from '../../../utils/image'
import { useCatalogPage } from '../../shared/useCatalogPage'
import ArcadeCard from './ArcadeCard.vue'

const props = defineProps<{
  /** 取消分类筛选后回到的路由 */
  homeRouteName: string
}>()

const { t } = useI18n()
const { brandSiteName } = useFooterConfig()
const {
  loading, searchQuery, onSearch, selectedCategory, selectCategory, categoryGroups, activeGroup, selectedName,
  groups, currentPage, totalPages, changePage, isFiltered, clearFilters,
  quickBuyProduct, quickBuyVisible, openQuickBuy, goToProduct, getLocalizedText,
} = useCatalogPage(props.homeRouteName, 24)

const heading = computed(() => selectedName.value || (props.homeRouteName === 'home' ? brandSiteName.value : t('nav.products')))

const gridClass = 'grid grid-cols-2 gap-3 md:grid-cols-3 md:gap-4 lg:grid-cols-4 2xl:grid-cols-5'

const tabClass = (active: boolean) => [
  'ac-cut-sm inline-flex h-10 shrink-0 items-center gap-2 whitespace-nowrap px-5 text-sm font-semibold transition-colors',
  active ? 'bg-primary text-primary-foreground' : 'bg-card text-muted-foreground hover:bg-secondary hover:text-foreground',
]
</script>
