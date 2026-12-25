/**
 * Single source of truth for the public API landing page and the in-site docs.
 * Only clients and endpoints described by this repository are included here.
 */

export const DEFAULT_API_ORIGIN = 'https://api.3api.shop'
export const PLACEHOLDER_API_KEY = 'YOUR_API_KEY'
export const PLACEHOLDER_MODEL = 'YOUR_MODEL_ID'

export interface ApiDocSnippet {
  id: string
  label: string
  language: 'bash' | 'json' | 'toml' | 'python'
  code: string
  hint?: string
}

export interface ApiClientGuide {
  id: string
  name: string
  monogram: string
  protocol: string
  summary: string
  baseLabel: string
  baseUrl: string
  baseCopyable: boolean
  modelHint: string
  steps: string[]
  snippets: ApiDocSnippet[]
}

interface RawApiClientGuide extends Omit<ApiClientGuide, 'baseUrl' | 'snippets'> {
  baseTemplate: string
  snippets: Array<Omit<ApiDocSnippet, 'code'> & { code: string }>
}

export interface ApiDocEndpoint {
  method: 'GET' | 'POST'
  path: string
  title: string
  description: string
}

export interface ApiDocFaq {
  question: string
  answer: string
}

/** Normalizes the public API origin. A trailing /v1 is removed for Claude clients. */
export function normalizeApiOrigin(input?: string | null): string {
  const fallback = DEFAULT_API_ORIGIN
  const raw = typeof input === 'string' ? input.trim() : ''
  if (!raw) return fallback
  try {
    const parsed = new URL(raw)
    const path = parsed.pathname.replace(/\/+$/, '').replace(/\/v1$/i, '')
    return `${parsed.origin}${path}`.replace(/\/+$/, '')
  } catch {
    return fallback
  }
}

export function openAiBaseUrl(apiOrigin: string): string {
  return `${normalizeApiOrigin(apiOrigin)}/v1`
}

function fillTokens(template: string, origin: string): string {
  const vars: Record<string, string> = {
    API_ORIGIN: origin,
    OPENAI_BASE: openAiBaseUrl(origin),
    API_KEY: PLACEHOLDER_API_KEY,
    MODEL: PLACEHOLDER_MODEL,
  }
  return template.replace(/\{\{([A-Z_]+)\}\}/g, (match, key: string) => vars[key] ?? match)
}

