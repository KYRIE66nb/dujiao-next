<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { resellerAPI } from '../../api'
import type { ResellerProductSettingDetailData } from '../../api/types'
import { Button } from '@/components/ui/button'
import { Card } from '@/components/ui/card'
import { Input } from '@/components/ui/input'
import ResellerSectionHeader from '../../components/reseller-console/ResellerSectionHeader.vue'
import { getResellerProfileStatusKey } from '../../utils/resellerManagement'
import { getLocalizedText } from '../../utils/resellerSiteConfig'
import { formatSkuSpecValues } from '../../utils/sku'
import { formatResellerConsoleDate } from '../../utils/resellerConsole'
import { copyText } from '../../utils/clipboard'

type Child = { id: number; status: string; domain: string; paused: boolean; prices: Record<string, string> | null }
type Sale = { order_no: string; status: string; currency: string; base: string; supply: string; profit: string; net: string; created_at: string }
const { t, locale } = useI18n()
const msg = (key: string) => t('resellerConsole.team.' + key)
const team = ref<Child[]>([])
const sales = ref<Sale[]>([])
const products = ref<ResellerProductSettingDetailData[]>([])
const drafts = ref<Record<string, string>>({})
const selected = ref(0)
const member = computed(() => team.value.find(item => item.id === selected.value))
const code = ref('')
const busy = ref(false)
const tab = ref<'prices' | 'orders'>('prices')
const search = ref('')
const page = ref(1)
const pages = ref(1)
const teamPage = ref(1)
const teamPages = ref(1)
const error = ref('')
const info = ref('')
const run = async (task: () => Promise<void>) => {
  if (busy.value) return
  busy.value = true
  error.value = info.value = ''
  try { await task() } catch (e: any) {
    error.value = e?.message || t('personalCenter.common.saveFailed')
  } finally { busy.value = false }
}
const units = (row: ResellerProductSettingDetailData) => [
  { id: 0, label: msg('allSkus'), base: row.product.base_price_amount || row.product.price_amount },
  ...row.skus.map(sku => ({ id: sku.id, label: formatSkuSpecValues(sku.spec_values, locale.value) || sku.sku_code || '#' + sku.id, base: sku.base_price_amount })),
]
async function loadContent(next = 1) {
  if (!member.value) return
  sales.value = []
  products.value = []
  if (tab.value === 'orders') {
    const { data } = await resellerAPI.supplyOrders(selected.value, next)
    sales.value = data.data
    pages.value = data.pagination?.total_page || 1
  } else {
    const { data } = await resellerAPI.productSettings({ page: next, page_size: 10, keyword: search.value.trim() })
    products.value = data.data
    drafts.value = { ...member.value.prices }
    pages.value = data.pagination?.total_page || 1
  }
  page.value = next
}
async function loadTeam(next = 1) {
  const { data } = await resellerAPI.team(next)
  team.value = data.data
  teamPages.value = data.pagination?.total_page || 1
  teamPage.value = next
  selected.value = team.value.find(c => c.status === 'active')?.id || 0
  await loadContent()
}
function choose(id: number, view: 'prices' | 'orders') {
  void run(async () => {
    selected.value = id
    tab.value = view
    await loadContent()
  })
}
async function save(productID: number, skuID: number) {
  const child = member.value
  if (!child) return
  const key = productID + ':' + skuID
  const price = (drafts.value[key] || '').trim()
  await resellerAPI.setSupply(child.id, { product_id: productID, sku_id: skuID, price })
  if (!child.prices) child.prices = {}
  if (price) child.prices[key] = price
  else delete child.prices[key]
  info.value = t('personalCenter.common.saveSuccess')
}
async function pause(child: Child) {
  await resellerAPI.setSupply(child.id, { paused: !child.paused })
  child.paused = !child.paused
  info.value = t('personalCenter.common.saveSuccess')
}
onMounted(() => run(async () => {
  code.value = (await resellerAPI.managementProfile()).data.data.profile?.invite_code || ''
  await loadTeam()
}))
</script>

