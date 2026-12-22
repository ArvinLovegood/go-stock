<template>
  <div class="full-height-page">
  <n-space vertical style="margin-bottom: 12px">
    <n-space>
      <n-input
        v-model:value="searchKeyword"
        placeholder="搜索服务器名称..."
        style="width: 200px"
        clearable
        @keyup.enter="handleSearch"
      >
        <template #prefix>
          <n-icon :component="SearchOutline" />
        </template>
      </n-input>

      <n-select
        v-model:value="filterStatus"
        :options="statusOptions"
        placeholder="服务器状态"
        style="width: 120px"
        clearable
      />

      <n-button type="primary" @click="handleSearch">
        搜索
      </n-button>

      <n-button type="warning" @click="handleCreate">
        <template #icon>
          <n-icon :component="AddOutline" />
        </template>
        新建服务器
      </n-button>
    </n-space>
  </n-space>

  <n-data-table
    remote
    size="small"
    :columns="columns"
    :data="serverList"
    :loading="loading"
    :pagination="pagination"
    :row-key="(rowData) => rowData.id"
    :expanded-row-keys="expandedKeys"
    :row-props="rowProps"
    @update:expanded-row-keys="handleExpand"
    @update:page="handlePageChange"
    flex-height
    style="height: 100%; margin-top: 10px"
  />

  <n-modal
    v-model:show="showCreateModal"
    :title="editingServer ? '修改服务器' : '创建新服务器'"
    preset="dialog"
    :style="{ width: '750px' }"
    @close="resetForm"
    :z-index="2000"
    to="body"
  >
    <n-form
      ref="formRef"
      :model="formData"
      :rules="formRules"
      label-placement="left"
      label-width="130px"
      require-mark-placement="right-hanging"
    >
      <n-form-item label="服务器名称" path="name">
        <n-input v-model:value="formData.name" placeholder="请输入服务器名称" clearable />
      </n-form-item>

      <n-form-item label="描述" path="description">
        <n-input
          v-model:value="formData.description"
          type="textarea"
          :rows="2"
          placeholder="请输入服务器描述（可选）"
          show-count
          maxlength="500"
        />
      </n-form-item>

      <n-form-item label="URL" path="url">
        <n-input v-model:value="formData.url" placeholder="例如：http://localhost:8080 或 SSE 端点地址" clearable />
      </n-form-item>

      <n-form-item label="HTTP Headers">
        <div style="width: 100%">
          <div
            v-for="(item, index) in headerList"
            :key="index"
            style="display: flex; gap: 8px; margin-bottom: 8px; align-items: center"
          >
            <n-input
              v-model:value="item.key"
              placeholder="Header 名称（如 X-api-key）"
              style="flex: 1"
            />
            <n-input
              v-model:value="item.value"
              placeholder="Header 值"
              style="flex: 1.5"
            />
            <n-button quaternary circle @click="removeHeader(index)">
              <template #icon>
                <n-icon :component="TrashOutline" />
              </template>
            </n-button>
          </div>
          <n-button dashed block size="small" @click="addHeader">
            <template #icon>
              <n-icon :component="AddOutline" />
            </template>
            添加 Header
          </n-button>
        </div>
      </n-form-item>

      <n-form-item label="鉴权方式" path="authType">
        <n-space vertical style="width: 100%">
          <n-select
            v-model:value="formData.authType"
            :options="authTypeOptions"
            style="width: 260px"
          />
          <n-space v-if="formData.authType === 'oauth'" align="center">
            <n-button
              type="info"
              size="small"
              :loading="oauthStarting"
              :disabled="!formData.id"
              @click="handleOAuth(formData.id)"
            >
              <template #icon>
                <n-icon :component="LockClosedOutline" />
              </template>
              {{ formData.id ? '授权登录' : '保存后可授权' }}
            </n-button>
            <n-text depth="3" style="font-size: 12px">
              标准安全配置（HTTP 方式）：拉起浏览器完成账号授权，凭证加密存储、自动刷新
            </n-text>
          </n-space>
        </n-space>
      </n-form-item>

      <n-form-item label="启用状态" path="enable">
        <n-switch v-model:value="formData.enable" size="large">
          <template #checked>
            <n-icon :component="PlayCircleOutline" />
            启用
          </template>
          <template #unchecked>
            <n-icon :component="StopCircleOutline" />
            禁用
          </template>
        </n-switch>
      </n-form-item>
    </n-form>

    <template #action>
      <n-button @click="showCreateModal = false">取消</n-button>
      <n-button type="primary" @click="handleSubmit" :loading="submitting">
        <template #icon>
          <n-icon :component="CheckmarkCircleOutline" />
        </template>
        {{ editingServer ? '修改服务器' : '创建新服务器' }}
      </n-button>
    </template>
  </n-modal>

  <n-modal
    v-model:show="showToolDetailModal"
    title="工具参数详情"
    preset="card"
    style="width: 850px"
    :z-index="2000"
  >
    <template v-if="currentTool">
      <n-descriptions bordered label-placement="top" :column="1" style="margin-bottom: 16px" content-style="text-align: left">
        <n-descriptions-item label="工具名称">
          <n-text code>{{ currentTool.toolName }}</n-text>
        </n-descriptions-item>
        <n-descriptions-item label="描述">{{ currentTool.description || '无描述' }}</n-descriptions-item>
      </n-descriptions>

      <template v-if="parsedParams.length > 0">
        <n-text strong style="margin-bottom: 8px; display: block">参数列表</n-text>
        <n-data-table
          :columns="paramDetailColumns"
          :data="parsedParams"
          size="small"
          bordered
          :pagination="false"
        />
      </template>
      <n-text v-else depth="3">此工具无需参数</n-text>

      <n-collapse style="margin-top: 12px" v-if="currentTool.paramsSchema">
        <n-collapse-item title="原始 JSON Schema" name="raw">
          <VueJsonPretty
            :data="parseJSON(currentTool.paramsSchema)"
            :deep="3"
            show-length
            show-line
            collapsed-on-click-bracket
          />
        </n-collapse-item>
      </n-collapse>
    </template>
  </n-modal>

  <!-- 单个 MCP 服务器配置二维码 -->
  <n-modal v-model:show="mcpQR.show" preset="card" :title="`MCP 配置二维码 - ${mcpQR.name}`" style="width: 480px">
    <n-alert type="warning" :bordered="false" style="margin-bottom: 12px">
      二维码内容为该服务器连接配置 JSON 明文（Headers 可能含访问令牌），请勿在不可信场合展示。
    </n-alert>
    <div style="display: flex; justify-content: center; padding-bottom: 12px">
      <img :src="mcpQR.img" alt="MCP 配置二维码" style="width: 360px; height: 360px"/>
    </div>
    <n-text depth="3" style="display: block; text-align: center">
      使用手机扫码工具读取，得到连接配置 JSON 文本（{{ mcpQR.bytes }} 字节）。
    </n-text>
  </n-modal>
  </div>
