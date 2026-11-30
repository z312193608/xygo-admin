import { adminRequest } from '@/utils/http'

interface ModelConnection {
  enabled: boolean
  baseUrl: string
  model: string
  timeoutSeconds: number
}

export interface AiConfig extends ModelConnection {
  hasApiKey: boolean
}

interface AiConfigInput extends ModelConnection {
  apiKey: string
  clearApiKey: boolean
}

export interface AiAnswer {
  text: string
  results: { name: string; data?: unknown; error?: string }[]
}

// Allow the server's configured model deadline (up to 180 seconds) to expire first.
const modelTimeout = 190_000

export function fetchAiConfig() {
  return adminRequest.get<AiConfig>({ url: '/ai/config', showErrorMessage: false })
}

export function saveAiConfig(params: AiConfigInput) {
  return adminRequest.post<void>({ url: '/ai/config/save', params, showErrorMessage: false })
}

export function probeAiConnection() {
  return adminRequest.post<void>({
    url: '/ai/probe',
    timeout: modelTimeout,
    showErrorMessage: false
  })
}

export function fetchAiModules() {
  return adminRequest.get<{ modules: string[] }>({ url: '/ai/modules', showErrorMessage: false })
}

export function askAiModule(module: string, question: string) {
  return adminRequest.post<AiAnswer>({
    url: '/ai/ask',
    params: { module, question },
    timeout: modelTimeout,
    showErrorMessage: false
  })
}
