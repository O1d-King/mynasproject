<script setup>
import { computed, onBeforeUnmount, onMounted, ref, watch } from 'vue'

const currentPath = ref('.')
const files = ref([])
const loading = ref(false)
const error = ref('')
const success = ref('')
const showUploadModal = ref(false)
const uploadFile = ref(null)
const uploadPath = ref('')
const showCreateDirModal = ref(false)
const newDirName = ref('')
const createDirPath = ref('')
const showPreviewModal = ref(false)
const previewFile = ref(null)
const previewUrl = ref('')
const previewText = ref('')
const showRenameModal = ref(false)
const renameOldPath = ref('')
const renameNewName = ref('')
const showDeleteModal = ref(false)
const deletePath = ref('')
const isAuthenticated = ref(false)
const currentUser = ref(null)
const showLoginModal = ref(false)
const showRegisterModal = ref(false)
const showAccountModal = ref(false)
const now = ref(Date.now())
let sessionTimerId = null
const totalFiles = ref(0)
const currentPage = ref(1)
const pageSize = ref(20)
const searchKeyword = ref('')
const sortBy = ref('name')
const sortDir = ref('asc')
const viewMode = ref(localStorage.getItem('nas-view-mode') || 'detail')
const pageSizeOptions = [20, 50, 100]
const themeMode = ref(localStorage.getItem('nas-theme') || 'cyberpunk')
const loginForm = ref({ username: '', password: '', remember_me: false })
const registerForm = ref({ username: '', password: '' })
const changePasswordForm = ref({ current_password: '', new_password: '', confirm_password: '' })
const API_BASE = import.meta.env.VITE_API_BASE_URL || ''
const imagePreviewExts = ['jpg', 'jpeg', 'png', 'gif', 'webp']
const textPreviewExts = ['txt', 'md', 'json', 'js', 'css', 'html']
const themeModes = ['cyberpunk', 'terminal', 'anime']
const themeNames = { cyberpunk: '赛博朋克', terminal: '黑客终端', anime: '二次元' }
', terminal: 'é»å®¢ç»ç«¯', anime: 'äºæ¬¡å

const previewIsImage = computed(() => previewFile.value ? imagePreviewExts.includes(previewFile.value.ext) : false)
const previewIsText = computed(() => previewFile.value ? textPreviewExts.includes(previewFile.value.ext) : false)
const breadcrumbSegments = computed(() => currentPath.value === '.' ? [] : currentPath.value.split('/').filter(Boolean))
const directoryItems = computed(() => files.value.filter((item) => item.is_dir))
const fileItems = computed(() => files.value.filter((item) => !item.is_dir))
const currentLocationLabel = computed(() => currentPath.value === '.' ? '根目录' : currentPath.value)
const themeLabel = computed(() => `???? ? ?? ${themeNames[themeMode.value] || '????'}`)
'}`)
const roleTitle = computed(() => isAuthenticated.value ? '指挥室在线' : '访客访问')
const viewModeOptions = [
  { value: 'detail', label: '详细列表' },
  { value: 'large', label: '大图标' },
  { value: 'small', label: '小图标' },
  { value: 'compact', label: '精简列表' }
]
const totalPages = computed(() => Math.max(1, Math.ceil(totalFiles.value / pageSize.value)))
const pageSummary = computed(() => {
  if (totalFiles.value === 0) return '0 项'
  const start = (currentPage.value - 1) * pageSize.value + 1
  const end = Math.min(currentPage.value * pageSize.value, totalFiles.value)
  return `第 ${start}-${end} 项 / 共 ${totalFiles.value} 项`
})
const sessionRemainingLabel = computed(() => {
  const expiresAt = currentUser.value?.session_expires_at
  if (!expiresAt) return '会话有效'
  const remainingMs = new Date(expiresAt).getTime() - now.value
  if (remainingMs <= 0) return '会话即将过期'
  const totalMinutes = Math.floor(remainingMs / 60000)
  const days = Math.floor(totalMinutes / (60 * 24))
  const hours = Math.floor((totalMinutes % (60 * 24)) / 60)
  const minutes = totalMinutes % 60
  if (days > 0) return `剩余 ${days} 天 ${hours} 小时`
  if (hours > 0) return `剩余 ${hours} 小时 ${minutes} 分钟`
  return `剩余 ${Math.max(minutes, 1)} 分钟`
})

const buildApiUrl = (path) => `${API_BASE}${path}`
const getNodePath = (name) => currentPath.value === '.' ? name : `${currentPath.value}/${name}`
const formatDateTime = (value) => value ? new Date(value).toLocaleString() : '-'
const getFileTypeLabel = (item) => {
  if (item.is_dir) return '文件夹'
  const extension = item.name?.includes('.') ? item.name.split('.').pop()?.toUpperCase() : ''
  return extension ? `${extension} 文件` : '文件'
}
const formatFileSize = (size) => {
  if (!Number.isFinite(size) || size < 1024) return `${size || 0} B`
  const units = ['KB', 'MB', 'GB', 'TB']
  let value = size
  let unitIndex = -1
  while (value >= 1024 && unitIndex < units.length - 1) {
    value /= 1024
    unitIndex += 1
  }
  return `${value.toFixed(value >= 10 ? 0 : 1)} ${units[unitIndex]}`
}
const setAuthenticatedUser = (user) => {
  currentUser.value = user
  isAuthenticated.value = Boolean(user)
}
const resetMessages = () => {
  error.value = ''
  success.value = ''
}
const resetAuthForms = () => {
  loginForm.value.password = ''
  loginForm.value.remember_me = false
  registerForm.value.password = ''
}
const resetChangePasswordForm = () => {
  changePasswordForm.value.current_password = ''
  changePasswordForm.value.new_password = ''
  changePasswordForm.value.confirm_password = ''
}
const resetPreviewState = () => {
  if (previewUrl.value) {
    URL.revokeObjectURL(previewUrl.value)
    previewUrl.value = ''
  }
  previewText.value = ''
  previewFile.value = null
}
const closePreviewModal = () => {
  showPreviewModal.value = false
  resetPreviewState()
}
const clearAuthState = () => {
  setAuthenticatedUser(null)
  files.value = []
  currentPath.value = '.'
  totalFiles.value = 0
  currentPage.value = 1
  searchKeyword.value = ''
  sortBy.value = 'name'
  sortDir.value = 'asc'
  showAccountModal.value = false
  closePreviewModal()
  resetChangePasswordForm()
}
const applyTheme = () => {
  localStorage.setItem('nas-theme', themeMode.value)
  document.documentElement.dataset.theme = themeMode.value
}
const applyViewMode = () => {
  localStorage.setItem('nas-view-mode', viewMode.value)
}
const toggleTheme = () => {
  const currentIndex = themeModes.indexOf(themeMode.value)
  const nextIndex = currentIndex === -1 ? 0 : (currentIndex + 1) % themeModes.length
  themeMode.value = themeModes[nextIndex]
}
const setTheme = (mode) => {
  if (themeModes.includes(mode)) themeMode.value = mode
}
const getErrorMessage = async (response, fallbackMessage) => {
  const payload = await response.json().catch(() => null)
  return payload?.message || fallbackMessage
}
const apiFetch = async (path, options = {}) => {
  const response = await fetch(buildApiUrl(path), { credentials: 'include', ...options })
  if (response.status === 401) {
    clearAuthState()
    throw new Error('登录已过期，请重新登录。')
  }
  return response
}

const fetchCurrentUser = async ({ silent = false } = {}) => {
  try {
    const response = await fetch(buildApiUrl('/api/auth/me'), { credentials: 'include' })
    if (response.status === 401) {
      clearAuthState()
      return false
    }
    if (!response.ok) throw new Error(await getErrorMessage(response, `恢复会话失败：${response.statusText}`))
    const result = await response.json()
    if (result.success && result.data?.user) {
      setAuthenticatedUser(result.data.user)
      return true
    }
    clearAuthState()
    return false
  } catch (err) {
    if (!silent) error.value = err.message
    return false
  }
}