</template>

<script setup>
import { ref, reactive, onMounted, computed, h } from 'vue'
import {
  NButton,
  NIcon,
  NTag,
  NSpace,
  NPopconfirm,
  NDescriptions,
  NDescriptionsItem,
  NText,
  NDataTable,
  NCollapse,
  NCollapseItem,
  useMessage
} from 'naive-ui'
import VueJsonPretty from 'vue-json-pretty'
import 'vue-json-pretty/lib/styles.css'
import {
  SearchOutline,
  AddOutline,
  PlayOutline,
  PauseOutline,
  TrashOutline,
  CreateOutline,
  PlayCircleOutline,
  StopCircleOutline,
  CheckmarkCircleOutline,
  FlashOutline,
  EyeOutline,
  LockClosedOutline,
  QrCodeOutline
} from '@vicons/ionicons5'
import QRCode from 'qrcode'
import { CreateMCPServer, UpdateMCPServer, DeleteMCPServer, GetMCPServerByID, GetMCPServerList, EnableMCPServer, TestMCPServer, StartMCPOAuth, GetMCPToolsByServerID, GetAllMCPTools } from '../../wailsjs/go/main/AgentService'

const message = useMessage()

const formRef = ref(null)

const loading = ref(false)
const submitting = ref(false)
const showCreateModal = ref(false)
const showToolDetailModal = ref(false)
const editingServer = ref(false)
const searchKeyword = ref('')
const filterStatus = ref('')
const currentPage = ref(1)
const pageSize = ref(10)
const total = ref(0)
const expandedKeys = ref([])
const currentTool = ref(null)

