import { computed, reactive, ref, watch } from 'vue'
import { UploadImageToImageBed } from '../../../wailsjs/go/main/AgentService'

export const MAX_IMAGE_COUNT = 10
const MAX_IMAGE_SIZE = 8 * 1024 * 1024 // 单张 8MB

export function useAgentImages({ message, aiConfigId, aiConfigOptions, aiConfigList }) {
  const pendingImages = ref([]) // 待发送图片：[{ url: 发送用 URL, preview: 预览图, uploading: 是否上传图床中 }]
  const imageUrlInput = ref('')

  const currentConfigSupportsVision = computed(() => {
    const id = aiConfigId.value ?? aiConfigOptions.value[0]?.value
    const cfg = aiConfigList.value.find(c => Number(c.ID ?? c.id) === Number(id))
    return !!cfg?.supportVision
  })

  const hasUploadingImage = computed(() => pendingImages.value.some(i => i.uploading))

  function onImageFilesSelected(e) {
    const files = Array.from(e.target.files || [])
    e.target.value = '' // 允许重复选择同一文件
    files.forEach(f => addImageFromLocal(f))
  }

  function readFileAsDataURL(file) {
    return new Promise((resolve, reject) => {
      const reader = new FileReader()
      reader.onload = () => resolve(reader.result)
      reader.onerror = () => reject(reader.error)
      reader.readAsDataURL(file)
    })
  }

  async function addImageFromLocal(file) {
    if (!file.type || !file.type.startsWith('image/')) {
      message.warning('仅支持图片文件')
      return
    }
    if (file.size > MAX_IMAGE_SIZE) {
      message.warning(`图片 ${file.name} 超过 8MB 限制`)
      return
    }
    if (pendingImages.value.length >= MAX_IMAGE_COUNT) {
      message.warning(`最多添加 ${MAX_IMAGE_COUNT} 张图片`)
      return
    }
    let dataUrl
    try {
      dataUrl = await readFileAsDataURL(file)
    } catch (_) {
      message.warning('图片读取失败，请重试')
      return
    }
    if (typeof dataUrl !== 'string' || !dataUrl.startsWith('data:image/')) {
      message.warning('图片读取失败，请重试')
      return
    }
    // 先以本地 base64 作为预览占位，异步上传图床换取外链（reactive 保证上传状态变化触发视图更新）
    const item = reactive({ url: '', preview: dataUrl, uploading: true })
    pendingImages.value.push(item)
    try {
      const url = await UploadImageToImageBed(dataUrl, file.name || 'image.png')
      item.url = url
      item.preview = url // 外链可直接预览
      item.uploading = false
    } catch (e) {
      // 图床不可用时回退 base64 直传（OpenAI 兼容 image_url 同样支持 data URL）
      item.url = dataUrl
      item.uploading = false
      message.warning('图床上传失败，本图将改用 base64 直传（' + (e?.message ?? e) + '）')
    }
  }

  function addImageUrl() {
    const url = imageUrlInput.value.trim()
    if (!url) return
    if (!/^https?:\/\//i.test(url)) {
      message.warning('请输入 http(s) 图片链接')
      return
    }
    if (pendingImages.value.length >= MAX_IMAGE_COUNT) {
      message.warning(`最多添加 ${MAX_IMAGE_COUNT} 张图片`)
      return
    }
    pendingImages.value.push({ url, preview: url, uploading: false })
    imageUrlInput.value = ''
  }

  function removePendingImage(index) {
    pendingImages.value.splice(index, 1)
  }

  // 粘贴图片：直接加入待发送列表（输入框粘贴文本不受影响）
  function onPasteImage(e) {
    if (!currentConfigSupportsVision.value) return
    const files = Array.from(e.clipboardData?.files || [])
    const images = files.filter(f => f.type && f.type.startsWith('image/'))
    if (images.length) {
      e.preventDefault()
      images.forEach(f => addImageFromLocal(f))
    }
  }

  // 切换到不支持视觉的模型时，清空待发送图片避免误发
  watch(currentConfigSupportsVision, (v) => {
    if (!v && pendingImages.value.length) {
      pendingImages.value = []
      message.warning('已切换到未开启视觉理解的模型，待发送图片已清空')
    }
  })

  return {
    MAX_IMAGE_COUNT,
    pendingImages,
    imageUrlInput,
    currentConfigSupportsVision,
    hasUploadingImage,
    onImageFilesSelected,
    addImageUrl,
    removePendingImage,
    onPasteImage,
  }
}