const RAW_CLIENTS: RawApiClientGuide[] = [
  {
    id: 'claude-code',
    name: 'Claude Code',
    monogram: 'CC',
    protocol: 'Anthropic Messages',
    summary: '在终端使用 Claude Code，把 Anthropic Base URL 和认证 Token 指向 3API。',
    baseLabel: 'ANTHROPIC_BASE_URL',
    baseTemplate: '{{API_ORIGIN}}',
    baseCopyable: true,
    modelHint: '模型 ID 以控制台或 GET /v1/models 的可用列表为准。',
    steps: [
      '登录 3API 控制台，在「API 密钥」创建密钥，并确认所属分组有可用模型。',
      '设置 ANTHROPIC_BASE_URL 与 ANTHROPIC_AUTH_TOKEN；密钥只保存在本机环境或可信的密钥管理工具中（完整配置见文档）。',
      '启动 Claude Code 发起一个小任务，确认流式输出、工具调用和请求记录正常。',
    ],
    snippets: [
      {
        id: 'shell',
        label: 'macOS / Linux 环境变量',
        language: 'bash',
        code: 'export ANTHROPIC_BASE_URL="{{API_ORIGIN}}"\nexport ANTHROPIC_AUTH_TOKEN="{{API_KEY}}"\nexport CLAUDE_CODE_DISABLE_NONESSENTIAL_TRAFFIC=1\nexport CLAUDE_CODE_ATTRIBUTION_HEADER=0',
      },
      {
        id: 'settings',
        label: '~/.claude/settings.json',
        language: 'json',
        code: '{\n  "env": {\n    "ANTHROPIC_BASE_URL": "{{API_ORIGIN}}",\n    "ANTHROPIC_AUTH_TOKEN": "{{API_KEY}}",\n    "CLAUDE_CODE_DISABLE_NONESSENTIAL_TRAFFIC": "1",\n    "CLAUDE_CODE_ATTRIBUTION_HEADER": "0"\n  }\n}',
      },
    ],
  },
  {
    id: 'codex',
    name: 'Codex',
    monogram: 'CX',
    protocol: 'OpenAI Responses',
    summary: 'Codex CLI 可通过 API Key 接入 3API 的 Responses 兼容端点。',
    baseLabel: 'base_url',
    baseTemplate: '{{OPENAI_BASE}}',
    baseCopyable: true,
    modelHint: '将 model 替换为当前分组可用的模型 ID。',
    steps: [
      '创建 3API API Key，并确认所在分组有可用的 Responses 兼容模型。',
      '编辑 ~/.codex/config.toml，将 base_url 指向 3API、wire_api 设为 responses，并替换为实际模型 ID（完整配置见文档）。',
      '在 ~/.codex/auth.json 中保存密钥，重启 Codex 后用一个小请求验证。',
    ],
    snippets: [
      {
        id: 'config',
        label: '~/.codex/config.toml',
        language: 'toml',
        code: 'model_provider = "OpenAI"\nmodel = "{{MODEL}}"\nmodel_reasoning_effort = "high"\n\n[model_providers.OpenAI]\nname = "OpenAI"\nbase_url = "{{OPENAI_BASE}}"\nwire_api = "responses"\nrequires_openai_auth = true',
      },
      {
        id: 'auth',
        label: '~/.codex/auth.json',
        language: 'json',
        code: '{\n  "OPENAI_API_KEY": "{{API_KEY}}"\n}',
      },
    ],
  },
  {
    id: 'opencode',
    name: 'OpenCode',
    monogram: 'OC',
    protocol: 'OpenAI-compatible',
    summary: '在 OpenCode 中增加一个自定义 Provider，把模型调用指向 3API。',
    baseLabel: 'options.baseURL',
    baseTemplate: '{{OPENAI_BASE}}',
    baseCopyable: true,
    modelHint: 'models 下的键名必须是控制台实际可用模型 ID。',
    steps: [
      '创建 3API API Key，并确认分组可用模型 ID。',
      '在项目或用户级 opencode.json 中增加 3API Provider，将 baseURL 指向 /v1 并使用 API Key（完整配置见文档）。',
      '启动 OpenCode 并选择该 Provider；也可以从控制台「API 密钥 → 使用密钥」复制对应平台的生成配置。',
    ],
    snippets: [
      {
        id: 'config',
        label: 'opencode.json',
        language: 'json',
        code: '{\n  "$schema": "https://opencode.ai/config.json",\n  "provider": {\n    "3api": {\n      "npm": "@ai-sdk/openai-compatible",\n      "name": "3API",\n      "options": {\n        "baseURL": "{{OPENAI_BASE}}",\n        "apiKey": "{{API_KEY}}"\n      },\n      "models": {\n        "{{MODEL}}": { "name": "{{MODEL}}" }\n      }\n    }\n  }\n}',
      },
    ],
  },
  {
    id: 'cursor',
    name: 'Cursor',
    monogram: 'CR',
    protocol: 'OpenAI-compatible',
    summary: '支持自定义 OpenAI Base URL 的 Cursor 版本，可以通过 3API 接入可用模型。',
    baseLabel: 'OpenAI Base URL',
    baseTemplate: '{{OPENAI_BASE}}',
    baseCopyable: true,
    modelHint: '新增模型时填写控制台可用模型 ID；不同 Cursor 版本入口可能略有不同。',
    steps: [
      '创建 3API API Key，并确认所在分组有可用模型。',
      '打开 Cursor 的模型设置，配置 OpenAI API Key，并将 OpenAI Base URL 覆盖为 3API 的 /v1 地址；添加需要的模型 ID。',
      '先发送一个最小请求验证连通性，再用于项目。若当前版本不提供自定义 Base URL，请升级 Cursor 或使用本站其他兼容客户端。',
    ],
    snippets: [],
  },
  {
    id: 'chatbox',
    name: 'Chatbox',
    monogram: 'CB',
    protocol: 'OpenAI-compatible',
    summary: 'Chatbox 支持添加 OpenAI API 兼容的自定义模型提供方。',
    baseLabel: 'API Host / Base URL',
    baseTemplate: '{{OPENAI_BASE}}',
    baseCopyable: true,
    modelHint: '手动添加模型时填写控制台实际可用模型 ID。',
    steps: [
      '创建 API Key，并确认分组中有可用模型。',
      '打开 Chatbox 的模型提供方设置，选择或新增 OpenAI API 兼容提供方。',
      '填写 3API 的 API 地址、密钥与模型 ID；不同版本字段名称可能不同，保存后发送最小消息验证。',
    ],
    snippets: [],
  },
  {
    id: 'cc-switch',
    name: 'CC Switch',
    monogram: 'SW',
    protocol: 'Claude Code / Codex / Gemini',
    summary: '在 3API 控制台通过 CC Switch 导入入口，把 API Key 与配置写入对应客户端。',
    baseLabel: '配置方式',
    baseTemplate: '控制台 → API 密钥 → CC Switch 导入',
    baseCopyable: false,
    modelHint: '导入后使用当前分组已开放模型；具体客户端支持以 CC Switch 为准。',
    steps: [
      '安装并信任 CC Switch 协议处理器，登录 3API 控制台进入「API 密钥」。',
      '在目标密钥上使用 CC Switch 导入；平台不同会自动选择对应客户端配置，Antigravity 分组按提示选择目标客户端。',
      '在 CC Switch 中启用该供应商，再用对应客户端发送最小请求。若浏览器无法唤起，请检查本地协议注册与浏览器权限。',
    ],
    snippets: [],
  },
  {
    id: 'openai-sdk',
    name: 'OpenAI SDK',
    monogram: 'SDK',
    protocol: 'OpenAI-compatible',
    summary: '现有 OpenAI Python / JavaScript SDK 通常只需替换 base_url 与 API Key。',
    baseLabel: 'base_url',
    baseTemplate: '{{OPENAI_BASE}}',
    baseCopyable: true,
    modelHint: '模型 ID 从控制台或 GET /v1/models 获取；调用 /v1/responses 时使用对应 SDK 方法。',
    steps: [
      '创建 3API API Key，并确认分组可用模型。',
      '安装或更新 OpenAI SDK，设置 base_url 与 api_key；生产环境请从环境变量或密钥管理服务读取密钥。',
      '用现有业务代码或文档中的最小示例验证；如果改用 Responses API，请切换为对应客户端方法与模型。',
    ],
    snippets: [
      {
        id: 'python',
        label: 'Python · Chat Completions',
        language: 'python',
        code: 'from openai import OpenAI\n\nclient = OpenAI(\n    base_url="{{OPENAI_BASE}}",\n    api_key="{{API_KEY}}",\n)\n\nresponse = client.chat.completions.create(\n    model="{{MODEL}}",\n    messages=[{"role": "user", "content": "Hello!"}],\n)\nprint(response.choices[0].message.content)',
      },
    ],
  },
  {
    id: 'compatible-client',
    name: '兼容客户端',
    monogram: 'API',
    protocol: 'OpenAI-compatible',
    summary: '任何允许填写自定义 OpenAI Base URL 的客户端，都可以按相同三要素接入 3API。',
    baseLabel: 'OpenAI Base URL',
    baseTemplate: '{{OPENAI_BASE}}',
    baseCopyable: true,
    modelHint: '模型 ID 必须来自当前 API Key 分组的可用列表。',
    steps: [
      '准备 3API API Key 与当前分组可用的模型 ID。',
      '在客户端选择 OpenAI 兼容 / 自定义 OpenAI 类型，Base URL 优先填写 {{OPENAI_BASE}}。如果客户端会自动追加 /v1，则只填根地址 {{API_ORIGIN}}。',
      '保存后发送一个最小对话请求；若失败，先检查 Base URL 是否缺少或重复 /v1、密钥归属和模型 ID。',
    ],
    snippets: [],
  },
]