const formData = reactive({
  id: null,
  name: '',
  description: '',
  url: '',
  command: '',
  args: '',
  headers: '',
  enable: true,
  status: 'untested',
  authType: 'none'
})

const oauthStarting = ref(false)

// HTTP Headers 表单式编辑：避免用户直接写 JSON
const headerList = reactive([])

const addHeader = () => {
  headerList.push({ key: '', value: '' })
}

const removeHeader = (index) => {
  headerList.splice(index, 1)
}

const parseHeadersToList = (jsonStr) => {
  headerList.splice(0, headerList.length)
  if (!jsonStr) {
    headerList.push({ key: '', value: '' })
    return
  }
  try {
    const obj = JSON.parse(jsonStr)
    Object.entries(obj).forEach(([k, v]) => {
      headerList.push({ key: k, value: String(v) })
    })
  } catch (e) {
    // JSON 解析失败时留空，让用户重新填写
  }
  if (headerList.length === 0) {
    headerList.push({ key: '', value: '' })
  }
}

const serializeHeaders = () => {
  const obj = {}
  headerList.forEach((item) => {
    const key = item.key.trim()
    if (key) {
      obj[key] = item.value
    }
  })
  return Object.keys(obj).length === 0 ? '' : JSON.stringify(obj)
}

const formRules = {
  name: { required: true, message: '请输入服务器名称', trigger: ['input', 'blur'] },
  command: { required: true, message: '请输入命令', trigger: ['input', 'blur'] }
}

const statusOptions = [
  { label: '可用', value: 'available' },
  { label: '未测试', value: 'untested' },
  { label: '不可用', value: 'unavailable' },
  { label: '未授权', value: 'unauthorized' }
]

const authTypeOptions = [
  { label: '无（静态 Headers）', value: 'none' },
  { label: 'OAuth 2.1（浏览器授权）', value: 'oauth' }
]

const getStatusLabel = (status) => {
  switch (status) {
    case 'available':
      return '可用'
    case 'untested':
      return '未测试'
    case 'unavailable':
      return '不可用'
    case 'unauthorized':
      return '未授权'
    case 'testing':
      return '授权中'
    default:
      return status
  }
}

const formatJSON = (str) => {
  try {
    return JSON.stringify(JSON.parse(str), null, 2)
  } catch {
    return str
  }
}

const parseJSON = (str) => {
  try {
    return JSON.parse(str)
  } catch {
    return str
  }
}

const handleExpand = (keys) => {
  expandedKeys.value = keys
}

const rowProps = (row) => {
  return {
    style: 'cursor: pointer',
    onClick: (e) => {
      if (e.target.closest('.n-button, .n-popconfirm, .n-switch, a')) return
      const key = row.id
      const idx = expandedKeys.value.indexOf(key)
      if (idx === -1) {
        expandedKeys.value = [...expandedKeys.value, key]
      } else {
        expandedKeys.value = expandedKeys.value.filter(k => k !== key)
      }
    }
  }
}

const handleViewToolDetail = (tool) => {
  currentTool.value = tool
  showToolDetailModal.value = true
}

const parsedParams = computed(() => {
  if (!currentTool.value || !currentTool.value.paramsSchema) return []
  try {
    const schema = JSON.parse(currentTool.value.paramsSchema)
    const props = schema.properties || {}
    const required = schema.required || []
    return Object.entries(props).map(([name, prop]) => ({
      name,
      type: prop.type || '-',
      required: required.includes(name),
      description: prop.description || prop.desc || '-',
      enum: prop.enum ? prop.enum.join(', ') : '',
      default: prop.default !== undefined ? String(prop.default) : ''
    }))
  } catch {
    return []
  }
})

const paramDetailColumns = [
  {
    title: '参数名',
    key: 'name',
    width: 180,
    ellipsis: { tooltip: { style: { maxWidth: '300px' } } }
  },
  {
    title: '类型',
    key: 'type',
    width: 80
  },
  {
    title: '必填',
    key: 'required',
    width: 60,
    render(row) {
      return h(NTag, { type: row.required ? 'error' : 'default', size: 'small' }, {
        default: () => row.required ? '是' : '否'
      })
    }
  },
  {
    title: '描述',
    key: 'description',
    ellipsis: { tooltip: { style: { maxWidth: '400px', wordBreak: 'break-all' } } }
  },
  {
    title: '枚举值',
    key: 'enum',
    width: 120,
    ellipsis: { tooltip: { style: { maxWidth: '300px' } } }
  },
  {
    title: '默认值',
    key: 'default',
    width: 80,
    ellipsis: { tooltip: true }
  }
]

