<template>
  <div class="space-y-5">
    <ResellerSectionHeader :title="t('resellerConsole.withdraws.title')" :description="t('resellerConsole.withdraws.description')" />

    <Alert
      v-if="alert"
      :variant="alert.level === 'error' ? 'destructive' : 'default'"
      :class="alert.level === 'success' ? 'border-success/40 text-success' : ''"
    >
      <AlertDescription>{{ alert.message }}</AlertDescription>
    </Alert>

    <Card class="p-4 sm:p-5">
      <div v-if="policy" class="mb-4 space-y-1 text-sm text-muted-foreground">
        <p>{{ t('resellerConsole.policy.conditions', { minimum: policy.minimum, limit: policy.daily_limit || t('resellerConsole.policy.unlimited') }) }}</p>
        <p>{{ t('resellerConsole.policy.' + policy.fee_mode, { fee: policy.fee }) }}</p>
        <p v-if="policy.notice" class="whitespace-pre-wrap break-words">{{ policy.notice }}</p>
      </div>
      <Alert v-if="policy && !withdrawEnabled" class="mb-4 border-warning/40 text-warning">
        <AlertDescription>{{ withdrawDisabledReasonText }}</AlertDescription>
      </Alert>

      <div v-if="selectedAvailable !== null" class="mb-4 flex items-center justify-between gap-3 rounded-xl bg-muted px-4 py-3">
        <span class="text-xs text-muted-foreground">{{ t('resellerConsole.withdraws.available') }}</span>
        <span class="tabular-nums text-sm font-bold text-foreground">{{ formatResellerConsoleAmount(selectedAvailable, form.currency) }}</span>
      </div>

      <form class="grid grid-cols-1 gap-4 sm:grid-cols-2 lg:grid-cols-5" @submit.prevent="onSubmit">
        <div class="flex flex-col gap-1">
          <Input
            v-model.trim="form.amount"
            inputmode="decimal"
            :class="amountError ? 'border-destructive ring-1 ring-destructive' : ''"
            :placeholder="t('personalCenter.reseller.withdrawAmountPlaceholder')"
            :disabled="!withdrawEnabled || submittingWithdraw"
          />
          <span v-if="amountError" class="text-xs text-destructive">{{ t('resellerConsole.withdraws.exceedAvailable') }}</span>
        </div>
        <Select v-if="balanceCurrencies.length > 0" v-model="form.currency" :disabled="!withdrawEnabled || submittingWithdraw">
          <SelectTrigger>
            <SelectValue :placeholder="t('personalCenter.reseller.withdrawCurrencyPlaceholder')" />
          </SelectTrigger>
          <SelectContent>
            <SelectItem v-for="currency in balanceCurrencies" :key="currency" :value="currency">{{ currency }}</SelectItem>
          </SelectContent>
        </Select>
        <Input v-else model-value="" readonly disabled :placeholder="t('resellerConsole.withdraws.noCurrency')" />
        <Select v-if="policy?.channels.length" v-model="form.channel" :disabled="!withdrawEnabled || submittingWithdraw">
          <SelectTrigger><SelectValue :placeholder="t('personalCenter.reseller.withdrawChannelLabel')" /></SelectTrigger>
          <SelectContent><SelectItem v-for="ch in policy.channels" :key="ch" :value="ch">{{ ch }}</SelectItem></SelectContent>
        </Select>
        <Input v-else v-model.trim="form.channel" :placeholder="t('personalCenter.reseller.withdrawChannelPlaceholder')" :disabled="!withdrawEnabled || submittingWithdraw" />
        <Input v-model.trim="form.account" :placeholder="t('personalCenter.reseller.withdrawAccountPlaceholder')" :disabled="!withdrawEnabled || submittingWithdraw" />
        <Button type="submit" :disabled="submittingWithdraw || !withdrawEnabled || amountError || !form.channel || !form.account || !form.amount || balanceCurrencies.length === 0">
          {{ submittingWithdraw ? t('personalCenter.reseller.withdrawing') : t('personalCenter.reseller.withdrawSubmit') }}
        </Button>
      </form>
      <p v-if="policy && form.amount && Number(form.amount) < Number(policy.minimum)" class="mt-2 text-xs text-destructive">{{ t('resellerConsole.policy.minimum') }} {{ policy.minimum }}</p>
      <p v-if="payout" class="mt-2 text-sm">{{ payout.text }}</p>
    </Card>

    <ResellerPageState v-if="withdrawsLoading" loading :title="t('resellerConsole.common.loading')" />
    <ResellerPageState v-else-if="withdraws.length === 0" :title="t('personalCenter.reseller.withdrawEmpty')" :icon="Upload" />

    <template v-else>
      <!-- 桌面表 -->
      <ResellerDataTable class="hidden lg:block">
        <TableHeader>
          <TableRow class="bg-muted/50">
            <TableHead class="px-4 text-right">{{ t('personalCenter.reseller.withdrawTable.amount') }}</TableHead>
            <TableHead class="px-4">{{ t('personalCenter.reseller.withdrawTable.channel') }}</TableHead>
            <TableHead class="px-4">{{ t('personalCenter.reseller.withdrawTable.status') }}</TableHead>
            <TableHead class="px-4">{{ t('personalCenter.reseller.withdrawTable.createdAt') }}</TableHead>
            <TableHead class="px-4">{{ t('personalCenter.reseller.withdrawTable.processedAt') }}</TableHead>
          </TableRow>
        </TableHeader>
        <TableBody>
          <TableRow v-for="item in withdraws" :key="item.id">
            <TableCell class="px-4 py-3 text-right tabular-nums text-xs text-foreground">
              <div>{{ formatResellerConsoleAmount(item.amount, item.currency) }}</div>
              <template v-if="Number(item.fee_amount || 0) > 0">
                <div class="mt-0.5 text-muted-foreground">
                  {{ t('personalCenter.reseller.withdrawTable.fee') }}：{{ formatResellerConsoleAmount(item.fee_amount || '0', item.currency) }}
                </div>
                <div class="text-muted-foreground">
                  {{ t('personalCenter.reseller.withdrawTable.actual') }}：{{ formatResellerConsoleAmount(item.actual_amount || item.amount, item.currency) }}
                </div>
              </template>
            </TableCell>
            <TableCell class="px-4 py-3 text-xs text-foreground">{{ item.channel }}</TableCell>
            <TableCell class="px-4 py-3">
              <ResellerStatusBadge :label="item.refund_hold && item.status === 'pending' ? t('resellerConsole.policy.hold') : withdrawStatusLabel(item.status)" :tone="withdrawTone(item.status)" />
              <span
                v-if="item.status === RESELLER_WITHDRAW_STATUS_REJECTED && item.reject_reason"
                class="mt-1 block max-w-[16rem] break-all text-xs text-destructive"
              >
                {{ t('personalCenter.reseller.withdrawTable.rejectReason') }}：{{ item.reject_reason }}
              </span>
            </TableCell>
            <TableCell class="px-4 py-3 text-xs text-muted-foreground">{{ formatResellerConsoleDate(item.created_at) }}</TableCell>
            <TableCell class="px-4 py-3 text-xs text-muted-foreground">{{ formatResellerConsoleDate(item.processed_at) }}</TableCell>
          </TableRow>
        </TableBody>
      </ResellerDataTable>

      <!-- 移动卡片 -->
      <div class="space-y-3 lg:hidden">
        <ResellerRecordCard v-for="item in withdraws" :key="item.id">
          <template #header>
            <span class="tabular-nums text-sm font-bold text-foreground">{{ formatResellerConsoleAmount(item.amount, item.currency) }}</span>
            <ResellerStatusBadge :label="item.refund_hold && item.status === 'pending' ? t('resellerConsole.policy.hold') : withdrawStatusLabel(item.status)" :tone="withdrawTone(item.status)" />
          </template>
          <div class="col-span-2">
            <dt class="text-muted-foreground">{{ t('personalCenter.reseller.withdrawTable.channel') }}</dt>
            <dd class="mt-0.5 break-all text-foreground">{{ item.channel }}</dd>
          </div>
          <div v-if="item.status === RESELLER_WITHDRAW_STATUS_REJECTED && item.reject_reason" class="col-span-2">
            <dt class="text-muted-foreground">{{ t('personalCenter.reseller.withdrawTable.rejectReason') }}</dt>
            <dd class="mt-0.5 break-all text-destructive">{{ item.reject_reason }}</dd>
          </div>
          <div>
            <dt class="text-muted-foreground">{{ t('personalCenter.reseller.withdrawTable.createdAt') }}</dt>
            <dd class="mt-0.5 text-foreground">{{ formatResellerConsoleDate(item.created_at) }}</dd>
          </div>
          <div>
            <dt class="text-muted-foreground">{{ t('personalCenter.reseller.withdrawTable.processedAt') }}</dt>
            <dd class="mt-0.5 text-foreground">{{ formatResellerConsoleDate(item.processed_at) }}</dd>
          </div>
        </ResellerRecordCard>
      </div>
    </template>
  </div>
