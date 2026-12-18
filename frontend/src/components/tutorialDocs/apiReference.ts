import { tutorialExamples, type TutorialShell } from './tutorialExamples'

// Endpoint paths mirror backend/internal/server/routes/gateway.go.
// Request bodies are only shown where tutorialExamples already provides a vetted example;
// other endpoints link to their dedicated guide instead of inventing parameters.

export type ApiMethod = 'GET' | 'POST' | 'DELETE'

export interface ApiEndpoint {
  id: string
  method: ApiMethod
  path: string
  title: string
  description: string
  related?: { method: ApiMethod; path: string; note: string }[]
  example?: string
  auth?: 'bearer' | 'anthropic' | 'google'
  guide?: { label: string; href: string }
}

export interface ApiGroup {
  id: string
  title: string
  description: string
  endpoints: ApiEndpoint[]
}

export function apiReference(language: string, root: string, api: string, shell: TutorialShell): ApiGroup[] {
  const l = (zh: string, en: string) => (language === 'en' ? en : zh)
  const ex = tutorialExamples(root, api, shell)
  const powershell = shell === 'powershell'
  const geminiModels = powershell
    ? `Invoke-RestMethod -Uri '${root}/v1beta/models' -Headers @{ "x-goog-api-key" = $env:ZIPKIWI_API_KEY }`
    : `curl '${root}/v1beta/models' \\\n  -H "x-goog-api-key: $ZIPKIWI_API_KEY"`
  const guide = (zh: string, en: string, href: string) => ({ label: l(zh, en), href })

  return [
    {
      id: 'text',
      title: l('文本对话', 'Text'),
      description: l(
        '兼容 OpenAI 与 Anthropic 协议。同一路径会按密钥所在分组的平台自动路由到对应上游。',
        'OpenAI- and Anthropic-compatible. Each path is routed by the platform of the key’s group.'
      ),
      endpoints: [
        {
          id: 'models',
          method: 'GET',
          path: '/v1/models',
          title: l('模型列表', 'List models'),
          description: l(
            '返回当前密钥可调用的模型 ID。列表随密钥分组变化，调用前先用它确认精确的模型 ID。',
            'Returns the model IDs available to the key. The list depends on the key’s group.'
          ),
          related: [{ method: 'GET', path: '/v1/models/{model}', note: l('查询单个模型', 'Retrieve one model') }],
          example: ex.models,
          guide: guide('查询可用模型', 'List available models', '/tutorials?guide=api-models'),
        },
        {
          id: 'chat-completions',
          method: 'POST',
          path: '/v1/chat/completions',
          title: 'Chat Completions',
          description: l(
            '以 messages 数组发起对话，传 stream: true 时以 SSE 流式返回。大多数聊天客户端使用此接口。',
            'Chat with a messages array; set stream: true for SSE streaming. Used by most chat clients.'
          ),
          example: ex.chat,
          guide: guide('Chat Completions 教程', 'Chat Completions guide', '/tutorials?guide=api-chat'),
        },
        {
          id: 'responses',
          method: 'POST',
          path: '/v1/responses',
          title: 'Responses',
          description: l(
            'OpenAI Responses 协议，用 input 发起请求，Codex 等工具使用此协议。',
            'OpenAI Responses protocol with an input field; used by Codex and similar tools.'
          ),
          example: ex.responses,
          guide: guide('Responses 教程', 'Responses guide', '/tutorials?guide=api-responses'),
        },
        {
          id: 'messages',
          method: 'POST',
          path: '/v1/messages',
          title: 'Anthropic Messages',
          description: l(
            'Anthropic Messages 协议，需带 anthropic-version 头与 max_tokens。Claude Code 使用此协议。',
            'Anthropic Messages protocol; requires the anthropic-version header and max_tokens. Used by Claude Code.'
          ),
          related: [
            { method: 'POST', path: '/v1/messages/count_tokens', note: l('统计输入 token 数', 'Count input tokens') },
          ],
          auth: 'anthropic',
          example: ex.messages,
          guide: guide('Messages 教程', 'Messages guide', '/tutorials?guide=api-messages'),
        },
        {
          id: 'embeddings',
          method: 'POST',
          path: '/v1/embeddings',
          title: 'Embeddings',
          description: l(
            '文本向量。仅 OpenAI 平台分组可用，其他分组返回 404。',
            'Text embeddings. Only available for OpenAI-platform groups; other groups return 404.'
          ),
        },
      ],
    },
    {
      id: 'image',
      title: l('图片生成', 'Images'),
      description: l(
        '需要密钥分组、模型与通道均开放生图。模型 ID 与参数范围请以模型广场为准。',
        'Requires image access for the group, model, and channel. Check Model Plaza for IDs and parameters.'
      ),
      endpoints: [
        {
          id: 'image-generations',
          method: 'POST',
          path: '/v1/images/generations',
          title: l('文生图', 'Generate images'),
          description: l(
            '同步返回生成结果，图片位于 data 中（b64_json 或 URL）。',
            'Returns the result synchronously; images are in data as b64_json or URLs.'
          ),
          example: ex.images,
          guide: guide('图片生成与编辑', 'Image generation & editing', '/tutorials?guide=images'),
        },
        {
          id: 'image-edits',
          method: 'POST',
          path: '/v1/images/edits',
          title: l('图片编辑 / 图生图', 'Edit images'),
          description: l(
            '上传参考图与提示词，通常为 multipart/form-data。',
            'Upload reference images with a prompt, usually as multipart/form-data.'
          ),
          example: ex.imagesEdit,
          guide: guide('图片生成与编辑', 'Image generation & editing', '/tutorials?guide=images'),
        },
        {
          id: 'image-async',
          method: 'POST',
          path: '/v1/images/generations/async',
          title: l('异步生图任务', 'Async image tasks'),
          description: l(
            '提交后立即返回任务 ID，再轮询任务状态。站点未开启异步任务时返回 404。',
            'Returns a task ID immediately; poll for the result. Returns 404 when async tasks are disabled on the site.'
          ),
          related: [
            { method: 'POST', path: '/v1/images/edits/async', note: l('异步图片编辑', 'Async image edit') },
            { method: 'GET', path: '/v1/images/tasks/{task_id}', note: l('查询任务状态与结果', 'Get task status and result') },
          ],
        },
        {
          id: 'image-batches',
          method: 'POST',
          path: '/v1/images/batches',
          title: l('批量生图', 'Batch images'),
          description: l(
            '一次提交多条生图任务，后台排队处理。仅开启了批量生图的分组可用。',
            'Submit many image jobs at once for background processing. Only for groups with batch image enabled.'
          ),
          related: [
            { method: 'GET', path: '/v1/images/batches', note: l('批次列表', 'List batches') },
            { method: 'GET', path: '/v1/images/batches/models', note: l('可用于批量的模型', 'Batch-capable models') },
            { method: 'GET', path: '/v1/images/batches/{id}', note: l('批次详情', 'Batch details') },
            { method: 'GET', path: '/v1/images/batches/{id}/items', note: l('批次条目', 'Batch items') },
            { method: 'GET', path: '/v1/images/batches/{id}/download', note: l('打包下载', 'Download results') },
            { method: 'POST', path: '/v1/images/batches/{id}/cancel', note: l('取消批次', 'Cancel a batch') },
            { method: 'DELETE', path: '/v1/images/batches/{id}', note: l('删除批次记录', 'Delete the batch record') },
          ],
          guide: guide('批量生图指南', 'Batch image guide', '/batch-image'),
        },
      ],
    },
    {
      id: 'video',
      title: l('视频生成', 'Video'),
      description: l(
        '视频为异步任务：先提交，再按返回的 ID 查询状态与下载结果。具体走哪个上游由密钥分组的平台决定。',
        'Video generation is asynchronous: submit, then poll by ID and fetch the content. The upstream depends on the key’s group platform.'
      ),
      endpoints: [
        {
          id: 'videos',
          method: 'POST',
          path: '/v1/videos/generations',
          title: l('创建视频任务', 'Create a video'),
          description: l(
            'OpenAI 兼容的视频创建入口（也可用 POST /v1/videos）。',
            'OpenAI-compatible video creation (POST /v1/videos also works).'
          ),
          related: [
            { method: 'GET', path: '/v1/videos/generations/{request_id}', note: l('查询任务状态', 'Get task status') },
            { method: 'GET', path: '/v1/videos/generations/{request_id}/content', note: l('下载视频内容', 'Download the video') },
            { method: 'POST', path: '/v1/videos/edits', note: l('视频编辑', 'Edit a video') },
            { method: 'POST', path: '/v1/videos/extensions', note: l('视频延长', 'Extend a video') },
          ],
        },
        {
          id: 'seedance',
          method: 'POST',
          path: '/api/v3/contents/generations/tasks',
          title: l('Seedance 任务（方舟协议）', 'Seedance tasks (Ark protocol)'),
          description: l(
            '兼容火山方舟的内容生成任务接口，用于 Seedance 视频模型。',
            'Volcengine Ark–compatible content generation tasks for Seedance video models.'
          ),
          related: [
            { method: 'GET', path: '/api/v3/contents/generations/tasks/{task_id}', note: l('查询任务', 'Get a task') },
            { method: 'DELETE', path: '/api/v3/contents/generations/tasks/{task_id}', note: l('取消 / 删除任务', 'Cancel or delete a task') },
          ],
          guide: guide('Seedance 视频 API', 'Seedance Video API', '/tutorials?guide=seedance'),
        },
      ],
    },
    {
      id: 'gemini',
      title: l('Gemini 原生协议', 'Gemini native'),
      description: l(
        '供 Gemini SDK / CLI 直连，仅 Google 平台分组可用。地址使用站点根路径，不带 /v1。',
        'For Gemini SDKs and CLI; Google-platform groups only. Use the site root, without /v1.'
      ),
      endpoints: [
        {
          id: 'gemini-models',
          method: 'GET',
          path: '/v1beta/models',
          title: l('Gemini 模型列表', 'Gemini models'),
          description: l(
            '以 x-goog-api-key 头鉴权。生成内容使用 POST /v1beta/models/{model}:generateContent。',
            'Authenticate with the x-goog-api-key header. Generate with POST /v1beta/models/{model}:generateContent.'
          ),
          related: [
            { method: 'POST', path: '/v1beta/models/{model}:generateContent', note: l('生成内容', 'Generate content') },
          ],
          auth: 'google',
          example: geminiModels,
        },
      ],
    },
    {
      id: 'account',
      title: l('额度与计费', 'Usage & billing'),
      description: l(
        '用 API 密钥查询自身额度与计费倍率，适合在脚本或客户端里展示余额。',
        'Query the key’s own quota and billing rate, e.g. to show the balance in a client.'
      ),
      endpoints: [
        {
          id: 'usage',
          method: 'GET',
          path: '/v1/usage',
          title: l('余额与用量', 'Balance & usage'),
          description: l(
            '密钥设置了额度或限速时返回密钥级的限额与用量；否则返回订阅或钱包余额。',
            'Returns key-level limits and usage when the key has quotas or rate limits; otherwise the subscription or wallet balance.'
          ),
          example: ex.usage,
        },
        {
          id: 'billing',
          method: 'GET',
          path: '/v1/sub2api/billing',
          title: l('计费倍率', 'Billing rate'),
          description: l(
            '返回该密钥当前生效的分组倍率、用户倍率与高峰时段倍率。',
            'Returns the group, user, and peak-hour rate multipliers in effect for the key.'
          ),
          example: ex.billing,
        },
      ],
    },
  ]
}

export function apiReferenceSearchText(endpoint: ApiEndpoint): string {
  return [endpoint.method, endpoint.path, endpoint.title, endpoint.description, ...(endpoint.related || []).flatMap((r) => [r.path, r.note])]
    .join(' ')
    .toLocaleLowerCase()
}
