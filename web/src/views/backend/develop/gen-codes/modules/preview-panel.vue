<!-- +----------------------------------------------------------------------
  | XYGo Admin [ Vue3 + GoFrame 企业级中后台管理系统 ]
  +----------------------------------------------------------------------
  | Copyright (c) 2026 大连星韵网络科技有限公司 All rights reserved.
  +----------------------------------------------------------------------
  | Licensed ( https://opensource.org/licenses/MIT )
  +----------------------------------------------------------------------
  | Author: 喜羊羊 <751300685@qq.com>
  +---------------------------------------------------------------------- -->
<!-- 代码预览面板 -->
<template>
  <div class="preview-panel">
    <!-- 操作栏 -->
    <div class="preview-actions">
      <ElButton type="primary" @click="handlePreview" :loading="previewLoading">
        <ArtSvgIcon icon="ri:eye-line" class="text-sm mr-1.5" />
        预览代码
      </ElButton>
      <ElButton type="success" @click="handleBuild" :loading="buildLoading" :disabled="!previewFiles.length">
        <ArtSvgIcon icon="ri:rocket-line" class="text-sm mr-1.5" />
        {{ buildStatusText || '执行生成' }}
      </ElButton>
    </div>

    <!-- 预览内容 -->
    <div v-if="previewFiles.length" class="preview-content">
      <ElTabs v-model="activeTab" type="border-card" class="preview-tabs">
        <ElTabPane
          v-for="file in previewFiles"
          :key="file.path"
          :label="getFileName(file.path)"
          :name="file.path"
        >
          <div class="file-path-bar">
            <ArtSvgIcon icon="ri:file-code-line" class="text-sm mr-1.5" />
            <span>{{ file.path }}</span>
            <ElButton size="small" text class="ml-auto" @click="copyCode(file.content)">
              <ArtSvgIcon icon="ri:file-copy-line" class="text-sm mr-1" />
              复制
            </ElButton>
          </div>
          <div class="code-block">
            <pre><code>{{ file.content }}</code></pre>
          </div>
        </ElTabPane>
      </ElTabs>
    </div>

    <!-- 空状态 -->
    <div v-else class="preview-empty">
      <ArtSvgIcon icon="ri:code-s-slash-line" class="text-5xl" style="color: var(--el-text-color-placeholder)" />
      <p>点击"预览代码"按钮查看将要生成的文件</p>
    </div>
  </div>
</template>

<script setup lang="ts">
  import { fetchGenCodesPreview, fetchGenCodesBuild, fetchGenCodesEdit, fetchGenCodesPublishFrontend, fetchGenCodesRuntime } from '@/api/backend/develop/genCodes'
  import { ElNotification } from 'element-plus'
  import ArtSvgIcon from '@/components/core/base/art-svg-icon/index.vue'
  import { useClipboard } from '@vueuse/core'

  const props = defineProps<{ formData: any }>()
  const emit = defineEmits<{ (e: 'generated'): void }>()

  const previewLoading = ref(false)
  const buildLoading = ref(false)
  const previewFiles = ref<any[]>([])
  const activeTab = ref('')

  /** 暴露给父组件的刷新方法 */
  const refresh = () => handlePreview()
  defineExpose({ refresh })

  const { copy } = useClipboard()

  const getFileName = (path: string) => path.split('/').pop() || path

  const copyCode = async (content: string) => {
    try {
      await copy(content)
      ElMessage.success('已复制到剪贴板')
    } catch {
      ElMessage.error('复制失败')
    }
  }

  const handlePreview = async () => {
    previewLoading.value = true
    try {
      const res = await fetchGenCodesPreview(props.formData)
      previewFiles.value = res.files || []
      if (previewFiles.value.length) {
        activeTab.value = previewFiles.value[0].path
      }
    } catch (e) {
      console.error('预览失败:', e)
    } finally {
      previewLoading.value = false
    }
  }

  const buildStatusText = ref('')

  const RESTART_WAIT_SECONDS = 120

  /** 读取后端进程标识；后端不可达（正在换进程）时返回空串 */
  const readBootId = async (): Promise<string> => {
    try {
      const res = await fetchGenCodesRuntime()
      return res?.bootId || ''
    } catch {
      return ''
    }
  }

  // 等后端换成新进程：进程标识变了，并且连续两次读到同一个新标识才算就绪。
  // 不靠「接口断了又通」判断：换进程只有一秒左右，轮询可能错过；编译失败时旧进程又一直能通。
  const waitForRestart = async (oldBootId: string): Promise<boolean> => {
    let candidate = ''
    for (let i = 0; i < RESTART_WAIT_SECONDS; i++) {
      buildStatusText.value = `等待后端编译并重启... ${i + 1}s`
      await new Promise(r => setTimeout(r, 1000))
      const id = await readBootId()
      if (!id || id === oldBootId) {
        candidate = ''
        continue
      }
      if (id === candidate) return true
      candidate = id
    }
    return false
  }

  const failBuild = (message: string) => {
    ElNotification({ title: '生成未完成', message, type: 'error', duration: 8000 })
    buildStatusText.value = ''
  }

  const handleBuild = async () => {
    buildLoading.value = true
    try {
      // 1. 保存配置
      buildStatusText.value = '保存配置...'
      await fetchGenCodesEdit(props.formData)

      // 2. 记下当前后端进程标识，生成后据此判断是否已经换成新进程
      const oldBootId = await readBootId()
      if (!oldBootId) {
        failBuild('读取不到后端运行状态，请确认后端已启动后再生成。')
        return
      }

      // 3. 生成代码（后端文件写入项目目录，前端文件先挂起，不触发 Vite 刷新）
      buildStatusText.value = '生成后端代码...'
      try {
        await fetchGenCodesBuild(props.formData)
      } catch {
        // 具体原因已由请求层提示
        buildStatusText.value = ''
        return
      }

      // 4. 等后端基于完整文件编译并换成新进程。编译失败时旧进程不会退出，这里等到超时并停住。
      if (!(await waitForRestart(oldBootId))) {
        failBuild('后端没有重新启动，页面不会刷新。请查看运行后端的控制台里的编译错误。')
        return
      }

      // 5. 新进程就绪后才发布前端：写文件会让 Vite 整页刷新，此时接口已经可用。
      buildStatusText.value = '发布前端文件...'
      try {
        await fetchGenCodesPublishFrontend()
      } catch {
        failBuild('后端已经重启，但前端文件没有发布成功。')
        return
      }

      ElNotification({ title: '生成成功', message: '代码已生成，页面即将刷新...', type: 'success', duration: 2000 })
      buildStatusText.value = ''
      emit('generated')

      // 等 Vite 处理完文件变更再刷新，拿到新页面的路由。
      await new Promise(r => setTimeout(r, 1500))
      window.location.reload()
    } catch (e) {
      console.error('生成失败:', e)
      ElMessage.error('生成失败')
      buildStatusText.value = ''
    } finally {
      buildLoading.value = false
    }
  }
</script> 

<style scoped>
  @reference '@styles/core/tailwind.css';

  .preview-actions {
    display: flex;
    gap: 12px;
    margin-bottom: 16px;
  }

  .preview-tabs {
    border-radius: calc(var(--custom-radius) / 2 + 2px);
    overflow: hidden;
  }

  .file-path-bar {
    display: flex;
    align-items: center;
    padding: 8px 14px;
    font-size: 12px;
    color: var(--el-text-color-secondary);
    background: var(--el-fill-color-lighter);
    border-radius: calc(var(--custom-radius) / 2) calc(var(--custom-radius) / 2) 0 0;
    margin-bottom: 0;
  }

  .code-block {
    background: #1e1e2e;
    border-radius: 0 0 calc(var(--custom-radius) / 2) calc(var(--custom-radius) / 2);
    overflow: auto;
    max-height: 460px;
  }

  .code-block pre {
    margin: 0;
    padding: 16px 20px;
    font-size: 13px;
    line-height: 1.6;
    color: #cdd6f4;
    font-family: 'JetBrains Mono', 'Fira Code', 'Menlo', 'Monaco', 'Consolas', monospace;
    white-space: pre;
    tab-size: 4;
  }

  .preview-empty {
    display: flex;
    flex-direction: column;
    align-items: center;
    justify-content: center;
    padding: 80px 0;
    color: var(--el-text-color-placeholder);
  }

  .preview-empty p {
    margin-top: 16px;
    font-size: 14px;
  }
</style>
