<template>
  <article
    class="storefront-product ac-cut group flex cursor-pointer flex-col bg-card transition-colors hover:bg-secondary"
    :class="soldOut && 'opacity-60'"
    :style="{ '--h': hue }"
    role="link"
    tabindex="0"
    @click="$emit('open', product.slug)"
    @keydown.enter="$emit('open', product.slug)"
  >
    <div class="relative grid aspect-[4/3] place-items-center overflow-hidden" :class="hasImage ? 'bg-muted' : 'bg-[hsl(var(--h)_45%_86%)] dark:bg-[hsl(var(--h)_40%_18%)]'">
      <img
        v-if="hasImage"
        :src="displayImageSrc"
        alt=""
        loading="lazy"
        decoding="async"
        class="h-full w-full object-cover transition-transform duration-300 group-hover:scale-105 motion-reduce:transition-none"
        @error="handleImageError"
      />
      <span v-else aria-hidden="true" class="ac-display text-7xl font-bold text-[hsl(var(--h)_60%_32%)] dark:text-[hsl(var(--h)_65%_70%)]">{{ monogram }}</span>
      <span v-if="flag" class="absolute left-0 top-0 px-2.5 text-xs font-bold leading-6" :class="flag.class">{{ flag.label }}</span>
    </div>

    <div class="flex flex-1 flex-col px-3 pb-3.5 pt-3 sm:px-4">
      <h3 class="line-clamp-2 text-[15px] font-semibold leading-snug">{{ title }}</h3>
      <p class="mt-1.5 flex flex-wrap gap-x-2 text-xs text-muted-foreground">
        <span>{{ getFulfillmentTypeLabel(product.fulfillment_type) }}</span>
        <span :class="product.stock_status === 'low_stock' && 'font-medium text-warning'">{{ getStockStatusLabel(product) }}</span>
      </p>

      <div class="mt-auto flex flex-wrap items-end justify-between gap-x-2 gap-y-3 pt-4 tabular-nums max-sm:flex-col max-sm:items-stretch">
        <div>
          <span v-if="price.discounted" class="theme-price-original block text-xs leading-tight">{{ formatPrice(product.price_amount, '') }}</span>
          <span class="flex items-baseline gap-1 whitespace-nowrap" :class="price.class" :aria-label="price.aria">
            <b class="ac-display text-2xl font-bold leading-none sm:text-[28px]">{{ formatPrice(price.amount, '') }}</b>
            <span class="text-xs text-muted-foreground">{{ siteCurrency }}</span>
          </span>
        </div>
        <button
          type="button"
          class="ac-cut-sm h-9 shrink-0 bg-primary px-3.5 text-sm font-bold text-primary-foreground transition-colors hover:bg-primary-hover disabled:bg-muted disabled:text-muted-foreground sm:px-4"
          :aria-label="t('products.quickBuyAria')"
          :disabled="soldOut"
          @click.stop="$emit('quickBuy', product)"
          @keydown.enter.stop
        >
          {{ t('products.quickBuy') }}
        </button>
      </div>
    </div>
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