const fetchFiles = async (path = '.', options = {}) => {
  if (!isAuthenticated.value) return
  const targetPath = path ?? currentPath.value
  const targetPage = options.page ?? currentPage.value
  const targetPageSize = options.pageSize ?? pageSize.value
  const targetSearch = options.search ?? searchKeyword.value
  const targetSortBy = options.sortBy ?? sortBy.value
  const targetSortDir = options.sortDir ?? sortDir.value
  loading.value = true
  resetMessages()
  try {
    const query = new URLSearchParams({ path: targetPath, page: String(targetPage), page_size: String(targetPageSize), sort_by: targetSortBy, sort_dir: targetSortDir })
    if (targetSearch.trim()) query.set('search', targetSearch.trim())
    const response = await apiFetch(`/api/files?${query.toString()}`)
    if (!response.ok) throw new Error(await getErrorMessage(response, `获取文件列表失败：${response.statusText}`))
    const result = await response.json()
    files.value = result.items || []
    totalFiles.value = result.total || 0
    currentPath.value = targetPath
    currentPage.value = result.page || targetPage
    pageSize.value = result.page_size || targetPageSize
    searchKeyword.value = result.search ?? targetSearch
    sortBy.value = result.sort_by || targetSortBy
    sortDir.value = result.sort_dir || targetSortDir
  } catch (err) {
    error.value = err.message
    files.value = []
    totalFiles.value = 0
  } finally {
    loading.value = false
  }
}

const login = async () => {
  loading.value = true
  resetMessages()
  try {
    const response = await fetch(buildApiUrl('/api/auth/login'), { method: 'POST', credentials: 'include', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify(loginForm.value) })
    if (!response.ok) throw new Error(await getErrorMessage(response, `登录失败：${response.statusText}`))
    const result = await response.json()
    if (!result.success || !result.data?.user) throw new Error(result.message || '登录失败')
    setAuthenticatedUser(result.data.user)
    showLoginModal.value = false
    resetAuthForms()
    await fetchFiles('.')
    success.value = '登录成功。'
  } catch (err) {
    error.value = err.message
  } finally {
    loading.value = false
  }
}

const register = async () => {
  loading.value = true
  resetMessages()
  try {
    const response = await fetch(buildApiUrl('/api/auth/register'), { method: 'POST', credentials: 'include', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify(registerForm.value) })
    if (!response.ok) throw new Error(await getErrorMessage(response, `注册失败：${response.statusText}`))
    const result = await response.json()
    if (!result.success || !result.data?.user) throw new Error(result.message || '注册失败')
    setAuthenticatedUser(result.data.user)
    showRegisterModal.value = false
    resetAuthForms()
    await fetchFiles('.')
    success.value = '注册成功。'
  } catch (err) {
    error.value = err.message
  } finally {
    loading.value = false
  }
}

const logout = async () => {
  loading.value = true
  resetMessages()
  try {
    await fetch(buildApiUrl('/api/auth/logout'), { method: 'POST', credentials: 'include' })
  } catch (err) {
    error.value = err.message
  } finally {
    clearAuthState()
    resetAuthForms()
    loading.value = false
  }
}

const submitCreateDir = async () => {
  if (!isAuthenticated.value) {
    showLoginModal.value = true
    return
  }
  if (!newDirName.value.trim()) {
    error.value = '请输入文件夹名称。'
    return
  }
  loading.value = true
  resetMessages()
  try {
    const formData = new FormData()
    formData.append('name', newDirName.value.trim())
    formData.append('path', createDirPath.value || currentPath.value)
    const response = await apiFetch('/api/mkdir', { method: 'POST', body: formData })
    if (!response.ok) throw new Error(await getErrorMessage(response, `创建目录失败：${response.statusText}`))
    const result = await response.json()
    if (!result.success) throw new Error(result.message || '创建目录失败')
    showCreateDirModal.value = false
    newDirName.value = ''
    createDirPath.value = ''
    await fetchFiles(currentPath.value)
    success.value = '目录创建成功。'
  } catch (err) {
    error.value = err.message
  } finally {
    loading.value = false
  }
}

