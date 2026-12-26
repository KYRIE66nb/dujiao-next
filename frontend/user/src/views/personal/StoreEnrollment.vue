<script setup lang="ts">
import { computed, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { Store, RotateCw } from 'lucide-vue-next'
import { Button } from '@/components/ui/button'
import { Label } from '@/components/ui/label'
import { Textarea } from '@/components/ui/textarea'
import { resellerAPI } from '../../api'
import { useAppStore } from '../../stores/app'
import type { StoreEnrollmentState } from '../../composables/usePersonalCenter'
import { getResellerProfileStatusKey } from '../../utils/resellerManagement'

const props = defineProps<{ state: StoreEnrollmentState | null; loading: boolean }>()
const emit = defineEmits<{ refresh: [] }>()
const { t } = useI18n()
const appStore = useAppStore()
const host = window.location.hostname
const reason = ref('')
const submitting = ref(false)
const error = ref('')
const status = computed(() => props.state?.status)
const active = computed(() => status.value === 'active')
const submit = async () => {
  if (!props.state?.can_apply || submitting.value || props.loading) return
  submitting.value = true
  error.value = ''
  try {
    await resellerAPI.applyAtStore(reason.value.trim())
    reason.value = ''
  } catch (err) {
    error.value = err instanceof Error ? err.message : t('personalCenter.common.saveFailed')
  } finally {
    emit('refresh')
    submitting.value = false
  }
}
</script>

<template>
  <section class="space-y-5 rounded-2xl border bg-card p-5 sm:p-7" :aria-busy="loading">
    <header class="flex flex-wrap items-center justify-between gap-3">
      <h2 class="text-lg font-bold">{{ t('personalCenter.tabs.reseller') }}</h2>
      <Button variant="outline" size="sm" :disabled="loading || submitting" @click="error = ''; emit('refresh')">
        <RotateCw class="mr-1 h-4 w-4" />{{ t('orders.filters.refresh') }}
      </Button>
    </header>
    <p v-if="error" role="alert" class="text-sm text-destructive">{{ error }}</p>
    <p v-if="loading || !state" role="status" class="text-sm text-muted-foreground">
      {{ t(loading ? 'resellerConsole.common.loading' : 'personalCenter.common.loadFailed') }}
    </p>
    <p v-else-if="!state.visible" class="text-sm text-muted-foreground">{{ t('resellerConsole.enrollment.unavailable') }}</p>
    <template v-else>
      <div class="flex flex-wrap items-center gap-3 rounded-xl bg-muted/60 p-4">
        <Store class="h-5 w-5 shrink-0" />
        <div class="min-w-0 flex-1">
          <div class="text-xs text-muted-foreground">{{ t('resellerConsole.enrollment.parent') }}</div>
          <div class="break-all font-semibold">{{ host }}</div>
        </div>
        <span v-if="status" class="rounded-full bg-background px-3 py-1 text-xs font-medium">
          {{ t('personalCenter.reseller.profileStatusMap.' + getResellerProfileStatusKey(status)) }}
        </span>
      </div>
      <p v-if="state.reject_reason" class="break-words text-sm text-destructive">{{ t('personalCenter.reseller.rejectReason', { reason: state.reject_reason }) }}</p>
      <form v-if="state.can_apply" class="space-y-4" @submit.prevent="submit">
        <div>
          <h3 class="font-semibold">{{ t('resellerConsole.enrollment.title') }}</h3>
          <p class="mt-1 text-sm leading-6 text-muted-foreground">{{ t('resellerConsole.enrollment.description') }}</p>
        </div>
        <div class="space-y-2">
          <Label for="enroll-reason">{{ t('personalCenter.reseller.applyReasonPlaceholder') }}</Label>
          <Textarea id="enroll-reason" v-model="reason" :disabled="submitting" maxlength="500" rows="4" />
        </div>
        <div class="flex items-center justify-between gap-2">
          <span class="text-xs tabular-nums text-muted-foreground">{{ reason.length }}/500</span>
          <Button type="submit" :disabled="submitting">{{ t(submitting ? 'personalCenter.reseller.applying' : 'personalCenter.reseller.applySubmit') }}</Button>
        </div>
      </form>
      <div v-else class="space-y-4" role="status">
        <p class="text-sm leading-6 text-muted-foreground">
          {{ t('resellerConsole.enrollment.' + (active ? (appStore.hasIndependentAccounts ? 'approvedHere' : 'approved') : status === 'pending_review' ? 'pending' : 'unavailable')) }}
        </p>
        <Button v-if="active && appStore.hasIndependentAccounts" as-child>
          <RouterLink to="/reseller">{{ t('resellerConsole.enrollment.manageHere') }}</RouterLink>
        </Button>
        <Button v-else-if="active && state.console_url" as-child>
          <a :href="state.console_url" rel="noopener noreferrer" target="_blank">{{ t('resellerConsole.enrollment.manage') }}</a>
        </Button>
      </div>
    </template>
  </section>
</template>
