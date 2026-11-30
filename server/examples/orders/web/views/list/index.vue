<template>
  <div class="orders-page">
    <ElCard shadow="never">
      <template #header><strong>订单问答</strong></template>
      <form class="ask-form" @submit.prevent="ask">
        <ElInput v-model="question" maxlength="1000" aria-label="订单问题" />
        <ElButton
          native-type="submit"
          type="primary"
          :loading="asking"
          :disabled="!question.trim()"
        >
          提问
        </ElButton>
      </form>
      <p v-if="askError" role="alert">{{ askError }}</p>
      <div v-if="answer" aria-live="polite">
        <p v-if="!answer.results.length"
          >本次未获取统计结果。可以询问昨天支付成功或当前待发货的订单数。</p
        >
        <div v-for="(result, i) in answer.results" :key="i" class="metric">
          <span v-if="result.error" role="alert"
            >{{ toolLabels[result.name] || '订单统计' }}查询失败：{{ result.error }}</span
          >
          <template v-else-if="isMetric(result.data)">
            <span
              >{{ result.data.label }} <strong>{{ result.data.count }} 单</strong></span
            >
            <small>{{ period(result.data) }}</small>
            <ElButton size="small" link type="primary" @click="showOrders(result.data.filter)"
              >查看订单</ElButton
            >
          </template>
          <span v-else role="alert">未获取可核对的订单统计，请重试。</span>
        </div>
      </div>
    </ElCard>
    <ElCard shadow="never">
      <template #header><strong>示例订单</strong></template>
      <ElRadioGroup v-model="filter" @change="loadList">
        <ElRadioButton value="all">全部</ElRadioButton>
        <ElRadioButton value="paid_yesterday">昨天支付成功</ElRadioButton>
        <ElRadioButton value="awaiting_shipment">当前待发货</ElRadioButton>
      </ElRadioGroup>
      <p v-if="listError" role="alert">
        {{ listError }} <ElButton link @click="loadList">重试</ElButton>
      </p>
      <p v-if="list">
        {{ list.shops.map(shopName).join('、') }} · {{ list.count }} 单 ·
        {{ period(list) }}
      </p>
      <ElTable v-loading="loading" :data="list?.list || []" row-key="orderNo" empty-text="暂无订单">
        <ElTableColumn prop="orderNo" label="订单号" />
        <ElTableColumn label="门店"
          ><template #default="{ row }">{{ shopName(row.shop) }}</template></ElTableColumn
        >
        <ElTableColumn label="当前状态"
          ><template #default="{ row }">{{ statuses[row.status] }}</template></ElTableColumn
        >
        <ElTableColumn label="支付时间（北京时间）" min-width="190">
          <template #default="{ row }">{{
            row.paidAt ? formatTime(row.paidAt) : '未支付'
          }}</template>
        </ElTableColumn>
      </ElTable>
    </ElCard>
  </div>
</template>

<script setup lang="ts">
  import { onMounted, ref } from 'vue'
  import { askAiModule, type AiAnswer } from '@/api/backend/develop/ai'
  import { adminRequest } from '@/utils/http'

  type Filter = 'all' | 'paid_yesterday' | 'awaiting_shipment'
  interface Metric {
    filter: Filter
    label: string
    shops: string[]
    count: number
    asOf: string
    from?: string
    until?: string
  }
  interface Order {
    orderNo: string
    shop: string
    status: string
    paidAt: string | null
  }
  interface List extends Metric {
    list: Order[]
  }

  const toolLabels: Record<string, string> = {
    orders_count_paid: '昨天支付成功',
    orders_count_awaiting_shipment: '当前待发货'
  }
  const shops: Record<string, string> = {
    east: '东店',
    west: '西店',
    empty: '新店'
  }
  const statuses: Record<string, string> = {
    shipped: '已发货',
    awaiting_shipment: '待发货',
    refunded: '已退款',
    partial: '部分发货',
    cancelled: '已取消'
  }
  const filter = ref<Filter>('all')
  const list = ref<List>()
  const loading = ref(false)
  const listError = ref('')
  const question = ref('昨天卖了多少单？现在还有多少单待发货？')
  const answer = ref<AiAnswer>()
  const asking = ref(false)
  const askError = ref('')
  let listRequest = 0

  const clock = new Intl.DateTimeFormat('zh-CN', {
    timeZone: 'Asia/Shanghai',
    year: 'numeric',
    month: '2-digit',
    day: '2-digit',
    hour: '2-digit',
    minute: '2-digit',
    second: '2-digit',
    hour12: false
  })
  const formatTime = (value: string) => clock.format(new Date(value))
  const shopName = (key: string) => shops[key] || key
  function isMetric(value: unknown): value is Metric {
    if (!value || typeof value !== 'object') return false
    const m = value as Partial<Metric>
    return (
      (m.filter === 'paid_yesterday' || m.filter === 'awaiting_shipment') &&
      typeof m.count === 'number' &&
      typeof m.asOf === 'string' &&
      typeof m.label === 'string'
    )
  }
  const period = (m: Metric) =>
    m.from && m.until
      ? `北京时间 ${formatTime(m.from)} 至 ${formatTime(m.until)} 前`
      : `截至北京时间 ${formatTime(m.asOf)}`

  async function loadList() {
    const current = ++listRequest
    loading.value = true
    list.value = undefined
    listError.value = ''
    try {
      const data = await adminRequest.get<List>({
        url: '/orders/order/list',
        params: { filter: filter.value }
      })
      if (current === listRequest) list.value = data
    } catch {
      if (current === listRequest) listError.value = '订单列表加载失败。'
    } finally {
      if (current === listRequest) loading.value = false
    }
  }
  function showOrders(value: Filter) {
    filter.value = value
    void loadList()
  }
  async function ask() {
    if (asking.value || !question.value.trim()) return
    asking.value = true
    answer.value = undefined
    askError.value = ''
    try {
      answer.value = await askAiModule('orders', question.value.trim())
    } catch (error) {
      askError.value =
        error instanceof Error ? error.message : '问答请求失败，请检查问答权限和模型连接后重试。'
    } finally {
      asking.value = false
    }
  }
  onMounted(loadList)
</script>

<style scoped>
  .orders-page {
    display: grid;
    gap: 16px;
  }
  .ask-form,
  .metric {
    display: flex;
    align-items: center;
    gap: 12px;
  }
  .metric {
    flex-wrap: wrap;
  }
  p {
    margin: 12px 0;
  }
</style>
