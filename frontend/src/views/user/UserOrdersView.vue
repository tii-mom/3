<template>
  <AppLayout>
    <div class="space-y-4">
      <!-- Filters -->
      <div class="card p-4">
        <div class="flex flex-wrap items-center gap-3">
          <Select v-model="currentFilter" :options="statusFilters" class="w-36" @change="fetchOrders" />
          <div class="flex flex-1 items-center justify-end gap-2">
            <RouterLink class="btn btn-secondary" to="/order">其他订单</RouterLink>
            <button @click="fetchOrders" :disabled="loading" class="btn btn-secondary" :title="t('common.refresh')">
              <Icon name="refresh" size="md" :class="loading ? 'animate-spin' : ''" />
            </button>
            <button class="btn btn-primary" @click="router.push('/purchase')">{{ t('payment.result.backToRecharge') }}</button>
          </div>
        </div>
      </div>

      <!-- Table -->
      <OrderTable :orders="orders" :loading="loading">
        <template #actions="{ row }">
          <div class="flex items-center gap-2">
            <button v-if="row.payment_type === 'a9'" :disabled="a9Opening" data-testid="order-continue-a9" @click="continueA9Payment(row)" class="inline-flex items-center gap-1 rounded-md px-2 py-1 text-xs font-medium text-orange-700 hover:bg-orange-50 disabled:opacity-50 dark:text-orange-300 dark:hover:bg-orange-900/20">
              <Icon name="clock" size="sm" />
              <span>{{ a9Opening ? '加载中…' : '查询 A9 订单' }}</span>
            </button>
            <button v-if="row.status === 'PENDING' && row.payment_type !== 'a9'" @click="handleCancel(row.id)" class="inline-flex items-center gap-1 rounded-md px-2 py-1 text-xs font-medium text-yellow-600 hover:bg-yellow-50 dark:text-yellow-400 dark:hover:bg-yellow-900/20">
              <Icon name="x" size="sm" />
              <span>{{ t('payment.orders.cancel') }}</span>
            </button>
          </div>
        </template>
      </OrderTable>

      <!-- Pagination -->
      <Pagination
        v-if="pagination.total > 0"
        :page="pagination.page"
        :total="pagination.total"
        :page-size="pagination.page_size"
        @update:page="handlePageChange"
        @update:pageSize="handlePageSizeChange"
      />
    </div>

    <A9PaymentDialog
      :show="a9Dialog.open"
      :invoice="a9Dialog.invoice"
      @close="closeA9Dialog"
      @paid="onA9Paid"
      @refresh="fetchOrders"
    />

    <!-- Cancel Confirm Dialog -->
    <BaseDialog :show="!!cancelTargetId" :title="t('payment.orders.cancel')" width="narrow" @close="cancelTargetId = null">
      <p class="text-sm text-gray-600 dark:text-gray-300">{{ t('payment.confirmCancel') }}</p>
      <template #footer>
        <div class="flex justify-end gap-3">
          <button class="btn btn-secondary" @click="cancelTargetId = null">{{ t('common.cancel') }}</button>
          <button class="btn btn-danger" :disabled="actionLoading" @click="confirmCancel">{{ actionLoading ? t('common.processing') : t('payment.orders.cancel') }}</button>
        </div>
      </template>
    </BaseDialog>

  </AppLayout>
</template>

<script setup lang="ts">
import { ref, reactive, computed, onMounted } from 'vue'
import { useI18n } from 'vue-i18n'
import { useRouter } from 'vue-router'
import { useAppStore } from '@/stores'
import { paymentAPI } from '@/api/payment'
import { a9API, type A9PaymentView } from '@/api/a9'
import { extractI18nErrorMessage } from '@/utils/apiError'
import type { PaymentOrder } from '@/types/payment'
import AppLayout from '@/components/layout/AppLayout.vue'
import Pagination from '@/components/common/Pagination.vue'
import BaseDialog from '@/components/common/BaseDialog.vue'
import Select from '@/components/common/Select.vue'
import Icon from '@/components/icons/Icon.vue'
import OrderTable from '@/components/payment/OrderTable.vue'
import { capturePaymentSession } from '@/api/authSession'
import { matchesOrder } from '@/components/shop/a9PaymentSafety'
import A9PaymentDialog from '@/components/shop/A9PaymentDialog.vue'