</template>

<script setup lang="ts">
import { computed, onMounted, reactive, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { Upload } from 'lucide-vue-next'
import { Alert, AlertDescription } from '@/components/ui/alert'
import { Button } from '@/components/ui/button'
import { Card } from '@/components/ui/card'
import { Input } from '@/components/ui/input'
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from '@/components/ui/select'
import { TableBody, TableCell, TableHead, TableHeader, TableRow } from '@/components/ui/table'
import ResellerDataTable from '../../components/reseller-console/ResellerDataTable.vue'
import ResellerPageState from '../../components/reseller-console/ResellerPageState.vue'
import ResellerRecordCard from '../../components/reseller-console/ResellerRecordCard.vue'
import ResellerSectionHeader from '../../components/reseller-console/ResellerSectionHeader.vue'
import ResellerStatusBadge, { type ResellerBadgeTone } from '../../components/reseller-console/ResellerStatusBadge.vue'
import { useResellerFinance } from '../../composables/reseller/useResellerFinance'
import { resellerAPI } from '../../api'
import { amountToCents, calculateFeeCents, centsToAmount } from '../../utils/money'
import { useConfirmDialog } from '../../composables/useConfirmDialog'
import { RESELLER_WITHDRAW_STATUS_PAID, RESELLER_WITHDRAW_STATUS_PENDING, RESELLER_WITHDRAW_STATUS_REJECTED } from '../../constants/reseller'
import { type PageAlert } from '../../utils/alerts'
import { formatResellerConsoleAmount, formatResellerConsoleDate } from '../../utils/resellerConsole'
import { getResellerWithdrawDisabledReasonKey, isResellerWithdrawEnabled } from '../../utils/resellerFinance'

const { t } = useI18n()
const { confirm } = useConfirmDialog()
const finance = useResellerFinance()
const { dashboard, balances, withdraws, withdrawsLoading, submittingWithdraw, loadDashboard, loadBalances, loadWithdraws, applyWithdraw } = finance
const alert = ref<PageAlert | null>(null)
const form = reactive({ amount: '', currency: '', channel: '', account: '' })
const policy = ref<{ channels: string[]; minimum: string; daily_limit: number; fee_mode: string; fee: string; notice: string } | null>(null)
const payout = computed(() => {
  const rule = policy.value
  const cents = amountToCents(form.amount)
  if (!rule || rule.fee_mode === 'manual' || !cents) return null
  const fee = amountToCents(rule.fee) ?? 0
  const cost = rule.fee_mode === 'percent' ? calculateFeeCents(cents, fee) : fee
  if (cost === null || cost >= cents) return { invalid: true, text: t('resellerConsole.policy.invalid') }
  return { invalid: false, text: t('resellerConsole.policy.estimate', { fee: centsToAmount(cost), net: centsToAmount(cents - cost), currency: form.currency }) }
})

const balanceCurrencies = computed(() => Array.from(new Set(balances.value.map((item) => item.currency).filter(Boolean))))
const withdrawEnabled = computed(() => !!policy.value && isResellerWithdrawEnabled(dashboard.value))
const withdrawDisabledReasonText = computed(() => {
  const key = getResellerWithdrawDisabledReasonKey(dashboard.value?.withdraw_disabled_reason)
  return t(`personalCenter.reseller.withdrawDisabledReason.${key}`)
})

const selectedAvailable = computed<number | null>(() => {
  if (!form.currency) return null
  const match = balances.value.find((b) => b.currency === form.currency)
  return match ? Number(match.available_amount) || 0 : null
})

const amountError = computed(() => {
  const amount = Number(form.amount)
  if (!form.amount || Number.isNaN(amount)) return false
  if (selectedAvailable.value === null) return false
  return amount > selectedAvailable.value
})

watch(balanceCurrencies, (values) => {
  if (!form.currency && values[0]) form.currency = values[0]
})

const onSubmit = async () => {
  if (amountError.value || !withdrawEnabled.value || !policy.value) return
  if (Number(form.amount) < Number(policy.value.minimum) || payout.value?.invalid) {
    alert.value = { level: 'error', message: t('resellerConsole.policy.invalid') }
    return
  }
  const ok = await confirm({
    title: t('resellerConsole.withdraws.confirmTitle'),
    message: [t('resellerConsole.withdraws.confirmMessage', { amount: form.amount, currency: form.currency }), payout.value?.text].filter(Boolean).join(' '),
    variant: 'default',
  })
  if (!ok) return
  alert.value = null
  try {
    await applyWithdraw({ ...form })
    form.amount = ''
    form.channel = ''
    form.account = ''
    alert.value = { level: 'success', message: t('personalCenter.common.saveSuccess') }
  } catch (err) {
    // 透传后端细分错误（余额不足/币种不可用/账户冻结等），失败兜底通用文案。
    const message = err instanceof Error && err.message ? err.message : t('personalCenter.common.saveFailed')
    alert.value = { level: 'error', message }
  }
}

const withdrawStatusLabel = (status?: string) => {
  if (status === RESELLER_WITHDRAW_STATUS_PENDING) return t('personalCenter.reseller.withdrawStatus.pending')
  if (status === RESELLER_WITHDRAW_STATUS_REJECTED) return t('personalCenter.reseller.withdrawStatus.rejected')
  if (status === RESELLER_WITHDRAW_STATUS_PAID) return t('personalCenter.reseller.withdrawStatus.paid')
  return status || '-'
}

const withdrawTone = (status?: string): ResellerBadgeTone => {
  if (status === RESELLER_WITHDRAW_STATUS_PAID) return 'success'
  if (status === RESELLER_WITHDRAW_STATUS_PENDING) return 'warning'
  return 'neutral'
}

onMounted(() => {
  void resellerAPI.withdrawalPolicy().then(res => { policy.value = res.data.data }).catch(() => {
    alert.value = { level: 'error', message: t('resellerConsole.policy.failed') }
  })
  void Promise.all([loadDashboard(), loadBalances(), loadWithdraws({ page: 1 })])
})
</script>
