<template>
  <ElResult v-if="!isSuper" icon="warning" title="仅超级管理员可配置 AI 引擎" />
  <div v-else class="ai-settings">
    <ElCard shadow="never">
      <template #header><h2>模型连接</h2></template>
      <ElForm v-loading="loadingConfig" label-position="top" :disabled="busy || !saved">
        <ElFormItem label="启用 AI 引擎">
          <ElSwitch v-model="form.enabled" />
        </ElFormItem>
        <ElFormItem label="服务地址">
          <ElInput v-model.trim="form.baseUrl" placeholder="https://api.example.com/v1" />
          <span class="field-help"
            >填写兼容接口的基础地址，省略 /chat/completions。也可使用本机 HTTP 服务。</span
          >
        </ElFormItem>
        <ElFormItem label="模型名称">
          <ElInput v-model.trim="form.model" placeholder="填写服务商提供的模型 ID" />
        </ElFormItem>
        <ElFormItem label="API 密钥">
          <ElInput
            v-model="form.apiKey"
            type="password"
            autocomplete="new-password"
            :disabled="form.clearApiKey"
            :placeholder="
              saved?.hasApiKey ? '已设置，留空保留现有密钥' : '可选，按模型服务要求填写'
            "
          />
          <ElCheckbox v-if="saved?.hasApiKey" v-model="form.clearApiKey" @change="form.apiKey = ''">
            保存时清除现有密钥
          </ElCheckbox>
          <span v-if="needsNewKey" class="field-help"
            >更改服务地址时，请输入新密钥或勾选清除现有密钥。</span
          >
        </ElFormItem>
        <ElFormItem label="超时时间（秒）">
          <ElInputNumber v-model="form.timeoutSeconds" :min="1" :max="180" :precision="0" />
        </ElFormItem>
      </ElForm>
      <div class="actions">
        <ElButton
          type="primary"
          :loading="saving"
          :disabled="!saved || busy || needsNewKey"
          @click="save"
        >
          保存配置
        </ElButton>
        <ElButton :loading="probing" :disabled="!saved?.enabled || busy || dirty" @click="probe">
          测试工具调用
        </ElButton>
        <ElButton v-if="!saved && !loadingConfig" @click="loadConfig">重新加载配置</ElButton>
        <span v-if="dirty" class="field-help">保存后可测试当前配置。</span>
        <span v-else-if="saved && !saved.enabled" class="field-help"
          >启用并保存后可测试工具调用。</span
        >
      </div>
      <ElAlert v-if="configError" type="error" :title="configError" :closable="false" show-icon />
      <ElAlert
        v-if="probeMessage && !dirty"
        :type="probeOK ? 'success' : 'error'"
        :title="probeMessage"
        :closable="false"
        show-icon
      />
    </ElCard>
    <ElCard shadow="never">
      <template #header>
        <div class="section-heading">
          <h2>模块试问</h2>
          <ElButton text :loading="loadingModules" :disabled="asking" @click="loadModules"
            >刷新模块</ElButton
          >
        </div>
      </template>
      <ElAlert v-if="moduleError" type="error" :title="moduleError" :closable="false" show-icon />
      <p v-else-if="!modules.length" class="field-help">
        {{
          loadingModules
            ? '正在加载模块…'
            : '暂无可用模块。请先安装或启用已注册 AI 工具的业务模块。'
        }}
      </p>
      <ElForm v-else label-position="top" :disabled="asking || loadingModules">
        <ElFormItem label="业务模块">
          <ElSelect v-model="selectedModule" filterable @change="resetAnswer">
            <ElOption v-for="item in modules" :key="item" :label="item" :value="item" />
          </ElSelect>
        </ElFormItem>
        <ElFormItem label="问题">
          <ElInput
            v-model="question"
            type="textarea"
            :rows="3"
            :maxlength="4000"
            placeholder="输入要向该模块查询的业务问题"
          />
        </ElFormItem>
        <ElButton type="primary" :loading="asking" :disabled="!canAsk" @click="ask">提问</ElButton>
        <span v-if="saved && !saved.enabled" class="field-help">请先启用 AI 引擎并保存配置。</span>
      </ElForm>
      <ElAlert v-if="askError" type="error" :title="askError" :closable="false" show-icon />
      <div v-if="answer" class="answer" aria-live="polite">
        <h3>回答</h3>
        <p>{{ answer.text }}</p>
        <details v-if="answer.results?.length">
          <summary>查看工具结果（{{ answer.results.length }}）</summary>
          <div v-for="(result, index) in answer.results" :key="index" class="tool-result">
            <strong>{{ result.name }}</strong>
            <ElAlert v-if="result.error" type="error" :title="result.error" :closable="false" />
            <pre v-else>{{ JSON.stringify(result.data, null, 2) }}</pre>
          </div>
        </details>
      </div>
    </ElCard>
  </div>
</template>