const applyFileFilters = () => fetchFiles(currentPath.value, { page: 1 })
const resetSearch = () => {
  searchKeyword.value = ''
  fetchFiles(currentPath.value, { page: 1, search: '' })
}
const changePage = (nextPage) => {
  if (nextPage < 1 || nextPage > totalPages.value || nextPage === currentPage.value) return
  fetchFiles(currentPath.value, { page: nextPage })
}
const navigateToPath = (path) => fetchFiles(path, { page: 1 })
const handleDirClick = (dirName) => {
  if (dirName === '..') {
    const parentPath = currentPath.value.split('/').filter(Boolean).slice(0, -1).join('/')
    fetchFiles(parentPath || '.', { page: 1 })
    return
  }
  fetchFiles(getNodePath(dirName), { page: 1 })
}
const handleFileChange = (event) => {
  uploadFile.value = event.target.files?.[0] || null
}
const handleDragOver = (event) => {
  event.preventDefault()
  event.stopPropagation()
}
const handleDrop = (event) => {
  event.preventDefault()
  event.stopPropagation()
  if (!isAuthenticated.value) {
    showLoginModal.value = true
    return
  }
  const droppedFiles = event.dataTransfer?.files
  if (droppedFiles?.length) {
    uploadFile.value = droppedFiles[0]
    uploadPath.value = currentPath.value
    submitUpload()
  }
}
const handleFileDownload = async (fileName) => {
  if (!isAuthenticated.value) {
    showLoginModal.value = true
    return
  }
  try {
    resetMessages()
    const response = await apiFetch(`/api/download?file=${encodeURIComponent(getNodePath(fileName))}`)
    if (!response.ok) throw new Error(await getErrorMessage(response, `下载失败：${response.statusText}`))
    const blob = await response.blob()
    const url = window.URL.createObjectURL(blob)
    const link = document.createElement('a')
    link.href = url
    link.download = fileName
    document.body.appendChild(link)
    link.click()
    window.URL.revokeObjectURL(url)
    document.body.removeChild(link)
  } catch (err) {
    error.value = err.message
  }
}
const submitUpload = async () => {
  if (!isAuthenticated.value) {
    showLoginModal.value = true
    return
  }
  if (!uploadFile.value) {
    error.value = '请先选择要上传的文件。'
    return
  }
  loading.value = true
  resetMessages()
  try {
    const targetPath = uploadPath.value || currentPath.value
    const formData = new FormData()
    formData.append('file', uploadFile.value)
    formData.append('path', targetPath)
    const response = await apiFetch('/api/upload', { method: 'POST', body: formData })
    if (!response.ok) throw new Error(await getErrorMessage(response, `上传失败：${response.statusText}`))
    const result = await response.json()
    if (!result.success) throw new Error(result.message || '上传失败')
    showUploadModal.value = false
    uploadFile.value = null
    uploadPath.value = ''
    await fetchFiles(targetPath)
    success.value = '文件上传成功。'
  } catch (err) {
    error.value = err.message
  } finally {
    loading.value = false
  }
}
const handleFilePreview = async (fileName) => {
  if (!isAuthenticated.value) {
    showLoginModal.value = true
    return
  }
  const filePath = getNodePath(fileName)
  const fileExt = (fileName.split('.').pop() || '').toLowerCase()
  if (![...imagePreviewExts, ...textPreviewExts].includes(fileExt)) {
    error.value = '暂不支持预览该文件类型。'
    return
  }
  loading.value = true
  resetMessages()
  try {
    const response = await apiFetch(`/api/preview?file=${encodeURIComponent(filePath)}`)
    if (!response.ok) throw new Error(await getErrorMessage(response, `预览失败：${response.statusText}`))
    resetPreviewState()
    previewFile.value = { name: fileName, path: filePath, ext: fileExt }
    if (imagePreviewExts.includes(fileExt)) {
      const blob = await response.blob()
      previewUrl.value = URL.createObjectURL(blob)
    } else {
      previewText.value = await response.text()
    }
    showPreviewModal.value = true
  } catch (err) {
    error.value = err.message
    resetPreviewState()
  } finally {
    loading.value = false
  }
}
const handleFileDelete = (fileName) => {
  if (!isAuthenticated.value) {
    showLoginModal.value = true
    return
  }
  deletePath.value = getNodePath(fileName)
  showDeleteModal.value = true
}
const submitDelete = async () => {
  if (!isAuthenticated.value) {
    showLoginModal.value = true
    return
  }
  loading.value = true
  resetMessages()
  try {
    const formData = new FormData()
    formData.append('file', deletePath.value)
    const response = await apiFetch('/api/delete', { method: 'POST', body: formData })
    if (!response.ok) throw new Error(await getErrorMessage(response, `删除失败：${response.statusText}`))
    const result = await response.json()
    if (!result.success) throw new Error(result.message || '删除失败')
    showDeleteModal.value = false
    deletePath.value = ''
    await fetchFiles(currentPath.value)
    success.value = '删除成功。'
  } catch (err) {
    error.value = err.message
  } finally {
    loading.value = false
  }
}
const handleFileRename = (fileName) => {
  if (!isAuthenticated.value) {
    showLoginModal.value = true
    return
  }
  renameOldPath.value = getNodePath(fileName)
  renameNewName.value = fileName
  showRenameModal.value = true
}
const submitRename = async () => {
  if (!isAuthenticated.value) {
    showLoginModal.value = true
    return
  }
  if (!renameNewName.value.trim()) {
    error.value = '请输入新的名称。'
    return
  }
  loading.value = true
  resetMessages()
  try {
    const formData = new FormData()
    formData.append('old_path', renameOldPath.value)
    formData.append('new_name', renameNewName.value.trim())
    const response = await apiFetch('/api/rename', { method: 'POST', body: formData })
    if (!response.ok) throw new Error(await getErrorMessage(response, `重命名失败：${response.statusText}`))
    const result = await response.json()
    if (!result.success) throw new Error(result.message || '重命名失败')
    showRenameModal.value = false
    renameOldPath.value = ''
    renameNewName.value = ''
    await fetchFiles(currentPath.value)
    success.value = '重命名成功。'
  } catch (err) {
    error.value = err.message
  } finally {
    loading.value = false
  }
}
const openAccountModal = () => {
  resetMessages()
  resetChangePasswordForm()
  showAccountModal.value = true
}
const submitChangePassword = async () => {
  if (!isAuthenticated.value) {
    showLoginModal.value = true
    return
  }
  if (!changePasswordForm.value.current_password || !changePasswordForm.value.new_password) {
    error.value = '请完整填写密码表单。'
    return
  }
  if (changePasswordForm.value.new_password !== changePasswordForm.value.confirm_password) {
    error.value = '两次输入的新密码不一致。'
    return
  }
  loading.value = true
  resetMessages()
  try {
    const response = await apiFetch('/api/auth/change-password', { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify({ current_password: changePasswordForm.value.current_password, new_password: changePasswordForm.value.new_password }) })
    if (!response.ok) throw new Error(await getErrorMessage(response, `修改密码失败：${response.statusText}`))
    const result = await response.json()
    if (!result.success) throw new Error(result.message || '修改密码失败')
    resetChangePasswordForm()
    success.value = '密码修改成功。'
  } catch (err) {
    error.value = err.message
  } finally {
    loading.value = false
  }
}

onMounted(async () => {
  applyTheme()
  applyViewMode()
  sessionTimerId = window.setInterval(() => { now.value = Date.now() }, 60000)
  const restored = await fetchCurrentUser({ silent: true })
  if (restored) await fetchFiles('.')
})
watch(themeMode, applyTheme)
watch(viewMode, applyViewMode)
onBeforeUnmount(() => {
  if (sessionTimerId) window.clearInterval(sessionTimerId)
  resetPreviewState()
})
</script>