const { t } = useI18n()
const router = useRouter()
const appStore = useAppStore()

const loading = ref(false)
const actionLoading = ref(false)
const orders = ref<PaymentOrder[]>([])
const currentFilter = ref('')
const cancelTargetId = ref<number | null>(null)
const a9Opening = ref(false)
const a9Dialog = reactive<{ open: boolean; invoice: A9PaymentView | null }>({ open: false, invoice: null })
const pagination = reactive({ page: 1, page_size: 20, total: 0 })

const statusFilters = computed(() => [
  { value: '', label: t('common.all') },
  { value: 'PENDING', label: t('payment.status.pending') },
  { value: 'COMPLETED', label: t('payment.status.completed') },
  { value: 'FAILED', label: t('payment.status.failed') },
  { value: 'REFUNDED', label: t('payment.status.refunded') },
])

async function fetchOrders() {
  loading.value = true
  try {
    const res = await paymentAPI.getMyOrders({
      page: pagination.page,
      page_size: pagination.page_size,
      status: currentFilter.value || undefined,
    })
    orders.value = res.data.items || []
    pagination.total = res.data.total || 0
  } catch (err: unknown) {
    appStore.showError(extractI18nErrorMessage(err, t, 'payment.errors', t('common.error')))
  } finally {
    loading.value = false
  }
}

function handlePageChange(page: number) { pagination.page = page; fetchOrders() }
function handlePageSizeChange(size: number) { pagination.page_size = size; pagination.page = 1; fetchOrders() }

function handleCancel(orderId: number) { cancelTargetId.value = orderId }

async function continueA9Payment(order: PaymentOrder) {
  if (a9Opening.value) return
  const sameSession = capturePaymentSession()
  const changed = '登录状态已变化，请刷新后再查询本人订单。'
  if (!sameSession()) {
    appStore.showError(changed)
    return
  }
  a9Opening.value = true
  try {
    if (!order.out_trade_no) {
      appStore.showError('订单缺少支付单号，暂时无法恢复 A9 支付')
      return
    }
    const res = await a9API.getPaymentForOrder(order.id)
    if (!sameSession()) {
      appStore.showError(changed)
      return
    }
    if (!matchesOrder(res.data, order.order_type, order.id, order.out_trade_no)) {
      appStore.showError('A9 订单信息不一致，请联系客服核对。')
      return
    }
    // A terminal business order must remain query-only even on a conflicting pending invoice.
    a9Dialog.invoice = order.status === 'PENDING' ? res.data : { ...res.data, wallet_attempted: true }
    a9Dialog.open = true
  } catch (err: unknown) {
    appStore.showError(sameSession() ? extractI18nErrorMessage(err, t, 'payment.errors', '加载 A9 支付信息失败') : changed)
  } finally {
    a9Opening.value = false
  }
}

function onA9Paid() {
  appStore.showSuccess('A9 支付已确认，权益正在到账')
  void fetchOrders()
}

function closeA9Dialog() {
  a9Dialog.open = false
  a9Dialog.invoice = null
  void fetchOrders()
}

async function confirmCancel() {
  if (!cancelTargetId.value) return
  actionLoading.value = true
  try {
    await paymentAPI.cancelOrder(cancelTargetId.value)
    appStore.showSuccess(t('common.success'))
    cancelTargetId.value = null
    await fetchOrders()
  } catch (err: unknown) {
    appStore.showError(extractI18nErrorMessage(err, t, 'payment.errors', t('common.error')))
  } finally {
    actionLoading.value = false
  }
}

onMounted(() => fetchOrders())
</script>
