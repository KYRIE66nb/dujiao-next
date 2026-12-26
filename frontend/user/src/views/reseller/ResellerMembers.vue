<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { Contact, RotateCw } from 'lucide-vue-next'
import { Button } from '@/components/ui/button'
import { Card } from '@/components/ui/card'
import { resellerAPI, type ResellerManagementSnapshotData } from '../../api'
import ResellerSectionHeader from '../../components/reseller-console/ResellerSectionHeader.vue'
import ResellerCopyButton from '../../components/reseller-console/ResellerCopyButton.vue'
import { formatResellerConsoleDate } from '../../utils/resellerConsole'
import { RESELLER_DOMAIN_STATUS_ACTIVE, RESELLER_DOMAIN_VERIFICATION_VERIFIED } from '../../constants/reseller'

const { t } = useI18n()
const profile = ref<ResellerManagementSnapshotData>()
const members = ref<{ email: string; created_at: string }[]>([])
const page = ref(1)
const pages = ref(1)
const total = ref(0)
const loading = ref(false)
const failed = ref(false)
const link = computed(() => {
  const active = profile.value?.domains.filter(d => d.status === RESELLER_DOMAIN_STATUS_ACTIVE && d.verification_status === RESELLER_DOMAIN_VERIFICATION_VERIFIED) || []
  const domain = (active.find(d => d.is_primary) || active[0])?.domain
  return domain ? 'https://' + domain + '/auth/register' : ''
})

async function load(next: number) {
  if (loading.value) return
  loading.value = true
  failed.value = false
  try {
    const { data } = await resellerAPI.members(next)
    members.value = data.data
    total.value = data.pagination.total
    pages.value = data.pagination.total_page || 1
    page.value = next
  } catch {
    failed.value = true
  } finally {
    loading.value = false
  }
}

onMounted(() => {
  void load(1)
  void resellerAPI.managementProfile().then(res => { profile.value = res.data.data }).catch(() => { profile.value = undefined })
})
</script>

<template>
  <div class="space-y-5">
    <ResellerSectionHeader :title="t('resellerConsole.members.title')" :description="t('resellerConsole.members.description')">
      <template #actions>
        <Button variant="outline" size="sm" :disabled="loading" @click="load(1)">
          <RotateCw class="h-4 w-4" />{{ t('orders.filters.refresh') }}
        </Button>
      </template>
    </ResellerSectionHeader>
    <Card v-if="link" class="divide-y px-5">
      <div v-for="kind in (profile?.profile?.can_recruit ? ['signup', 'apply'] : ['signup'])" :key="kind" class="flex flex-wrap items-center justify-between gap-3 py-4">
        <div class="min-w-0">
          <h3 class="text-sm font-semibold">{{ t('resellerConsole.members.' + kind) }}</h3>
          <p class="mt-1 break-all text-xs text-muted-foreground">{{ link }}{{ kind === 'apply' ? '?redirect=/reseller/apply' : '' }}</p>
        </div>
        <ResellerCopyButton :value="kind === 'apply' ? link + '?redirect=/reseller/apply' : link" />
      </div>
    </Card>
    <Card class="min-w-0 p-5">
      <p v-if="failed" role="alert" class="text-sm text-destructive">{{ t('personalCenter.common.loadFailed') }}</p>
      <p v-else-if="loading" role="status" class="text-sm text-muted-foreground">{{ t('resellerConsole.common.loading') }}</p>
      <template v-else>
        <h2 class="flex items-center gap-2 text-base font-semibold"><Contact class="h-5 w-5" />{{ t('resellerConsole.members.total', { count: total }) }}</h2>
        <p v-if="!members.length" class="py-10 text-center text-sm text-muted-foreground">{{ t('resellerConsole.members.empty') }}</p>
        <table v-else class="mt-4 w-full table-fixed text-left text-sm">
          <thead class="text-xs text-muted-foreground">
            <tr><th class="pb-3">{{ t('resellerConsole.members.email') }}</th><th class="pb-3 text-right">{{ t('resellerConsole.members.date') }}</th></tr>
          </thead>
          <tbody>
            <tr v-for="(member, i) in members" :key="i" class="border-t">
              <td class="break-all py-3 pr-2">{{ member.email || '—' }}</td>
              <td class="py-3 text-right text-xs tabular-nums text-muted-foreground">{{ formatResellerConsoleDate(member.created_at) }}</td>
            </tr>
          </tbody>
        </table>
        <div v-if="pages > 1" class="mt-4 flex items-center justify-end gap-3 text-sm">
          <Button size="sm" variant="outline" :disabled="page <= 1" @click="load(page - 1)">{{ t('orders.prevPage') }}</Button>
          {{ page }} / {{ pages }}
          <Button size="sm" variant="outline" :disabled="page >= pages" @click="load(page + 1)">{{ t('orders.nextPage') }}</Button>
        </div>
      </template>
    </Card>
  </div>
</template>
