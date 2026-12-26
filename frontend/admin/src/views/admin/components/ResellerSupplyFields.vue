<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import type { SupplyForm } from '@/utils/resellerSupply'

defineProps<{ pricing: SupplyForm; sku?: boolean; currency: string }>()
const { t } = useI18n()
</script>

<template>
  <section class="space-y-3 rounded-lg border border-border bg-muted/20 p-4">
    <div>
      <h3 class="text-sm font-semibold">{{ t(sku ? 'admin.supply.skuTitle' : 'admin.supply.title') }} · {{ currency }}</h3>
      <p class="mt-1 text-xs leading-5 text-muted-foreground">{{ t(sku ? 'admin.supply.skuHint' : 'admin.supply.hint') }}</p>
    </div>
    <div class="grid gap-3 sm:grid-cols-2">
      <label class="space-y-1.5 text-xs font-medium">
        <span>{{ t('admin.supply.price') }}</span>
        <Input v-model="pricing.supply" type="number" min="0.01" step="0.01" :placeholder="t(sku ? 'admin.supply.inherit' : 'admin.supply.retail')" />
      </label>
      <label class="space-y-1.5 text-xs font-medium">
        <span>{{ t('admin.supply.minimum') }}</span>
        <Input v-model="pricing.minimum" type="number" min="0.01" step="0.01" :placeholder="t(sku ? 'admin.supply.inherit' : 'admin.supply.noMinimum')" />
      </label>
    </div>
    <div class="flex flex-wrap items-center justify-between gap-2">
      <span class="text-xs font-medium">{{ t('admin.supply.special') }}</span>
      <Button type="button" size="sm" variant="outline" @click="pricing.overrides.push({ reseller: '', price: '' })">
        {{ t('admin.supply.add') }}
      </Button>
    </div>
    <p v-if="pricing.overrides.length" class="text-xs text-muted-foreground">{{ t('admin.supply.idHint') }}</p>
    <div v-for="(row, index) in pricing.overrides" :key="index" class="grid grid-cols-[1fr_1fr_auto] items-end gap-2">
      <label class="min-w-0 space-y-1 text-xs">
        <span>{{ t('admin.supply.resellerID') }}</span>
        <Input v-model="row.reseller" type="number" min="1" step="1" required />
      </label>
      <label class="min-w-0 space-y-1 text-xs">
        <span>{{ t('admin.supply.price') }}</span>
        <Input v-model="row.price" type="number" min="0.01" step="0.01" required />
      </label>
      <Button type="button" variant="ghost" class="text-destructive" @click="pricing.overrides.splice(index, 1)">
        {{ t('admin.supply.remove') }}
      </Button>
    </div>
  </section>
</template>