// 单个 MCP 服务器二维码：移动端扫码读取连接配置（Headers 可能含令牌，注意保管）
const mcpQR = ref({show: false, img: '', bytes: 0, name: ''})

async function showMcpQR(row) {
  // 只导出连接配置字段，剔除运行时状态（ID/时间戳/测试结果/工具列表等）
  const payload = {
    name: row.name,
    description: row.description,
    url: row.url,
    type: row.type,
    headers: row.headers,
    command: row.command,
    args: row.args,
    enable: row.enable,
    authType: row.authType,
  }
  const json = JSON.stringify(payload)
  const bytes = new TextEncoder().encode(json).length
  // 二维码容量上限：Version 40 + L 级纠错约 2953 字节，留出余量
  if (bytes > 2800) {
    message.error(`该服务器配置 ${bytes} 字节，超出单张二维码容量上限，请精简 Headers 后重试`)
    return
  }
  try {
    const img = await QRCode.toDataURL(json, {width: 360, margin: 1, errorCorrectionLevel: 'L'})
    mcpQR.value = {show: true, img, bytes, name: row.name || '未命名服务器'}
  } catch (e) {
    message.error('二维码生成失败: ' + (e?.message || e))
  }
}

const columns = [
  {
    type: 'expand',
    renderExpand: (row) => {
      const tools = row.tools
      if (!tools || tools.length === 0) {
        return h(NText, { depth: 3, style: 'padding: 8px 16px' }, { default: () => '暂无工具信息，请先测试连接以获取工具列表' })
      }

      const toolColumns = [
        {
          title: '工具名称',
          key: 'toolName',
          width: 200,
          ellipsis: { tooltip: true }
        },
        {
          title: '描述',
          key: 'description',
          ellipsis: { tooltip: { style: { maxWidth: '400px', wordBreak: 'break-all' } } }
        },
        {
          title: '参数',
          key: 'paramsSchema',
          width: 260,
          render(toolRow) {
            if (!toolRow.paramsSchema) {
              return h(NTag, { type: 'default', size: 'small' }, { default: () => '无参数' })
            }
            try {
              const schema = JSON.parse(toolRow.paramsSchema)
              const props = schema.properties || {}
              const required = schema.required || []
              const paramNames = Object.keys(props)
              if (paramNames.length === 0) {
                return h(NTag, { type: 'default', size: 'small' }, { default: () => '无参数' })
              }
              const tags = paramNames.map(name => {
                const prop = props[name]
                const isReq = required.includes(name)
                return h(NTag, {
                  size: 'small',
                  type: isReq ? 'info' : 'default',
                  style: 'margin: 2px'
                }, {
                  default: () => name + (prop.type ? ':' + prop.type : '') + (isReq ? '*' : '')
                })
              })
              return h('div', { style: 'display: flex; flex-wrap: wrap; align-items: center; gap: 0' }, [
                ...tags,
                h(NButton, {
                  size: 'tiny',
                  type: 'info',
                  quaternary: true,
                  style: 'margin-left: 4px',
                  onClick: () => handleViewToolDetail(toolRow)
                }, {
                  icon: () => h(NIcon, { component: EyeOutline })
                })
              ])
            } catch {
              return h(NButton, {
                size: 'tiny',
                type: 'info',
                quaternary: true,
                onClick: () => handleViewToolDetail(toolRow)
              }, {
                icon: () => h(NIcon, { component: EyeOutline }),
                default: () => '查看参数'
              })
            }
          }
        }
      ]

      return h('div', { style: 'padding: 8px 16px' }, [
        h(NDataTable, {
          columns: toolColumns,
          data: tools,
          size: 'small',
          bordered: false,
          rowKey: (t) => t.id,
          pagination: false
        })
      ])
    }
  },
  {
    title: 'ID',
    key: 'id',
    width: 60,
    ellipsis: { tooltip: true }
  },
  {
    title: '服务器名称',
    key: 'name',
    width: 180,
    ellipsis: { tooltip: true }
  },
  {
    title: '描述',
    key: 'description',
    width: 200,
    ellipsis: { tooltip: { style: { maxWidth: '400px', wordBreak: 'break-all' } } }
  },
  {
    title: 'URL',
    key: 'url',
    width: 180,
    ellipsis: { tooltip: true },
    render(row) {
      if (!row.url) return h(NText, { depth: 3 }, { default: () => '-' })
      return h(NText, { code: true, depth: 2 }, { default: () => row.url })
    }
  },
  {
    title: '启用',
    key: 'enable',
    width: 70,
    render(row) {
      return h(NTag, { type: row.enable ? 'success' : 'error' }, {
        default: () => (row.enable ? '是' : '否')
      })
    }
  },
  {
    title: '状态',
    key: 'status',
    width: 80,
    render(row) {
      const typeMap = {
        available: 'success',
        untested: 'default',
        unavailable: 'error',
        unauthorized: 'warning',
        testing: 'info'
      }
      return h(NTag, { type: typeMap[row.status] || 'default' }, {
        default: () => getStatusLabel(row.status)
      })
    }
  },
  {
    title: '测试结果',
    key: 'testResult',
    width: 200,
    ellipsis: { tooltip: { style: { maxWidth: '400px', wordBreak: 'break-all' } } },
    render(row) {
      if (!row.testResult) return h(NText, { depth: 3 }, { default: () => '-' })
      const isSuccess = row.status === 'available'
      return h(NText, { type: isSuccess ? 'success' : 'error' }, { default: () => row.testResult })
    }
  },
  {
    title: '操作',
    key: 'actions',
    width: 340,
    fixed: 'right',
    render(row) {
      const actionBtns = [
          h(
            NButton,
            {
              size: 'tiny',
              type: 'info',
              onClick: () => handleTest(row)
            },
            {
              icon: () => h(NIcon, { component: FlashOutline }),
              default: () => '测试'
            }
          )
      ]
      // OAuth 类服务器：提供「授权」入口（未授权黄色 / 重新授权默认色）
      if (row.authType === 'oauth') {
        actionBtns.push(
          h(
            NButton,
            {
              size: 'tiny',
              type: row.status === 'unauthorized' ? 'warning' : 'default',
              onClick: () => handleOAuth(row.id)
            },
            {
              icon: () => h(NIcon, { component: LockClosedOutline }),
              default: () => (row.status === 'unauthorized' ? '授权' : '重新授权')
            }
          )
        )
      }
      actionBtns.push(
          h(
            NButton,
            {
              size: 'tiny',
              type: row.enable ? 'warning' : 'info',
              onClick: () => handleToggleEnable(row)
            },
            {
              icon: () => h(NIcon, { component: row.enable ? PauseOutline : PlayOutline }),
              default: () => (row.enable ? '禁用' : '启用')
            }
          ),
          h(
            NButton,
            {
              size: 'tiny',
              type: 'primary',
              onClick: () => handleEdit(row)
            },
            {
              icon: () => h(NIcon, { component: CreateOutline }),
              default: () => '编辑'
            }
          ),
          h(
            NButton,
            {
              size: 'tiny',
              type: 'info',
              ghost: true,
              onClick: () => showMcpQR(row)
            },
            {
              icon: () => h(NIcon, { component: QrCodeOutline }),
              default: () => '二维码'
            }
          ),
          h(
            NPopconfirm,
            {
              onPositiveClick: () => handleDelete(row.id)
            },
            {
              trigger: () =>
                h(
                  NButton,
                  {
                    size: 'tiny',
                    type: 'error'
                  },
                  {
                    icon: () => h(NIcon, { component: TrashOutline }),
                    default: () => '删除'
                  }
                ),
              default: () => `确定要删除服务器 "${row.name}" 吗？`
            }
          )
      )
      return h(NSpace, {}, {
        default: () => actionBtns
      })
    }
  }
]