<template>
  <div class="app-shell" :class="`theme-${themeMode}`">
    <div class="bg-layer bg-stars"></div>
    <div class="bg-layer bg-glow"></div>
    <div class="floating-sticker sticker-left">星屑</div>
    <div class="floating-sticker sticker-right">月华</div>
    <main class="app-container">
      <header class="top-panel">
        <div class="brand-panel">
          <p class="brand-kicker">二次元 NAS 门户</p>
          <h1>镜花云藏</h1>
          <p class="brand-subtitle">带二次元氛围的私有 NAS 控制台，支持文件管理、预览与账户会话。</p>
        </div>
        <div class="command-panel">
          <div class="command-meta">
            <span class="command-badge">{{ roleTitle }}</span>
            <strong>{{ isAuthenticated ? currentUser?.username : '访客' }}</strong>
            <span>{{ sessionRemainingLabel }}</span>
          </div>
          <div class="panel-actions">
            <button type="button" class="ghost-btn" @click="toggleTheme">{{ themeLabel }}</button>
            <div class="theme-switch-group">
              <button type="button" class="theme-pill" :class="{ active: themeMode === 'cyberpunk' }" @click="setTheme('cyberpunk')">赛博朋克</button>
              <button type="button" class="theme-pill" :class="{ active: themeMode === 'terminal' }" @click="setTheme('terminal')">黑客终端</button>
              <button type="button" class="theme-pill" :class="{ active: themeMode === 'anime' }" @click="setTheme('anime')">二次元</button>
            </div>
            <template v-if="isAuthenticated">
              <button type="button" class="ghost-btn" @click="openAccountModal">账户设置</button>
              <button type="button" class="primary-btn" @click="showUploadModal = true">上传文件</button>
              <button type="button" class="primary-btn" @click="showCreateDirModal = true">新建文件夹</button>
              <button type="button" class="danger-btn" @click="logout">退出登录</button>
            </template>
            <template v-else>
              <button type="button" class="primary-btn" @click="showLoginModal = true">登录</button>
              <button type="button" class="ghost-btn" @click="showRegisterModal = true">注册</button>
            </template>
          </div>
        </div>
      </header>

      <section class="hero-panel">
        <div class="hero-copy">
          <span class="hero-tag">二次元文件指挥台</span>
          <h2>现在支持卡片视图、资源管理器视图、角色面板和夜景主题。</h2>
          <p>你可以在这里切换文件显示方式、搜索排序、上传下载、预览、改名和管理账户。</p>
          <div class="hero-ribbon-group">
            <span class="hero-ribbon">樱色玻璃拟态</span>
            <span class="hero-ribbon">插画风悬浮面板</span>
            <span class="hero-ribbon">资源管理器视图切换</span>
          </div>
        </div>
        <div class="hero-stats">
          <article class="stat-card"><span>当前位置</span><strong>{{ currentLocationLabel }}</strong></article>
          <article class="stat-card"><span>当前项目数</span><strong>{{ totalFiles }}</strong></article>
          <article class="stat-card"><span>当前主题</span><strong>{{ themeMode === 'dream' ? '梦幻天空' : '夜幕星空' }}</strong></article>
        </div>
      </section>

      <section v-if="isAuthenticated" class="path-panel">
        <button type="button" class="path-chip" @click="navigateToPath('.')">根目录</button>
        <template v-for="(segment, index) in breadcrumbSegments" :key="`${segment}-${index}`">
          <span class="path-separator">/</span>
          <button type="button" class="path-chip" @click="navigateToPath(breadcrumbSegments.slice(0, index + 1).join('/'))">{{ segment }}</button>
        </template>
      </section>

      <div v-if="error" class="message-card error-card">{{ error }}</div>
      <div v-if="success" class="message-card success-card">{{ success }}</div>

      <section class="content-panel" @dragover="handleDragOver" @drop="handleDrop">
        <template v-if="!isAuthenticated">
          <div class="empty-access-card">
            <span class="hero-tag">月光访问</span>
            <h3>登录后进入你的私人文件结界</h3>
            <p>登录后即可浏览、上传、预览、重命名和管理 NAS 中的所有文件。</p>
            <div class="empty-actions">
              <button type="button" class="primary-btn" @click="showLoginModal = true">登录</button>
              <button type="button" class="ghost-btn" @click="showRegisterModal = true">注册</button>
            </div>
          </div>
        </template>

        <template v-else>
          <div class="toolbar-panel">
            <div class="toolbar-left">
              <input v-model="searchKeyword" class="input-control" type="text" placeholder="搜索当前目录" @keyup.enter="applyFileFilters">
              <button type="button" class="primary-btn" @click="applyFileFilters">搜索</button>
              <button type="button" class="ghost-btn" @click="resetSearch">清空</button>
            </div>
            <div class="toolbar-right">
              <select v-model="sortBy" class="input-control select-control" @change="applyFileFilters">
                <option value="name">按名称排序</option>
                <option value="size">按大小排序</option>
                <option value="mod_time">按修改时间排序</option>
              </select>
              <select v-model="sortDir" class="input-control select-control" @change="applyFileFilters">
                <option value="asc">升序</option>
                <option value="desc">降序</option>
              </select>
              <select v-model.number="pageSize" class="input-control select-control" @change="fetchFiles(currentPath, { page: 1, pageSize })">
                <option v-for="size in pageSizeOptions" :key="size" :value="size">{{ size }} / 页</option>
              </select>
              <select v-model="viewMode" class="input-control select-control">
                <option v-for="option in viewModeOptions" :key="option.value" :value="option.value">{{ option.label }}</option>
              </select>
            </div>
          </div>

          <div v-if="loading" class="state-card">加载中...</div>

          <template v-else>
            <div class="summary-bar">
              <span>{{ pageSummary }}</span>
              <span>可将文件拖拽到当前区域直接上传</span>
            </div>

            <div v-if="viewMode === 'detail'" class="detail-list">
              <table class="detail-table">
                <thead>
                  <tr>
                    <th>文件名</th>
                    <th>修改时间</th>
                    <th>大小</th>
                    <th>类型</th>
                    <th>操作</th>
                  </tr>
                </thead>
                <tbody>
                  <tr v-if="currentPath !== '.'" class="detail-row detail-row-back" @click="handleDirClick('..')">
                    <td>
                      <div class="detail-name"><span class="card-icon detail-icon">返回</span><span>..</span></div>
                    </td>
                    <td>-</td>
                    <td>-</td>
                    <td>返回上级</td>
                    <td>-</td>
                  </tr>
                  <tr v-for="item in files" :key="item.path" class="detail-row">
                    <td>
                      <div class="detail-name" :class="{ clickable: item.is_dir }" @click="item.is_dir ? handleDirClick(item.name) : null">
                        <span class="card-icon detail-icon">{{ item.is_dir ? '目录' : '文件' }}</span>
                        <span>{{ item.name }}</span>
                      </div>
                    </td>
                    <td>{{ formatDateTime(item.mod_time) }}</td>
                    <td>{{ item.is_dir ? '-' : formatFileSize(item.size) }}</td>
                    <td>{{ getFileTypeLabel(item) }}</td>
                    <td>
                      <div class="card-actions detail-actions">
                        <button v-if="!item.is_dir" type="button" class="mini-btn" @click="handleFilePreview(item.name)">预览</button>
                        <button v-if="!item.is_dir" type="button" class="mini-btn" @click="handleFileDownload(item.name)">下载</button>
                        <button type="button" class="mini-btn" @click="handleFileRename(item.name)">重命名</button>
                        <button type="button" class="mini-btn danger" @click="handleFileDelete(item.name)">删除</button>
                      </div>
                    </td>
                  </tr>
                </tbody>
              </table>
            </div>

            <template v-else>
              <div v-if="currentPath !== '.'" class="back-row">
                <button type="button" class="folder-card folder-back" @click="handleDirClick('..')">
                  <span class="card-icon">返回</span>
                  <span class="card-title">返回上级</span>
                </button>
              </div>

              <div v-if="directoryItems.length" class="section-block">
                <div class="section-heading"><h3>文件夹</h3><span>{{ directoryItems.length }}</span></div>
                <div class="card-grid folder-grid" :class="[`view-${viewMode}`]">
                <article v-for="folder in directoryItems" :key="folder.path" class="folder-card" @click="handleDirClick(folder.name)">
                  <div class="folder-top"><span class="card-icon">目录</span><span class="card-title">{{ folder.name }}</span></div>
                  <p class="card-subtitle">{{ formatDateTime(folder.mod_time) }}</p>
                  <div class="card-actions">
                    <button type="button" class="mini-btn" @click.stop="handleFileRename(folder.name)">重命名</button>
                    <button type="button" class="mini-btn danger" @click.stop="handleFileDelete(folder.name)">删除</button>
                  </div>
                </article>
              </div>
            </div>

            <div v-if="fileItems.length" class="section-block">
              <div class="section-heading"><h3>文件</h3><span>{{ fileItems.length }}</span></div>
              <div class="card-grid file-grid" :class="[`view-${viewMode}`]">
                <article v-for="file in fileItems" :key="file.path" class="file-card">
                  <div class="file-top">
                    <span class="card-icon">文件</span>
                    <div class="file-headings">
                      <span class="card-title">{{ file.name }}</span>
                      <span class="card-subtitle">{{ formatFileSize(file.size) }}</span>
                    </div>
                  </div>
                  <p class="file-meta">{{ formatDateTime(file.mod_time) }}</p>
                  <div class="card-actions">
                    <button type="button" class="mini-btn" @click="handleFilePreview(file.name)">预览</button>
                    <button type="button" class="mini-btn" @click="handleFileDownload(file.name)">下载</button>
                    <button type="button" class="mini-btn" @click="handleFileRename(file.name)">重命名</button>
                    <button type="button" class="mini-btn danger" @click="handleFileDelete(file.name)">删除</button>
                  </div>
                </article>
              </div>
            </div>

            <div v-if="!directoryItems.length && !fileItems.length" class="state-card">当前目录还是空的，拖一个文件进来试试吧。</div>
            </template>

            <div class="pagination-bar">
              <button type="button" class="ghost-btn" :disabled="currentPage <= 1" @click="changePage(currentPage - 1)">上一页</button>
              <span>第 {{ currentPage }} / {{ totalPages }} 页</span>
              <button type="button" class="ghost-btn" :disabled="currentPage >= totalPages" @click="changePage(currentPage + 1)">下一页</button>
            </div>
          </template>
        </template>
      </section>
    </main>

    <div v-if="showUploadModal" class="modal-overlay" @click="showUploadModal = false">
      <div class="modal-card" @click.stop>
        <div class="modal-hero"><span class="hero-tag">上传任务</span><h2>把文件送入你的云藏空间</h2></div>
        <div class="modal-body">
          <label class="field-label">目标路径</label>
          <input v-model="uploadPath" class="input-control" type="text" :placeholder="currentPath">
          <label class="field-label">文件</label>
          <input class="input-control file-input" type="file" @change="handleFileChange">
          <p v-if="uploadFile" class="field-note">{{ uploadFile.name }} - {{ formatFileSize(uploadFile.size) }}</p>
        </div>
        <div class="modal-actions">
          <button type="button" class="ghost-btn" @click="showUploadModal = false">取消</button>
          <button type="button" class="primary-btn" :disabled="loading" @click="submitUpload">上传</button>
        </div>
      </div>
    </div>

    <div v-if="showLoginModal" class="modal-overlay" @click="showLoginModal = false">
      <div class="modal-card auth-card" @click.stop>
        <div class="modal-hero"><span class="hero-tag">月光登录</span><h2>欢迎回来，指挥官</h2><p>登录后继续管理你的文件、目录与私人资料库。</p></div>
        <div class="modal-body">
          <label class="field-label">用户名</label>
          <input v-model="loginForm.username" class="input-control" type="text" placeholder="请输入用户名">
          <label class="field-label">密码</label>
          <input v-model="loginForm.password" class="input-control" type="password" placeholder="请输入密码">
          <label class="checkbox-row"><input v-model="loginForm.remember_me" type="checkbox"><span>记住我，保持更长登录状态</span></label>
        </div>
        <div class="modal-actions">
          <button type="button" class="ghost-btn" @click="showLoginModal = false">取消</button>
          <button type="button" class="primary-btn" :disabled="loading" @click="login">登录</button>
        </div>
        <div class="modal-footer-note">还没有账号？<button type="button" class="text-btn" @click="showLoginModal = false; showRegisterModal = true">立即注册</button></div>
      </div>
    </div>

    <div v-if="showRegisterModal" class="modal-overlay" @click="showRegisterModal = false">
      <div class="modal-card auth-card" @click.stop>
        <div class="modal-hero"><span class="hero-tag">星光注册</span><h2>创建你的专属云藏空间</h2><p>注册完成后会自动拥有一个私有 NAS 目录。</p></div>
        <div class="modal-body">
          <label class="field-label">用户名</label>
          <input v-model="registerForm.username" class="input-control" type="text" placeholder="请输入用户名">
          <label class="field-label">密码</label>
          <input v-model="registerForm.password" class="input-control" type="password" placeholder="请输入密码">
        </div>
        <div class="modal-actions">
          <button type="button" class="ghost-btn" @click="showRegisterModal = false">取消</button>
          <button type="button" class="primary-btn" :disabled="loading" @click="register">注册</button>
        </div>
        <div class="modal-footer-note">已经有账号？<button type="button" class="text-btn" @click="showRegisterModal = false; showLoginModal = true">立即登录</button></div>
      </div>
    </div>

    <div v-if="showAccountModal" class="modal-overlay" @click="showAccountModal = false">
      <div class="modal-card" @click.stop>
        <div class="modal-hero"><span class="hero-tag">账户控制台</span><h2>{{ currentUser?.username }}</h2><p>{{ sessionRemainingLabel }}</p></div>
        <div class="modal-body">
          <label class="field-label">当前密码</label>
          <input v-model="changePasswordForm.current_password" class="input-control" type="password" placeholder="请输入当前密码">
          <label class="field-label">新密码</label>
          <input v-model="changePasswordForm.new_password" class="input-control" type="password" placeholder="请输入新密码">
          <label class="field-label">确认新密码</label>
          <input v-model="changePasswordForm.confirm_password" class="input-control" type="password" placeholder="请再次输入新密码">
        </div>
        <div class="modal-actions">
          <button type="button" class="ghost-btn" @click="showAccountModal = false">关闭</button>
          <button type="button" class="primary-btn" :disabled="loading" @click="submitChangePassword">修改密码</button>
        </div>
      </div>
    </div>

    <div v-if="showCreateDirModal" class="modal-overlay" @click="showCreateDirModal = false">
      <div class="modal-card" @click.stop>
        <div class="modal-hero"><span class="hero-tag">新建文件夹</span><h2>创建一个新的目录</h2></div>
        <div class="modal-body">
          <label class="field-label">目标路径</label>
          <input v-model="createDirPath" class="input-control" type="text" :placeholder="currentPath">
          <label class="field-label">文件夹名称</label>
          <input v-model="newDirName" class="input-control" type="text" placeholder="请输入文件夹名称">
        </div>
        <div class="modal-actions">
          <button type="button" class="ghost-btn" @click="showCreateDirModal = false">取消</button>
          <button type="button" class="primary-btn" :disabled="loading" @click="submitCreateDir">创建</button>
        </div>
      </div>
    </div>

    <div v-if="showPreviewModal" class="modal-overlay" @click="closePreviewModal">
      <div class="modal-card preview-card" @click.stop>
        <div class="modal-hero"><span class="hero-tag">文件预览</span><h2>{{ previewFile?.name }}</h2></div>
        <div class="modal-body">
          <div v-if="previewIsImage" class="image-preview"><img :src="previewUrl" :alt="previewFile?.name"></div>
          <div v-else-if="previewIsText" class="text-preview"><pre>{{ previewText }}</pre></div>
        </div>
        <div class="modal-actions"><button type="button" class="ghost-btn" @click="closePreviewModal">关闭</button></div>
      </div>
    </div>

    <div v-if="showRenameModal" class="modal-overlay" @click="showRenameModal = false">
      <div class="modal-card" @click.stop>
        <div class="modal-hero"><span class="hero-tag">重命名</span><h2>更新文件名称</h2></div>
        <div class="modal-body">
          <label class="field-label">当前路径</label>
          <input :value="renameOldPath" class="input-control" type="text" disabled>
          <label class="field-label">新名称</label>
          <input v-model="renameNewName" class="input-control" type="text" placeholder="请输入新名称">
        </div>
        <div class="modal-actions">
          <button type="button" class="ghost-btn" @click="showRenameModal = false">取消</button>
          <button type="button" class="primary-btn" :disabled="loading" @click="submitRename">重命名</button>
        </div>
      </div>
    </div>

    <div v-if="showDeleteModal" class="modal-overlay" @click="showDeleteModal = false">
      <div class="modal-card" @click.stop>
        <div class="modal-hero"><span class="hero-tag">删除确认</span><h2>确定要移除这个项目吗？</h2></div>
        <div class="modal-body">
          <p class="field-note">{{ deletePath }}</p>
          <p class="warning-note">此操作不可撤销。</p>
        </div>
        <div class="modal-actions">
          <button type="button" class="ghost-btn" @click="showDeleteModal = false">取消</button>
          <button type="button" class="danger-btn" :disabled="loading" @click="submitDelete">删除</button>
        </div>
      </div>
    </div>
  </div>