<script setup lang="ts">
  import { computed, onMounted, reactive, ref } from 'vue'
  import { ElMessage } from 'element-plus'
  import { useUserStore } from '@/store/modules/user'
  import {
    askAiModule,
    fetchAiConfig,
    fetchAiModules,
    probeAiConnection,
    saveAiConfig,
    type AiAnswer,
    type AiConfig
  } from '@/api/backend/develop/ai'

  defineOptions({ name: 'AiEngine' })
  const userStore = useUserStore()
  const isSuper = computed(() => !!userStore.info?.isSuper)
  const saved = ref<AiConfig>()
  const form = reactive({
    enabled: false,
    baseUrl: '',
    model: '',
    timeoutSeconds: 60,
    apiKey: '',
    clearApiKey: false
  })
  const loadingConfig = ref(false)
  const saving = ref(false)
  const probing = ref(false)
  const configError = ref('')
  const probeMessage = ref('')
  const probeOK = ref(false)
  const modules = ref<string[]>([])
  const loadingModules = ref(false)
  const moduleError = ref('')
  const selectedModule = ref('')
  const question = ref('')
  const asking = ref(false)
  const answer = ref<AiAnswer>()
  const askError = ref('')
  const busy = computed(() => loadingConfig.value || saving.value || probing.value || asking.value)
  const needsNewKey = computed(
    () =>
      !!saved.value?.hasApiKey &&
      form.baseUrl.replace(/\/+$/, '') !== saved.value.baseUrl &&
      !form.apiKey.trim() &&
      !form.clearApiKey
  )
  const dirty = computed(() => {
    const config = saved.value
    return (
      !!config &&
      (form.enabled !== config.enabled ||
        form.baseUrl !== config.baseUrl ||
        form.model !== config.model ||
        form.timeoutSeconds !== config.timeoutSeconds ||
        !!form.apiKey ||
        form.clearApiKey)
    )
  })
  const canAsk = computed(
    () => !!saved.value?.enabled && !busy.value && !!selectedModule.value && !!question.value.trim()
  )

  function message(error: unknown, fallback: string) {
    return error instanceof Error && error.message ? error.message : fallback
  }

  async function loadConfig() {
    loadingConfig.value = true
    configError.value = ''
    try {
      const config = await fetchAiConfig()
      saved.value = config
      Object.assign(form, {
        enabled: config.enabled,
        baseUrl: config.baseUrl,
        model: config.model,
        timeoutSeconds: config.timeoutSeconds,
        apiKey: '',
        clearApiKey: false
      })
    } catch (error) {
      saved.value = undefined
      configError.value = message(error, '模型配置加载失败')
    } finally {
      loadingConfig.value = false
    }
  }

  async function save() {
    saving.value = true
    configError.value = ''
    probeMessage.value = ''
    try {
      await saveAiConfig({ ...form })
      form.apiKey = ''
      form.clearApiKey = false
      ElMessage.success('模型配置已保存')
      await loadConfig()
    } catch (error) {
      configError.value = message(error, '模型配置保存失败')
    } finally {
      saving.value = false
    }
  }

  async function probe() {
    probing.value = true
    probeMessage.value = ''
    try {
      await probeAiConnection()
      probeOK.value = true
      probeMessage.value = '连接成功，模型已完成工具调用往返。'
    } catch (error) {
      probeOK.value = false
      probeMessage.value = message(error, '工具调用测试失败')
    } finally {
      probing.value = false
    }
  }

  function resetAnswer() {
    answer.value = undefined
    askError.value = ''
  }

  async function loadModules() {
    loadingModules.value = true
    moduleError.value = ''
    try {
      const result = await fetchAiModules()
      modules.value = result.modules || []
    } catch (error) {
      modules.value = []
      moduleError.value = message(error, '模块加载失败，请重试')
    } finally {
      if (!modules.value.includes(selectedModule.value)) {
        selectedModule.value = modules.value[0] || ''
        resetAnswer()
      }
      loadingModules.value = false
    }
  }

  async function ask() {
    if (!canAsk.value) return
    asking.value = true
    resetAnswer()
    try {
      answer.value = await askAiModule(selectedModule.value, question.value.trim())
    } catch (error) {
      askError.value = message(error, '查询失败，请重试')
    } finally {
      asking.value = false
    }
  }

  onMounted(() => {
    if (isSuper.value) {
      void loadConfig()
      void loadModules()
    }
  })
</script>

<style scoped>
  .ai-settings {
    display: grid;
    gap: 16px;
  }

  h2,
  h3,
  p {
    margin: 0;
  }

  h2 {
    font-size: 17px;
  }

  h3 {
    font-size: 15px;
  }

  .el-form {
    max-width: 680px;
  }

  .field-help {
    font-size: 13px;
    line-height: 1.6;
    color: var(--el-text-color-secondary);
  }

  .actions,
  .section-heading {
    display: flex;
    flex-wrap: wrap;
    gap: 8px;
    align-items: center;
  }

  .actions .el-button {
    margin-left: 0;
  }

  .section-heading {
    justify-content: space-between;
  }

  .el-alert,
  .answer,
  .tool-result {
    margin-top: 12px;
  }

  .answer p,
  pre {
    overflow-wrap: anywhere;
    white-space: pre-wrap;
  }

  .answer p {
    margin: 8px 0 12px;
  }

  summary {
    color: var(--el-color-primary);
    cursor: pointer;
  }
</style>