const pagination = computed(() => ({
  page: currentPage.value,
  pageSize: pageSize.value,
  itemCount: total.value,
  pageCount: Math.ceil(total.value / pageSize.value) || 1,
  showSizePicker: true,
  pageSizes: [10, 20, 50, 100],
  prefix: ({ itemCount }) => `共 ${itemCount} 条`,
  onChange: handlePageChange,
  onUpdatePageSize: handlePageSizeChange
}))

const loadServerList = async () => {
  loading.value = true
  try {
    const query = {
      page: currentPage.value,
      pageSize: pageSize.value,
      name: searchKeyword.value,
      status: filterStatus.value
    }

    const result = await GetMCPServerList(query)
    if (result) {
      const servers = result.data || []
      let allTools = []
      try {
        allTools = await GetAllMCPTools() || []
      } catch (error) {
        console.error('加载工具列表失败:', error)
      }
      const toolsMap = {}
      for (const t of allTools) {
        if (!toolsMap[t.mcpServerId]) toolsMap[t.mcpServerId] = []
        toolsMap[t.mcpServerId].push(t)
      }
      for (const server of servers) {
        server.tools = toolsMap[server.id] || []
      }
      serverList.value = servers
      total.value = result.total || 0
    }
  } catch (error) {
    console.error('加载服务器列表失败:', error)
    message.error('加载服务器列表失败')
  } finally {
    loading.value = false
  }
}

