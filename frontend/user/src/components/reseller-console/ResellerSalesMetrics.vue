<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import { BadgeCheck, Banknote, ShoppingBag, TrendingUp } from 'lucide-vue-next'
import type { ResellerOrderStatsData } from '../../api'
import { formatResellerConsoleAmount } from '../../utils/resellerConsole'
import ResellerMetricCard from './ResellerMetricCard.vue'
import { Card } from '@/components/ui/card'

const props = defineProps<{ stats: ResellerOrderStatsData }>()
const { t } = useI18n()
const currencies = computed(() => Object.entries(props.stats.amounts || {}).sort(([a], [b]) => a.localeCompare(b)))
</script>

<template>
  <div class="grid grid-cols-2 gap-3 xl:grid-cols-4">
    <ResellerMetricCard :label="t('resellerConsole.dashboard.orderTotal')" :value="stats.total"
      :hint="t('resellerConsole.sales.excludes')" :icon="ShoppingBag" tone="accent" />
    <ResellerMetricCard :label="t('resellerConsole.sales.paid')" :value="stats.paid_orders ?? '—'"
      :hint="t('resellerConsole.sales.paidHint')" :icon="BadgeCheck" tone="success" />
    <Card v-for="key in (['net_sales', 'net_commission'] as const)" :key="key" class="min-w-0 p-4 sm:p-5">
      <div class="flex items-center justify-between gap-1">
        <span class="text-xs font-semibold text-muted-foreground">{{ t('resellerConsole.sales.' + key) }}</span>
        <component :is="key === 'net_sales' ? Banknote : TrendingUp" class="h-4 w-4 shrink-0 text-muted-foreground" />
      </div>
      <p v-if="!currencies.length" class="mt-2 text-xl font-bold">{{ stats.total ? '—' : '0.00' }}</p>
      <div v-for="[currency, item] in currencies" :key="currency" class="mt-2">
        <p class="flex flex-wrap items-baseline gap-x-1.5 text-xl font-bold tabular-nums sm:text-2xl" :class="key === 'net_commission' ? 'text-success' : ''">
          <span class="break-all">{{ formatResellerConsoleAmount(item[key]) }}</span>
          <span class="text-xs font-medium text-muted-foreground">{{ currency }}</span>
        </p>
        <p class="mt-1 text-xs text-muted-foreground">
          {{ key === 'net_sales'
            ? t('resellerConsole.sales.refunded', { amount: formatResellerConsoleAmount(item.refunds) })
            : t('resellerConsole.sales.earned', { count: item.commission_orders }) }}
        </p>
      </div>
    </Card>
  </div>
</template>
