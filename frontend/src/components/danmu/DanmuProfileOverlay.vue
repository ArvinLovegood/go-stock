<script setup>
import { NButton, NIcon, NInput } from 'naive-ui'
import { ChatboxOutline } from '@vicons/ionicons5'
import { avatarChar, avatarColor } from './danmuFormat'

const nickname = defineModel('nickname', { type: String, default: '' })
const avatar = defineModel('avatar', { type: String, default: '' })

defineProps({
  showLogin: { type: Boolean, default: false },
  showProfile: { type: Boolean, default: false },
  themeVars: { type: Object, required: true },
  myUsername: { type: String, default: '' },
  uploadingAvatar: { type: Boolean, default: false },
  profileSaving: { type: Boolean, default: false },
})

const emit = defineEmits(['login', 'pick-avatar', 'cancel-profile', 'save-profile'])
</script>

<template>
  <!-- 登录蒙版：未登录时遮住消息列表与输入区，header 保持可见以便关闭抽屉 -->
  <div v-if="showLogin" class="danmu-login-overlay" :style="{ background: themeVars.cardColor }">
    <div class="danmu-login-icon">
      <NIcon :component="ChatboxOutline" size="44"/>
    </div>
    <div class="danmu-login-title" :style="{ color: themeVars.textColorBase }">登录后查看项目公告和通知</div>
    <div class="danmu-login-desc" :style="{ color: themeVars.textColor3 }">
      与社区用户实时互动，分享 AI 分析与投资灵感
    </div>
    <NButton type="info" @click="emit('login')">立即登录 / 注册</NButton>
  </div>

  <!-- 昵称 / 头像设置蒙版：面板内呈现，头像经图床上传，保存到账号资料（新消息起生效） -->
  <div v-if="showProfile" class="danmu-login-overlay" :style="{ background: themeVars.cardColor }">
    <div class="danmu-profile-title" :style="{ color: themeVars.textColorBase }">设置昵称与头像</div>
    <div class="danmu-avatar-preview" :style="{ background: avatarColor(myUsername) }">
      <span v-if="!avatar">{{ avatarChar(nickname || myUsername) }}</span>
      <img v-else :src="avatar" alt=""/>
    </div>
    <NButton size="small" :loading="uploadingAvatar" @click="emit('pick-avatar')">上传新头像（8MB 内图片）</NButton>
    <NButton v-if="avatar" quaternary size="tiny" @click="avatar = ''">移除头像</NButton>
    <NInput v-model:value="nickname" placeholder="昵称（留空则显示用户名）" maxlength="100"
            clearable style="width: 240px"/>
    <n-space :size="8">
      <NButton quaternary @click="emit('cancel-profile')">取消</NButton>
      <NButton type="info" :loading="profileSaving" @click="emit('save-profile')">保存</NButton>
    </n-space>
    <n-text depth="3" style="font-size: 12px">头像通过免费图床保存；保存后从你发送的下一条消息起生效</n-text>
  </div>
</template>

<style scoped src="./danmu-chat-drawer.css"></style>