</template>

<style>
:root { font-family: Inter, "Segoe UI", "SFMono-Regular", Consolas, monospace; }
* { box-sizing: border-box; }
body {
  margin: 0;
  min-width: 320px;
  background: linear-gradient(180deg, #07111f 0%, #091423 38%, #050b14 100%);
}
button, input, select, textarea { font: inherit; }

.app-shell {
  background:
    radial-gradient(circle at 15% 18%, rgba(0, 225, 255, 0.18), transparent 24%),
    radial-gradient(circle at 82% 16%, rgba(157, 78, 221, 0.18), transparent 22%),
    radial-gradient(circle at 50% 100%, rgba(0, 123, 255, 0.12), transparent 28%),
    linear-gradient(180deg, #07111f 0%, #091423 38%, #050b14 100%);
  --bg-main: rgba(8, 18, 32, 0.80);
  --bg-soft: rgba(10, 24, 42, 0.72);
  --bg-card: rgba(9, 21, 37, 0.82);
  --border-main: rgba(84, 157, 255, 0.20);
  --shadow-main: rgba(0, 0, 0, 0.45);
  --text-main: #d9ecff;
  --text-soft: #82a2c6;
  --accent-main: linear-gradient(135deg, #00d1ff, #4f7cff 48%, #7b61ff);
  --accent-danger: linear-gradient(135deg, #ff5f6d, #ff9966);
  --accent-ghost: rgba(79, 124, 255, 0.10);
  position: relative;
  min-height: 100vh;
  color: var(--text-main);
  overflow: hidden;
}

.app-shell.theme-terminal {
  background:
    radial-gradient(circle at top, rgba(57, 255, 20, 0.08), transparent 35%),
    radial-gradient(circle at 80% 20%, rgba(0, 255, 120, 0.06), transparent 25%),
    linear-gradient(180deg, #050806 0%, #08110c 38%, #030504 100%);
  --bg-main: rgba(6, 28, 38, 0.80);
  --bg-soft: rgba(6, 39, 52, 0.72);
  --bg-card: rgba(5, 31, 41, 0.82);
  --border-main: rgba(0, 255, 209, 0.20);
  --text-main: #dcfff7;
  --text-soft: #8acfc0;
  --accent-main: linear-gradient(135deg, #00f5d4, #00bbf9 45%, #9b5de5);
  --accent-ghost: rgba(0, 245, 212, 0.08);
}

.bg-layer { position: fixed; inset: 0; pointer-events: none; }
.bg-stars {
  background:
    linear-gradient(rgba(68, 120, 180, 0.08) 1px, transparent 1px),
    linear-gradient(90deg, rgba(68, 120, 180, 0.08) 1px, transparent 1px),
    radial-gradient(circle at center, rgba(0, 174, 255, 0.08), transparent 60%);
  background-size: 44px 44px, 44px 44px, cover;
  mask-image: linear-gradient(180deg, rgba(255,255,255,0.8), rgba(255,255,255,0.2));
}
.app-shell.theme-anime {
  background:
    radial-gradient(circle at top, rgba(255, 196, 224, 0.20), transparent 35%),
    radial-gradient(circle at 80% 20%, rgba(164, 201, 255, 0.14), transparent 25%),
    linear-gradient(180deg, #fff1f8 0%, #eef4ff 38%, #f8f0ff 100%);
  --bg-main: rgba(255, 250, 255, 0.78);
  --bg-soft: rgba(255, 255, 255, 0.68);
  --bg-card: rgba(255, 255, 255, 0.82);
  --border-main: rgba(255, 182, 221, 0.38);
  --shadow-main: rgba(146, 92, 168, 0.18);
  --text-main: #4b3d68;
  --text-soft: #8d79ad;
  --accent-main: linear-gradient(135deg, #ff98cb, #8db6ff);
  --accent-danger: linear-gradient(135deg, #ff8ca7, #ffb581);
  --accent-ghost: rgba(255, 255, 255, 0.34);
}

.theme-terminal .bg-stars {
  background:
    linear-gradient(rgba(57, 255, 20, 0.07) 1px, transparent 1px),
    linear-gradient(90deg, rgba(57, 255, 20, 0.07) 1px, transparent 1px),
    repeating-linear-gradient(180deg, rgba(57, 255, 20, 0.03) 0, rgba(57, 255, 20, 0.03) 1px, transparent 2px, transparent 4px);
  background-size: 36px 36px, 36px 36px, auto;
  mask-image: linear-gradient(180deg, rgba(255,255,255,0.7), rgba(255,255,255,0.12));
}
.theme-anime .bg-stars {
  background:
    linear-gradient(180deg, rgba(255, 244, 251, 0.88), rgba(237, 242, 255, 0.90)),
    radial-gradient(circle at 20% 20%, rgba(255,255,255,0.6) 0 2px, transparent 3px),
    radial-gradient(circle at 80% 35%, rgba(255,255,255,0.6) 0 2px, transparent 3px),
    radial-gradient(circle at 60% 75%, rgba(255,255,255,0.55) 0 2px, transparent 3px);
  background-size: cover, 180px 180px, 220px 220px, 200px 200px;
  mask-image: none;
}
.bg-glow {
  background:
    radial-gradient(circle at 12% 18%, rgba(0, 209, 255, 0.16), transparent 20%),
    radial-gradient(circle at 82% 15%, rgba(123, 97, 255, 0.16), transparent 18%),
    radial-gradient(circle at 50% 86%, rgba(0, 255, 200, 0.12), transparent 20%);
}
.theme-terminal .bg-glow {
  background:
    radial-gradient(circle at 16% 24%, rgba(57, 255, 20, 0.12), transparent 18%),
    radial-gradient(circle at 74% 18%, rgba(11, 150, 75, 0.12), transparent 16%),
    repeating-linear-gradient(180deg, rgba(57,255,20,0.028) 0 1px, transparent 2px 5px),
    linear-gradient(180deg, rgba(57,255,20,0.02), transparent 28%, rgba(57,255,20,0.03) 52%, transparent 76%);
}
.theme-anime .bg-glow {
  background:
    radial-gradient(circle at 18% 22%, rgba(255, 180, 216, 0.24), transparent 20%),
    radial-gradient(circle at 82% 18%, rgba(164, 201, 255, 0.22), transparent 18%),
    radial-gradient(circle at 50% 85%, rgba(255, 226, 173, 0.18), transparent 20%);
}
.floating-sticker {
  position: fixed;
  z-index: 0;
  padding: 10px 16px;
  border-radius: 999px;
  background: rgba(5, 17, 30, 0.78);
  border: 1px solid var(--border-main);
  color: #8fd5ff;
  letter-spacing: 0.24em;
  font-size: 12px;
  box-shadow: 0 10px 30px rgba(0, 0, 0, 0.25);
  backdrop-filter: blur(12px);
}
.theme-terminal .floating-sticker {
  color: #9dff9a;
  background: rgba(4, 14, 8, 0.82);
}
.theme-anime .floating-sticker {
  color: #8d79ad;
  background: rgba(255, 255, 255, 0.50);
}
.sticker-left { top: 120px; left: 28px; transform: rotate(-8deg); }
.sticker-right { top: 200px; right: 32px; transform: rotate(8deg); }
.app-container { position: relative; z-index: 1; max-width: 1180px; margin: 0 auto; padding: 18px 14px 24px; }
.top-panel, .hero-panel, .path-panel, .content-panel, .message-card, .modal-card {
  border: 1px solid var(--border-main);
  background: linear-gradient(180deg, rgba(255,255,255,0.02), rgba(255,255,255,0.00)), var(--bg-main);
  box-shadow: 0 20px 48px var(--shadow-main), inset 0 1px 0 rgba(255,255,255,0.03);
  backdrop-filter: blur(18px);
}
.theme-terminal .top-panel,
.theme-terminal .hero-panel,
.theme-terminal .path-panel,
.theme-terminal .content-panel,
.theme-terminal .message-card,
.theme-terminal .modal-card {
  box-shadow: 0 18px 44px rgba(0,0,0,0.55), inset 0 0 0 1px rgba(57,255,20,0.03), inset 0 1px 0 rgba(57,255,20,0.04);
}
.theme-anime .top-panel,
.theme-anime .hero-panel,
.theme-anime .path-panel,
.theme-anime .content-panel,
.theme-anime .message-card,
.theme-anime .modal-card {
  box-shadow: 0 20px 48px rgba(137, 100, 168, 0.14), inset 0 1px 0 rgba(255,255,255,0.25);
}
.top-panel { display: flex; justify-content: space-between; gap: 20px; align-items: center; padding: 16px 18px; border-radius: 18px; }
.theme-cyberpunk .top-panel,
.theme-cyberpunk .hero-panel,
.theme-cyberpunk .content-panel,
.theme-cyberpunk .folder-card,
.theme-cyberpunk .file-card,
.theme-cyberpunk .detail-list,
.theme-cyberpunk .modal-card {
  box-shadow:
    0 18px 46px rgba(0,0,0,0.48),
    0 0 0 1px rgba(111, 178, 255, 0.08),
    0 0 26px rgba(79,124,255,0.10),
    inset 0 1px 0 rgba(255,255,255,0.04);
}
.theme-terminal .top-panel,
.theme-terminal .hero-panel,
.theme-terminal .content-panel,
.theme-terminal .folder-card,
.theme-terminal .file-card,
.theme-terminal .detail-list,
.theme-terminal .modal-card {
  position: relative;
}
.brand-kicker, .hero-tag, .command-badge {
  display: inline-flex;
  width: fit-content;
  padding: 5px 10px;
  border-radius: 999px;
  background: var(--accent-ghost);
  color: var(--text-soft);
  font-size: 12px;
  letter-spacing: 0.18em;
  text-transform: uppercase;
  border: 1px solid var(--border-main);
}
.brand-panel h1, .hero-copy h2, .modal-hero h2, .empty-access-card h3 { margin: 10px 0 8px; font-size: clamp(24px, 2.6vw, 34px); line-height: 1.08; letter-spacing: 0.03em; }
.brand-subtitle, .hero-copy p, .modal-hero p, .command-meta span, .field-note, .warning-note, .empty-access-card p, .section-heading span, .card-subtitle, .file-meta, .path-separator { color: var(--text-soft); }
.hero-ribbon-group { display: flex; flex-wrap: wrap; gap: 10px; margin-top: 12px; }
.hero-ribbon {
  padding: 8px 12px;
  border-radius: 999px;
  background: rgba(255, 255, 255, 0.03);
  border: 1px solid var(--border-main);
  color: var(--text-main);
  font-size: 12px;
}
.command-panel, .command-meta { display: flex; flex-direction: column; gap: 8px; align-items: flex-end; }
.command-meta strong { font-size: 18px; color: #f2fbff; }
.panel-actions, .toolbar-left, .toolbar-right, .empty-actions, .modal-actions, .card-actions { display: flex; flex-wrap: wrap; gap: 8px; }
.theme-switch-group { display: inline-flex; flex-wrap: wrap; gap: 6px; }
.theme-pill { min-height: 32px; padding: 6px 10px; border-radius: 999px; border: 1px solid var(--border-main); background: rgba(255,255,255,0.03); color: var(--text-soft); cursor: pointer; transition: all 0.18s ease; }
.theme-pill:hover { transform: translateY(-1px); }
.theme-pill.active { background: var(--accent-main); color: #fff; border-color: transparent; box-shadow: 0 8px 16px var(--shadow-main); }
.hero-panel {
  display: flex;
  justify-content: space-between;
  gap: 14px;
  margin-top: 14px;
  padding: 18px;
  border-radius: 18px;
  background:
    linear-gradient(130deg, rgba(79,124,255,0.08), rgba(0,209,255,0.03) 35%, rgba(255,255,255,0) 70%),
    linear-gradient(180deg, var(--bg-main), var(--bg-soft));
}
.hero-stats { display: grid; grid-template-columns: repeat(3, minmax(110px, 1fr)); gap: 10px; min-width: 320px; }
.stat-card { display: flex; flex-direction: column; gap: 8px; justify-content: center; padding: 14px; border-radius: 14px; background: var(--bg-soft); border: 1px solid var(--border-main); }
.stat-card span { font-size: 12px; color: var(--text-soft); text-transform: uppercase; letter-spacing: 0.08em; }
.stat-card strong { font-size: 18px; word-break: break-word; }
.path-panel { display: flex; align-items: center; flex-wrap: wrap; gap: 8px; margin-top: 12px; padding: 10px 12px; border-radius: 14px; }
.path-chip, .ghost-btn, .mini-btn { border: 1px solid var(--border-main); background: rgba(255, 255, 255, 0.03); color: var(--text-main); }
.path-chip { padding: 8px 12px; border-radius: 999px; }
.message-card { margin-top: 12px; padding: 10px 12px; border-radius: 12px; }
.error-card { background: rgba(72, 18, 26, 0.9); color: #ff9aa8; }
.success-card { background: rgba(8, 64, 42, 0.9); color: #8bf0c9; }
.content-panel { margin-top: 14px; padding: 14px; border-radius: 18px; }
.toolbar-panel, .summary-bar, .pagination-bar, .section-heading { display: flex; align-items: center; justify-content: space-between; gap: 10px; }
.toolbar-panel { flex-wrap: wrap; padding-bottom: 10px; border-bottom: 1px solid var(--border-main); }
.input-control {
  width: 100%; min-height: 38px; padding: 8px 12px; border-radius: 10px;
  border: 1px solid var(--border-main); background: var(--bg-card); color: var(--text-main);
}
.input-control:focus { outline: none; border-color: rgba(0, 209, 255, 0.56); box-shadow: 0 0 0 3px rgba(0, 209, 255, 0.12); }
.select-control { width: auto; }
.primary-btn, .ghost-btn, .danger-btn, .mini-btn, .text-btn { transition: transform 0.18s ease, opacity 0.18s ease, filter 0.18s ease, border-color 0.18s ease; }
.primary-btn, .ghost-btn, .danger-btn { min-height: 32px; padding: 6px 10px; border-radius: 999px; box-shadow: 0 10px 20px var(--shadow-main); }
.primary-btn { background: var(--accent-main); color: #fff; border: none; }
.danger-btn { background: var(--accent-danger); color: #fff; border: none; }
.theme-terminal .primary-btn,
.theme-terminal .theme-pill.active,
.theme-terminal .card-icon {
  text-shadow: 0 0 8px rgba(57,255,20,0.35);
}
.theme-cyberpunk .primary-btn,
.theme-cyberpunk .theme-pill.active,
.theme-cyberpunk .card-icon {
  box-shadow: 0 0 20px rgba(79,124,255,0.18), inset 0 0 18px rgba(255,255,255,0.08);
}
.theme-anime .primary-btn,
.theme-anime .theme-pill.active,
.theme-anime .card-icon {
  box-shadow: 0 12px 24px rgba(255, 152, 203, 0.18), inset 0 0 18px rgba(255,255,255,0.14);
}
.mini-btn { min-height: 34px; padding: 8px 12px; border-radius: 999px; }
.mini-btn.danger, .warning-note { color: #ff8d93; }
.text-btn { padding: 0; background: none; border: none; color: #68ddff; }
.primary-btn:hover, .ghost-btn:hover, .danger-btn:hover, .mini-btn:hover, .text-btn:hover, .folder-card:hover, .file-card:hover { transform: translateY(-1px); filter: saturate(1.08); }
.theme-cyberpunk .ghost-btn:hover,
.theme-cyberpunk .mini-btn:hover,
.theme-cyberpunk .path-chip:hover,
.theme-cyberpunk .theme-pill:hover,
.theme-cyberpunk .folder-card:hover,
.theme-cyberpunk .file-card:hover {
  box-shadow: 0 0 0 1px rgba(111,178,255,0.12), 0 0 24px rgba(0,209,255,0.14);
  border-color: rgba(111,178,255,0.34);
}
.theme-terminal .ghost-btn:hover,
.theme-terminal .mini-btn:hover,
.theme-terminal .path-chip:hover,
.theme-terminal .theme-pill:hover,
.theme-terminal .folder-card:hover,
.theme-terminal .file-card:hover {
  border-color: rgba(57,255,20,0.28);
  box-shadow: 0 0 0 1px rgba(57,255,20,0.06), 0 0 18px rgba(57,255,20,0.10);
}
.primary-btn:disabled, .ghost-btn:disabled, .danger-btn:disabled, .mini-btn:disabled { opacity: 0.5; cursor: not-allowed; transform: none; }
.empty-access-card, .state-card {
  display: flex; flex-direction: column; align-items: center; justify-content: center; gap: 10px;
  min-height: 220px; padding: 20px; text-align: center; border-radius: 16px;
  border: 1px solid var(--border-main);
  background: linear-gradient(180deg, rgba(255,255,255,0.02), rgba(255,255,255,0.01)), var(--bg-soft);
}
.section-block, .back-row { margin-top: 12px; }
.section-heading h3 { margin: 0; text-transform: uppercase; letter-spacing: 0.08em; font-size: 14px; }
.detail-list { margin-top: 12px; border: 1px solid var(--border-main); border-radius: 18px; overflow: hidden; background: var(--bg-card); }
.detail-table { width: 100%; border-collapse: collapse; }
.detail-table th, .detail-table td { padding: 10px 12px; border-bottom: 1px solid rgba(255,255,255,0.06); text-align: left; }
.detail-table th { background: rgba(255,255,255,0.04); color: var(--text-soft); font-size: 12px; }
.theme-terminal .detail-table th {
  background: rgba(57,255,20,0.05);
  color: #8fffa0;
}
.theme-cyberpunk .detail-table th {
  background: rgba(79,124,255,0.08);
}
.detail-row:hover { background: rgba(255, 255, 255, 0.03); }
.theme-terminal .detail-row:hover {
  background: rgba(57,255,20,0.035);
}
.theme-cyberpunk .detail-row:hover {
  background: rgba(79,124,255,0.05);
}
.detail-row-back { cursor: pointer; }
.detail-name { display: flex; align-items: center; gap: 10px; }
.detail-name.clickable { cursor: pointer; }
.detail-icon { min-width: 36px; height: 36px; }
.detail-actions { justify-content: flex-start; flex-wrap: wrap; }
.card-grid { display: grid; gap: 10px; margin-top: 10px; }
.folder-grid { grid-template-columns: repeat(auto-fill, minmax(240px, 1fr)); }
.file-grid { grid-template-columns: repeat(auto-fill, minmax(280px, 1fr)); }
.view-large .folder-card, .view-large .file-card { padding: 24px; gap: 16px; }
.view-large .card-icon { min-width: 56px; height: 56px; font-size: 14px; border-radius: 18px; }
.view-large .card-title { font-size: 16px; }
.view-large.folder-grid { grid-template-columns: repeat(auto-fill, minmax(280px, 1fr)); }
.view-large.file-grid { grid-template-columns: repeat(auto-fill, minmax(320px, 1fr)); }
.view-small.folder-grid, .view-small.file-grid { grid-template-columns: repeat(auto-fill, minmax(200px, 1fr)); }
.view-small .folder-card, .view-small .file-card { padding: 14px; gap: 10px; }
.view-small .card-icon { min-width: 34px; height: 34px; font-size: 11px; }
.view-small .card-title { font-size: 14px; }
.view-compact.folder-grid, .view-compact.file-grid { grid-template-columns: 1fr; }
.view-compact .folder-card, .view-compact .file-card { flex-direction: row; align-items: center; justify-content: space-between; gap: 16px; }
.view-compact .folder-top, .view-compact .file-top { flex: 1; }
.view-compact .card-actions { justify-content: flex-end; }
.view-compact .card-subtitle, .view-compact .file-meta { min-width: 180px; }
.folder-card, .file-card {
  display: flex; flex-direction: column; gap: 12px; padding: 14px; border-radius: 14px;
  border: 1px solid var(--border-main); background: var(--bg-card);
  box-shadow: 0 12px 24px var(--shadow-main), inset 0 1px 0 rgba(255,255,255,0.02);
}
.theme-terminal .folder-card::after,
.theme-terminal .file-card::after,
.theme-terminal .content-panel::after,
.theme-terminal .top-panel::after,
.theme-terminal .hero-panel::after {
  content: '';
  position: absolute;
  inset: 0;
  pointer-events: none;
  border-radius: inherit;
  background: repeating-linear-gradient(180deg, rgba(57,255,20,0.014) 0 1px, transparent 2px 4px);
  mix-blend-mode: screen;
  opacity: 0.32;
}
.theme-cyberpunk .folder-card,
.theme-cyberpunk .file-card {
  background: linear-gradient(180deg, rgba(255,255,255,0.025), rgba(255,255,255,0.005)), var(--bg-card);
}
.folder-card { cursor: pointer; }
.folder-top, .file-top { display: flex; align-items: center; gap: 12px; }
.file-headings { display: flex; flex-direction: column; gap: 4px; min-width: 0; }
.card-icon {
  display: inline-flex; align-items: center; justify-content: center; min-width: 42px; height: 42px;
  padding: 0 10px; font-size: 12px; font-weight: 700; border-radius: 12px;
  background: var(--accent-main); color: #fff; box-shadow: inset 0 0 18px rgba(255,255,255,0.10);
}
.theme-cyberpunk .card-icon {
  box-shadow: inset 0 0 18px rgba(255,255,255,0.10), 0 0 18px rgba(79,124,255,0.18);
}
.theme-terminal .card-icon {
  box-shadow: inset 0 0 12px rgba(255,255,255,0.06), 0 0 14px rgba(57,255,20,0.14);
}
.card-title { font-weight: 700; word-break: break-word; }
.pagination-bar { margin-top: 14px; }
.modal-overlay { position: fixed; inset: 0; z-index: 50; display: flex; align-items: center; justify-content: center; padding: 20px; background: rgba(4, 10, 18, 0.7); backdrop-filter: blur(12px); }
.modal-card { width: min(100%, 520px); border-radius: 18px; padding: 18px; }
.auth-card { background: linear-gradient(180deg, rgba(255,255,255,0.02), rgba(255,255,255,0.01)), var(--bg-main); }
.preview-card { width: min(100%, 900px); }
.modal-hero { margin-bottom: 16px; }
.modal-body { display: flex; flex-direction: column; gap: 10px; }
.modal-footer-note { margin-top: 12px; color: var(--text-soft); text-align: center; }
.field-label { font-size: 12px; color: var(--text-soft); text-transform: uppercase; letter-spacing: 0.08em; }
.checkbox-row { display: flex; align-items: center; gap: 10px; margin-top: 4px; color: var(--text-soft); }
.file-input { padding-block: 8px; }
.image-preview { display: flex; justify-content: center; }
.image-preview img { max-width: 100%; max-height: 68vh; border-radius: 18px; }
.text-preview { max-height: 68vh; overflow: auto; padding: 16px; border-radius: 18px; background: rgba(255,255,255,0.03); border: 1px solid var(--border-main); }
.text-preview pre { margin: 0; white-space: pre-wrap; word-break: break-word; }
@media (max-width: 960px) {
  .floating-sticker { display: none; }
  .top-panel, .hero-panel { flex-direction: column; align-items: stretch; }
  .command-panel, .command-meta { align-items: flex-start; }
  .hero-stats { min-width: 0; grid-template-columns: 1fr; }
  .detail-list { overflow-x: auto; }
}
@media (max-width: 640px) {
  .app-container { padding: 16px 12px 28px; }
  .top-panel, .hero-panel, .content-panel, .modal-card { padding: 14px; border-radius: 14px; }
  .brand-panel h1, .hero-copy h2, .modal-hero h2, .empty-access-card h3 { font-size: 28px; }
  .toolbar-panel, .toolbar-left, .toolbar-right, .panel-actions, .modal-actions, .pagination-bar { flex-direction: column; align-items: stretch; }
  .primary-btn, .ghost-btn, .danger-btn, .mini-btn { width: 100%; }
  .card-grid { grid-template-columns: 1fr; }
  .view-compact .folder-card, .view-compact .file-card { flex-direction: column; align-items: stretch; }
  .view-compact .card-subtitle, .view-compact .file-meta { min-width: 0; }
}
</style>
