import { computed, ref } from 'vue'
import { resellerAPI, type ResellerManagementSnapshotData } from '../../api'
import { getResellerConsoleState } from '../../utils/resellerConsole'
import { RESELLER_DOMAIN_STATUS_ACTIVE, RESELLER_DOMAIN_VERIFICATION_VERIFIED } from '../../constants/reseller'

export function resellerRegistrationLink(snapshot?: ResellerManagementSnapshotData, apply = false) {
  if (apply && !snapshot?.profile?.can_recruit) return ''
  const active = snapshot?.domains?.filter(d =>
    d.status === RESELLER_DOMAIN_STATUS_ACTIVE && d.verification_status === RESELLER_DOMAIN_VERIFICATION_VERIFIED,
  ) || []
  const domain = (active.find(d => d.is_primary) || active[0])?.domain
  return domain ? 'https://' + domain + '/auth/register' + (apply ? '?redirect=/reseller/apply' : '') : ''
}

export const useResellerProfile = () => {
  const loading = ref(false)
  const snapshot = ref<ResellerManagementSnapshotData | null>(null)
  const error = ref<unknown>(null)
  const state = computed(() => getResellerConsoleState(snapshot.value))

  const load = async () => {
    loading.value = true
    error.value = null
    try {
      const response = await resellerAPI.managementProfile()
      snapshot.value = response.data.data || null
    } catch (err) {
      error.value = err
      snapshot.value = null
    } finally {
      loading.value = false
    }
  }

  return { loading, snapshot, error, state, load }
}