<template>
  <div class="space-y-5">
    <ResellerSectionHeader :title="msg('title')" :description="msg('summary')" />
    <Card class="flex flex-wrap items-center justify-between gap-4 p-5">
      <div class="min-w-0">
        <p class="text-xs text-muted-foreground">{{ msg('invite') }}</p>
        <p class="mt-1 break-all font-mono font-semibold tracking-wider">{{ code || '—' }}</p>
      </div>
      <Button :disabled="busy || !code" @click="run(async () => { await copyText(code); info = msg('copied') })">{{ msg('copy') }}</Button>
    </Card>
    <p v-if="error || info" role="status" class="rounded-lg bg-muted p-3 text-sm" :class="error ? 'text-destructive' : 'text-success'">{{ error || info }}</p>
    <Card class="divide-y px-5">
      <div class="flex items-center justify-between gap-3 py-4">
        <h2 class="font-semibold">{{ msg('members') }}</h2>
        <Button size="sm" variant="outline" :disabled="busy" @click="run(() => loadTeam(teamPage))">{{ t('orders.filters.refresh') }}</Button>
      </div>
      <p v-if="!team.length" class="py-5 text-sm text-muted-foreground">{{ busy ? t('resellerConsole.common.loading') : msg('empty') }}</p>
      <div v-for="child in team" :key="child.id" class="flex flex-wrap items-center justify-between gap-3 py-4">
        <div>
          <span class="font-semibold">R#{{ child.id }} · {{ child.domain || msg('noDomain') }}</span>
          <p class="text-xs text-muted-foreground">{{ t('personalCenter.reseller.profileStatusMap.' + getResellerProfileStatusKey(child.status)) }} · {{ child.paused ? msg('paused') : t('resellerConsole.team.rules', { n: Object.keys(child.prices || {}).length }) }}</p>
        </div>
        <div class="flex flex-wrap gap-2">
          <Button v-if="child.status === 'active'" size="sm" variant="outline" :disabled="busy" @click="run(() => pause(child))">{{ msg(child.paused ? 'resume' : 'pause') }}</Button>
          <Button size="sm" :variant="selected === child.id && tab === 'orders' ? 'default' : 'outline'" :disabled="busy" @click="choose(child.id, 'orders')">{{ msg('orders') }}</Button>
          <Button v-if="child.status === 'active'" size="sm" :variant="selected === child.id && tab === 'prices' ? 'default' : 'outline'" :disabled="busy" @click="choose(child.id, 'prices')">{{ msg('prices') }}</Button>
        </div>
      </div>
      <div v-if="teamPages > 1" class="flex justify-end gap-3 py-3">
        <Button size="sm" variant="outline" :disabled="busy || teamPage <= 1" @click="run(() => loadTeam(teamPage - 1))">{{ t('orders.prevPage') }}</Button>
        <Button size="sm" variant="outline" :disabled="busy || teamPage >= teamPages" @click="run(() => loadTeam(teamPage + 1))">{{ t('orders.nextPage') }}</Button>
      </div>
    </Card>
    <Card v-if="member" class="space-y-4 p-5">
      <h2 class="font-semibold">R#{{ member.id }} · {{ msg(tab) }}</h2>
      <template v-if="tab === 'prices'">
        <p class="text-sm text-muted-foreground">{{ msg('priceHint') }}</p>
        <form class="flex gap-2" @submit.prevent="run(() => loadContent())">
          <Input v-model="search" :placeholder="msg('search')" />
          <Button variant="outline" :disabled="busy">{{ msg('find') }}</Button>
        </form>
        <div v-for="row in products" :key="row.product.id" class="space-y-2 border-t pt-4">
          <h3 class="text-sm font-semibold">{{ getLocalizedText(row.product.title, locale) || row.product.slug }}</h3>
          <form v-for="unit in units(row)" :key="unit.id" class="grid items-center gap-2 sm:grid-cols-[1fr_8rem_9rem_auto]"
            @submit.prevent="run(() => save(row.product.id, unit.id))">
            <span class="text-sm">{{ unit.label }}</span>
            <span class="text-xs text-muted-foreground">{{ msg('cost') }} {{ unit.base }}</span>
            <Input v-model="drafts[row.product.id + ':' + unit.id]" inputmode="decimal" :disabled="busy" :aria-label="msg('price') + unit.label"
              :placeholder="unit.id ? member.prices?.[row.product.id + ':0'] || msg('noSupply') : msg('noSupply')" />
            <Button size="sm" :disabled="busy || (drafts[row.product.id + ':' + unit.id] || '') === (member.prices?.[row.product.id + ':' + unit.id] || '')">{{ msg('save') }}</Button>
          </form>
        </div>
      </template>
      <div v-else class="overflow-x-auto">
        <table class="w-full whitespace-nowrap text-left text-sm">
          <thead class="text-xs text-muted-foreground"><tr><th v-for="key in ['orderNo', 'cost', 'price', 'profit', 'net']" :key="key" class="p-2">{{ msg(key) }}</th></tr></thead>
          <tbody><tr v-for="sale in sales" :key="sale.order_no" class="border-t">
            <td class="p-2">{{ sale.order_no }}<div class="text-xs text-muted-foreground">{{ formatResellerConsoleDate(sale.created_at) }}</div></td>
            <td class="p-2">{{ sale.base }}</td><td class="p-2">{{ sale.supply }}</td><td class="p-2">{{ sale.profit }}</td>
            <td class="p-2 font-semibold">{{ sale.net }} {{ sale.currency }}</td>
          </tr></tbody>
        </table>
      </div>
      <p v-if="!busy && !products.length && !sales.length" class="text-sm text-muted-foreground">{{ t('resellerConsole.common.noFilterResult') }}</p>
      <div v-if="pages > 1" class="flex justify-end gap-3">
        <Button size="sm" variant="outline" :disabled="busy || page <= 1" @click="run(() => loadContent(page - 1))">{{ t('orders.prevPage') }}</Button>
        <Button size="sm" variant="outline" :disabled="busy || page >= pages" @click="run(() => loadContent(page + 1))">{{ t('orders.nextPage') }}</Button>
      </div>
    </Card>
  </div>
</template>