export function buildApiClientGuides(apiBaseUrl?: string | null): ApiClientGuide[] {
  const origin = normalizeApiOrigin(apiBaseUrl)
  return RAW_CLIENTS.map((raw) => {
    const { baseTemplate, snippets, ...guide } = raw
    return {
      ...guide,
      baseUrl: fillTokens(baseTemplate, origin),
      snippets: snippets.map((snippet) => ({
        ...snippet,
        code: fillTokens(snippet.code, origin),
      })),
    }
  })
}

export const API_QUICKSTART = [
  {
    num: '01',
    icon: 'key',
    title: '创建 API Key',
    description: '登录 3API 控制台，在「API 密钥」中创建独立密钥，并确认分组可用模型。',
    to: '/keys',
    requiresAuth: true,
  },
  {
    num: '02',
    icon: 'code',
    title: '配置接入',
    description: '按客户端文档填写 3API 地址、API Key 和实际可用的模型 ID。',
    to: '/docs#quickstart',
    requiresAuth: false,
  },
  {
    num: '03',
    icon: 'pulse',
    title: '查看用量',
    description: '回到控制台查看调用与 Token 用量，异常时按独立密钥定位来源。',
    to: '/usage',
    requiresAuth: true,
  },
] as const

/** Compact routes used by the lightweight routing-map component. */
export const API_ROUTING_PROTOCOLS = [
  { id: 'chat', label: 'Chat', caption: 'Completions', endpoint: '/v1/chat/completions' },
  { id: 'responses', label: 'Responses', caption: 'API', endpoint: '/v1/responses' },
  { id: 'claude', label: 'Claude', caption: 'Messages', endpoint: '/v1/messages' },
  { id: 'image', label: 'Image', caption: 'Generations', endpoint: '/v1/images/generations' },
] as const