const handleSearch = async () => {
  currentPage.value = 1
  await loadServerList()
}

const handlePageChange = (page) => {
  currentPage.value = page
  loadServerList()
}

const handlePageSizeChange = (size) => {
  pageSize.value = size
  currentPage.value = 1
  loadServerList()
}

const handleTest = async (row) => {
  try {
    const result = await TestMCPServer(row.id)
    message.success(result)
    await loadServerList()
  } catch (error) {
    message.error('测试失败：' + error.message)
  }
}

// 发起 OAuth 授权：后端打开浏览器，凭证落库后由服务器状态反馈结果
const handleOAuth = async (id) => {
  if (!id) return
  oauthStarting.value = true
  try {
    const result = await StartMCPOAuth(id)
    message.info(result)
    await loadServerList()
  } catch (error) {
    message.error('授权失败：' + error.message)
  } finally {
    oauthStarting.value = false
  }
}

const handleToggleEnable = async (row) => {
  try {
    const newEnable = !row.enable
    const result = await EnableMCPServer(row.id, newEnable)
    message.success(result)
    await loadServerList()
  } catch (error) {
    message.error('操作失败：' + error.message)
  }
}

const handleCreate = () => {
  editingServer.value = false
  resetForm()
  showCreateModal.value = true
}

const handleEdit = async (row) => {
  editingServer.value = true
  try {
    const server = await GetMCPServerByID(row.id)
    if (server) {
      resetForm()
      formData.id = server.id
      formData.name = server.name
      formData.description = server.description
      formData.url = server.url
      formData.command = server.command
      formData.args = server.args
      formData.headers = server.headers
      parseHeadersToList(server.headers)
      formData.enable = server.enable
      formData.status = server.status
      formData.authType = server.authType || 'none'
      showCreateModal.value = true
    }
  } catch (error) {
    message.error('获取服务器详情失败：' + error.message)
  }
}

const handleDelete = async (id) => {
  try {
    const result = await DeleteMCPServer(id)
    message.success(result)
    await loadServerList()
  } catch (error) {
    message.error('删除失败：' + error.message)
  }
}

const handleSubmit = async () => {
  try {
    if (formRef.value) {
      try {
        await formRef.value.validate()
      } catch {
        return
      }
    }

    submitting.value = true
    const submitData = { ...formData }
    submitData.headers = serializeHeaders()

    let result
    if (formData.id) {
      result = await UpdateMCPServer(submitData)
    } else {
      result = await CreateMCPServer(submitData)
    }

    if (result.includes('成功')) {
      message.success(result)
      showCreateModal.value = false
      await loadServerList()
    } else {
      message.error(result)
    }
  } catch (error) {
    message.error('操作失败：' + error.message)
  } finally {
    submitting.value = false
  }
}

const resetForm = () => {
  Object.assign(formData, {
    id: null,
    name: '',
    description: '',
    url: '',
    command: '',
    args: '',
    headers: '',
    enable: true,
    status: 'stopped',
    authType: 'none'
  })
  headerList.splice(0, headerList.length)
  headerList.push({ key: '', value: '' })
  if (formRef.value) {
    formRef.value.restoreValidation()
  }
}

const serverList = ref([])

onMounted(async () => {
  await loadServerList()
})
</script>

<style scoped>
</style>
