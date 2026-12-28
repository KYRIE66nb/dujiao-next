<template>
  <article
    class="storefront-product group flex cursor-pointer items-center gap-3 bg-card px-3 py-2.5 transition-colors hover:bg-secondary focus-visible:outline-2 focus-visible:-outline-offset-2 focus-visible:outline-primary"
    :class="soldOut && 'opacity-60'"
    :style="{ '--h': hue }"
    role="link"
    tabindex="0"
    @click="$emit('open', product.slug)"
    @keydown.enter="$emit('open', product.slug)"
  >
    <div class="grid h-12 w-12 shrink-0 place-items-center overflow-hidden rounded-lg" :class="hasImage ? 'bg-muted' : 'bg-[hsl(var(--h)_50%_92%)] dark:bg-[hsl(var(--h)_28%_20%)]'">
      <img v-if="hasImage" :src="displayImageSrc" alt="" loading="lazy" decoding="async" class="h-full w-full object-cover" @error="handleImageError" />
      <span v-else aria-hidden="true" class="text-lg font-bold text-[hsl(var(--h)_55%_34%)] dark:text-[hsl(var(--h)_55%_78%)]">{{ monogram }}</span>
    </div>

    <div class="min-w-0 flex-1">
      <h3 class="line-clamp-2 text-sm font-medium leading-snug group-hover:text-primary">{{ title }}</h3>
      <p class="mt-0.5 flex min-w-0 items-center gap-2 text-xs text-muted-foreground">
        <span v-if="flag" class="shrink-0 rounded-[3px] px-1 font-semibold leading-[18px]" :class="flag.class">{{ flag.label }}</span>
        <span class="shrink-0">{{ getFulfillmentTypeLabel(product.fulfillment_type) }}</span>
        <span class="truncate" :class="product.stock_status === 'low_stock' && 'font-medium text-warning'">{{ getStockStatusLabel(product) }}</span>
      </p>
    </div>

    <div class="flex shrink-0 flex-col items-end tabular-nums">
      <span v-if="price.discounted" class="theme-price-original text-xs leading-tight">{{ formatPrice(product.price_amount, '') }}</span>
      <span class="flex items-baseline gap-1 whitespace-nowrap" :class="price.class" :aria-label="price.aria">
        <b class="text-base font-bold">{{ formatPrice(price.amount, '') }}</b>
        <span class="text-xs text-muted-foreground">{{ siteCurrency }}</span>
      </span>
    </div>

    <button
      type="button"
      class="h-8 shrink-0 rounded-lg border border-primary px-3 text-[13px] font-semibold text-primary transition-colors hover:bg-primary hover:text-primary-foreground focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-primary disabled:border-input disabled:text-muted-foreground disabled:hover:bg-transparent"
      :aria-label="t('products.quickBuyAria')"
      :disabled="soldOut"
      @click.stop="$emit('quickBuy', product)"
      @keydown.enter.stop
    >
      {{ t('products.quickBuy') }}
    </button>
  </article>
</template>

<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import { useProductTile } from '../../../composables/useProductTile'

const props = defineProps<{ product: any }>()

defineEmits<{
  open: [slug: string]
  quickBuy: [product: any]
}>()

const { t } = useI18n()
const {
  title, soldOut, price, flag, monogram, hue, displayImageSrc, hasImage, handleImageError,
  siteCurrency, formatPrice, getFulfillmentTypeLabel, getStockStatusLabel,
} = useProductTile(() => props.product)
</script>
