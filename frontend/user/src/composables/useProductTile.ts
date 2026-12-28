import { computed, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { getFirstImageUrl, getImageUrl, placeholderHue } from '../utils/image'
import { useLocalized, useProductLabels } from './useProduct'

/** 商品卡片 / 列表行共用的展示数据：标题、价格、优惠标记、库存和封面回退。 */
export function useProductTile(getProduct: () => any) {
  const { t } = useI18n()
  const { getLocalizedText, siteCurrency, formatPrice } = useLocalized()
  const {
    getFulfillmentTypeLabel,
    getStockStatusLabel,
    isSoldOut,
    hasPromotionPrice,
    getPromotionPriceAmount,
    hasPromotionRules,
    hasWholesalePrices,
    getCardExclusivePrice,
  } = useProductLabels()

  const exclusivePrice = computed(() => getCardExclusivePrice(getProduct()))
  const title = computed(() => getLocalizedText(getProduct().title))
  const description = computed(() => getLocalizedText(getProduct().description))
  const soldOut = computed(() => isSoldOut(getProduct()))

  const price = computed(() => {
    const p = getProduct()
    if (exclusivePrice.value !== null) {
      return { amount: exclusivePrice.value, discounted: true, class: 'text-amber-600 dark:text-amber-300', aria: undefined }
    }
    if (hasPromotionPrice(p)) {
      const amount = getPromotionPriceAmount(p)
      return { amount, discounted: true, class: 'theme-price-promotion', aria: t('products.promotionPriceAria', { price: formatPrice(amount, siteCurrency.value) }) }
    }
    return { amount: p.price_amount, discounted: false, class: soldOut.value ? 'text-muted-foreground' : '', aria: t('products.priceAria', { price: formatPrice(p.price_amount, siteCurrency.value) }) }
  })

  // 封面左上角只放一个最重要的优惠标记
  const deal = computed(() => {
    const p = getProduct()
    if (exclusivePrice.value !== null) return { label: t('products.memberPriceTag'), class: 'bg-amber-400 text-black' }
    if (hasPromotionPrice(p)) return { label: t('products.promotionTag'), class: 'bg-danger text-white' }
    if (hasWholesalePrices(p)) return { label: t('products.wholesaleTag'), class: 'bg-success text-white dark:bg-emerald-950 dark:text-emerald-200' }
    if (hasPromotionRules(p)) return { label: t('products.promotionBadge'), class: 'bg-warm text-white dark:bg-amber-900 dark:text-amber-200' }
    return null
  })

  const flag = computed(() => soldOut.value
    ? { label: t('products.stockStatus.outOfStock'), class: 'bg-foreground text-background' }
    : deal.value)

  // 无图时用标题首字，托盘和字的色相由商品 id 派生
  const monogram = computed(() => Array.from(title.value.trim())[0] ?? '')
  const hue = computed(() => placeholderHue(getProduct()?.id))

  const imageErrored = ref(false)
  const attemptIdx = ref(0)

  const imageCandidates = computed<string[]>(() => {
    const arr: string[] = []
    const primary = getFirstImageUrl(getProduct()?.images)
    if (primary) arr.push(primary)
    const categoryIcon = getProduct()?.category?.icon
    if (categoryIcon) {
      const resolved = getImageUrl(categoryIcon)
      if (resolved && resolved !== primary) arr.push(resolved)
    }
    return arr
  })

  const displayImageSrc = computed(() => imageCandidates.value[attemptIdx.value] ?? '')
  const hasImage = computed(() => Boolean(displayImageSrc.value) && !imageErrored.value)

  watch(imageCandidates, () => {
    attemptIdx.value = 0
    imageErrored.value = false
  }, { deep: true })

  const handleImageError = () => {
    if (attemptIdx.value < imageCandidates.value.length - 1) {
      attemptIdx.value++
    } else {
      imageErrored.value = true
    }
  }

  return {
    title,
    description,
    soldOut,
    price,
    flag,
    monogram,
    hue,
    displayImageSrc,
    hasImage,
    handleImageError,
    siteCurrency,
    formatPrice,
    getFulfillmentTypeLabel,
    getStockStatusLabel,
  }
}
