import { computed, onMounted, onUnmounted, ref } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { useI18n } from 'vue-i18n'
import { useLocalized } from '../../composables/useProduct'
import { useProductList } from '../../composables/useProductList'
import { useProductListGroups } from '../../composables/useProductListGroups'
import { usePageSeo } from '../../composables/usePageSeo'

/** market / arcade 商品页共用的状态：商品列表、分类、快速购买和页面标题。两套模板只负责各自的版式。 */
export function useCatalogPage(homeRouteName: string, pageSize: number) {
  const route = useRoute()
  const router = useRouter()
  const { t } = useI18n()
  const { getLocalizedText } = useLocalized()

  const list = useProductList({ pageSize, homeRouteName })
  const groups = useProductListGroups(list.products, list.categoryMap)

  // 选中的是子分类时，高亮它所属的一级分类
  const activeGroup = computed(() => {
    const id = list.selectedCategory.value
    if (!id) return undefined
    return list.categoryGroups.value.find((group) => group.id === id || group.children.some((child) => child.id === id))
  })

  const selectedName = computed(() => {
    const category = list.selectedCategory.value ? list.categoryMap.value.get(list.selectedCategory.value) : undefined
    return category ? getLocalizedText(category.name) : ''
  })

  const isFiltered = computed(() => Boolean(list.searchQuery.value || list.selectedCategory.value))
  const clearFilters = () => {
    list.clearSearch()
    list.selectCategory(null)
  }

  const quickBuyProduct = ref<any>(null)
  const quickBuyVisible = ref(false)
  const openQuickBuy = (product: any) => {
    quickBuyProduct.value = product
    quickBuyVisible.value = true
  }

  const goToProduct = (slug: string) => {
    void router.push(`/products/${slug}`)
  }

  usePageSeo({
    canonicalPath: () => route.path,
    title: () => {
      if (route.name === 'category-products') return selectedName.value || t('nav.products')
      if (route.name === 'products') return t('nav.products')
      return undefined
    },
  })

  onMounted(list.initialize)
  onUnmounted(list.cleanup)

  return {
    ...list,
    groups,
    activeGroup,
    selectedName,
    isFiltered,
    clearFilters,
    quickBuyProduct,
    quickBuyVisible,
    openQuickBuy,
    goToProduct,
    getLocalizedText,
  }
}