export const API_PROTOCOL_TAGS = [
  'OpenAI 兼容',
  'Chat Completions',
  'Responses',
  'Claude Messages',
  '流式输出',
  '图像生成',
] as const

export const API_CAPABILITY_STRIP = [
  { label: 'Chat Completions', detail: '对话补全' },
  { label: 'Responses', detail: '兼容入口' },
  { label: 'Claude Messages', detail: 'Messages 协议' },
  { label: '图像生成', detail: '按分组开放' },
  { label: '按量计量', detail: '用量可查' },
] as const

export const API_ENDPOINTS: ApiDocEndpoint[] = [
  { method: 'GET', path: '/v1/models', title: '模型列表', description: '查询当前 API Key 所属分组可用的模型，以实际响应为准。' },
  { method: 'POST', path: '/v1/chat/completions', title: 'Chat Completions', description: 'OpenAI Chat Completions 兼容入口，支持流式输出。' },
  { method: 'POST', path: '/v1/responses', title: 'Responses', description: 'OpenAI Responses 兼容入口；可用能力取决于分组平台与上游。' },
  { method: 'POST', path: '/v1/messages', title: 'Claude Messages', description: 'Anthropic Messages 兼容入口，供 Claude Code 等工具调用。' },
  { method: 'GET', path: '/v1/usage', title: '密钥用量', description: '查看当前 API Key 的用量与额度信息。' },
  { method: 'POST', path: '/v1/images/generations', title: '图像生成', description: '图像生成入口；是否可用以及支持的模型取决于分组与平台。' },
]

export const API_DOC_FAQ: ApiDocFaq[] = [
  {
    question: 'Base URL 到底填根地址还是带 /v1？',
    answer: 'OpenAI 兼容客户端、SDK 的 base_url 通常填 https://api.3api.shop/v1；Claude Code 的 ANTHROPIC_BASE_URL 填根地址 https://api.3api.shop，由客户端请求 /v1/messages。若客户端会自动追加 /v1，请不要再重复填写。',
  },
  {
    question: '实际可用哪些模型和端点？',
    answer: '取决于当前 API Key 所属分组、平台和上游支持。控制台会显示分组可用模型；也可以用 Key 请求 GET /v1/models 查看实际模型列表，不要只根据示例中的模型名判断。',
  },
  {
    question: '3API 和 OpenAI、Anthropic 等官方是什么关系？',
    answer: '3API 是独立第三方 API 接入与计费服务，不是任何模型厂商的官网，也不代表获得其官方背书。接入前请根据你的合规要求评估使用场景。',
  },
  {
    question: 'API Key 能直接写在前端代码或仓库里吗？',
    answer: '不能。API Key 只应保存在服务端环境变量、本机受保护配置或密钥管理工具中。为不同客户端、项目和环境创建独立密钥，便于定位异常消耗与单独停用。',
  },
  {
    question: 'API 服务和 ChatGPT 会员代充是同一份订单吗？',
    answer: '不是。API 接入按调用用量计费；会员代充、成品号和租号属于商城服务，单独下单、交付和售后。两者的可用范围以各自页面为准。',
  },
  {
    question: '已经有一个 OpenAI API Key 的配置，迁移要改什么？',
    answer: '通常先替换 Base URL 与 API Key，再按 3API 的可用模型列表调整 model。先在测试环境验证流式输出、工具调用、超时和重试，再切换生产配置。',
  },
]
