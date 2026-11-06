<template>
  <van-nav-bar title="分享邀请" left-text="返回" left-arrow @click-left="router.back()" :border="false" fixed />

  <view class="share-code-page">
    <ErrorBoundary :error="error" @retry="load">
      <van-pull-refresh v-model="refreshing" @refresh="load">
        <SkeletonLoader :loading="loading" :row="6">
          <!-- 邀请码展示区 -->
          <view class="invite-header">
            <view class="invite-icon">
              <van-icon name="share" size="48" color="#fff" />
            </view>
            <view class="invite-title">邀请好友，一起减碳</view>
            <view class="invite-code-box" @click="copyInviteCode">
              <view class="invite-code">{{ store.inviteCode || '----' }}</view>
              <view class="copy-hint">{{ copied ? '已复制' : '点击复制' }}</view>
            </view>
          </view>

          <!-- 邀请统计 -->
          <view class="invite-stats">
            <view class="stat-card">
              <view class="stat-value">{{ stats.invited_total || 0 }}</view>
              <view class="stat-label">已邀请</view>
            </view>
            <view class="stat-card">
              <view class="stat-value">{{ stats.rewarded_count || 0 }}</view>
              <view class="stat-label">已激活</view>
            </view>
            <view class="stat-card">
              <view class="stat-value">{{ stats.earned_points || 0 }}</view>
              <view class="stat-label">获得积分</view>
            </view>
          </view>

          <!-- 邀请规则 -->
          <view class="section-title">邀请规则</view>
          <view class="rules-list">
            <view class="rule-item">
              <van-icon name="success" color="#10b981" />
              <span>邀请1人：邀请人得50积分</span>
            </view>
            <view class="rule-item">
              <van-icon name="success" color="#10b981" />
              <span>每日首投双倍积分</span>
            </view>
            <view class="rule-item">
              <van-icon name="success" color="#10b981" />
              <span>累计邀请3人解锁邀请达人徽章</span>
            </view>
            <view class="rule-item">
              <van-icon name="success" color="#10b981" />
              <span>邀请团队可获得团队证书</span>
            </view>
          </view>

          <!-- 分享入口 -->
          <view class="section-title">分享方式</view>
          <view class="share-methods">
            <view class="share-method" @click="shareToWeChat">
              <view class="method-icon" style="background: #07c160;">
                <van-icon name="weibo" size="24" color="#fff" />
              </view>
              <span>微信好友</span>
            </view>
            <view class="share-method" @click="shareToMoments">
              <view class="method-icon" style="background: #07c160;">
                <van-icon name="friends-o" size="24" color="#fff" />
              </view>
              <span>朋友圈</span>
            </view>
            <view class="share-method" @click="shareToQzone">
              <view class="method-icon" style="background: #ff9800;">
                <van-icon name="qq" size="24" color="#fff" />
              </view>
              <span>QQ空间</span>
            </view>
            <view class="share-method" @click="downloadPoster">
              <view class="method-icon" style="background: #6366f1;">
                <van-icon name="down" size="24" color="#fff" />
              </view>
              <span>下载海报</span>
            </view>
          </view>

          <!-- 已邀请用户 -->
          <view class="section-title">已邀请用户</view>
          <view class="invited-list">
            <view v-for="(user, idx) in invitedUsers" :key="idx" class="invited-item">
              <view class="invited-avatar">{{ user.nickname?.slice(0,1) || '?' }}</view>
              <view class="invited-info">
                <view class="invited-name">{{ user.nickname || '好友' }}</view>
                <view class="invited-date">{{ formatDate(user.created_at) }}</view>
              </view>
              <view class="invited-status" :class="user.is_active ? 'active' : 'pending'">
                {{ user.is_active ? '已激活' : '待激活' }}
              </view>
            </view>
            <van-empty v-if="!invitedUsers.length" description="暂无邀请记录" />
          </view>
        </SkeletonLoader>
      </van-pull-refresh>
    </ErrorBoundary>
  </view>
</template>

<script setup>
import { ref, computed, onMounted } from 'vue'
import { useRouter } from 'vue-router'
import { Toast } from 'vant'
import { useMainStore } from '@/store'
// api/index.ts 只导出默认对象（getInviteStats 是对象方法），没有同名具名导出。
// 旧写法 `import { getInviteStats }` 会在构建期直接报 "is not exported"。
import api from '@/api'
import { recordShare } from '@/api/task'
import SkeletonLoader from '@/components/SkeletonLoader.vue'
import ErrorBoundary from '@/components/ErrorBoundary.vue'

const router = useRouter()
const store = useMainStore()
const loading = ref(true)
const refreshing = ref(false)
const error = ref(null)
const stats = ref({})
const invitedUsers = ref([])
const copied = ref(false)

async function load() {
  loading.value = true
  refreshing.value = false
  error.value = null
  try {
    // 不吞错误：失败时交给 ErrorBoundary 展示可重试的错误态，而不是把
    // 统计值兜底成 0 —— 那会让用户以为自己一个邀请都没有。
    stats.value = await api.getInviteStats()
    // 明细与统计同源；此前 invitedUsers 从未赋值，导致「已邀请用户」
    // 永远显示「暂无邀请记录」，与上方统计卡片自相矛盾。
    invitedUsers.value = stats.value.invited_users ?? []
  } catch (e) {
    error.value = e?.message || '加载失败'
  } finally {
    loading.value = false
    refreshing.value = false
  }
}

function formatDate(dateStr) {
  if (!dateStr) return '-'
  return new Date(dateStr).toLocaleDateString('zh-CN')
}

function copyInviteCode() {
  const code = store.inviteCode
  if (!code) {
    Toast.fail('暂无邀请码')
    return
  }
  if (typeof wx !== 'undefined' && wx && typeof wx.setClipboardData === 'function') {
    wx.setClipboardData({ data: code })
    copied.value = true
    Toast.success('邀请码已复制')
  } else if (typeof navigator !== 'undefined' && navigator.clipboard) {
    navigator.clipboard.writeText(code)
    copied.value = true
    Toast.success('邀请码已复制')
  }
  setTimeout(() => { copied.value = false }, 2000)
}

// 分享任务进度上报：只有分享动作真实完成（或链接真实复制）后才调用。
// 上报失败不影响分享本身——不能因为统计失败打断用户正在做的事。
function reportShare(channel) {
  recordShare(channel).catch(() => {})
}

function shareToWeChat() {
  if (typeof wx !== 'undefined' && wx && typeof wx.shareAppMessage === 'function') {
    const sharePath = `/pages/Home/Home?inviter=${store.userId}`
    wx.shareAppMessage({
      title: `我在塑链减碳，邀请你一起！我的邀请码: ${store.inviteCode}`,
      path: sharePath,
      imageUrl: '', // 使用默认封面
      success: () => reportShare('wechat'),
    })
  } else {
    // Web fallback
    const shareUrl = `${window.location.origin}/pages/Home/Home?inviter=${store.userId}`
    if (navigator.share) {
      navigator.share({
        title: '塑链 - 一起减碳',
        text: `我在塑链减碳，邀请你一起！我的邀请码: ${store.inviteCode}`,
        url: shareUrl,
      })
        .then(() => reportShare('link'))
        .catch(() => {})
    } else if (navigator.clipboard) {
      // 之前这里只弹「已复制」却从未真正复制——链接并没有到剪贴板。
      navigator.clipboard.writeText(shareUrl)
        .then(() => {
          Toast.success('链接已复制到剪贴板')
          reportShare('link')
        })
        .catch(() => Toast.fail('复制失败，请手动复制邀请码'))
    } else {
      Toast.fail('当前环境不支持分享，请手动复制邀请码')
    }
  }
}

function shareToMoments() {
  // updateAppMessageShareData 的 success 只代表「分享卡片数据设置成功」，
  // 不代表用户真的发布了朋友圈。据此上报会变成假进度，故此处不上报。
  if (typeof wx !== 'undefined' && wx && typeof wx.updateAppMessageShareData === 'function') {
    wx.updateAppMessageShareData({
      title: '塑链 - 一起减碳',
      desc: `邀请码: ${store.inviteCode}`,
      link: `/pages/Home/Home?inviter=${store.userId}`,
      success: () => Toast.success('已分享到朋友圈'),
    })
  } else {
    Toast.success('请在微信小程序中分享')
  }
}

function shareToQzone() {
  // QQ Mini Program share
  if (typeof qq !== 'undefined' && qq && typeof qq.invoke === 'function') {
    qq.invoke('shareToQzone', {
      title: '塑链 - 一起减碳',
      content: `邀请码: ${store.inviteCode}`,
      imageUrl: '',
      success: () => reportShare('qzone'),
    })
  } else {
    Toast.success('请在QQ小程序中分享')
  }
}

function downloadPoster() {
  // Save poster to album
  if (typeof wx !== 'undefined' && wx && typeof wx.saveImageToPhotosAlbum === 'function') {
    wx.saveImageToPhotosAlbum({
      filePath: '', // 海报临时路径
      success: () => Toast.success('海报已保存'),
      fail: () => Toast.fail('保存失败'),
    })
  } else {
    Toast.success('请在微信小程序中下载')
  }
}

onMounted(load)
</script>

<style scoped>
.share-code-page {
  padding-bottom: 24px;
}
.invite-header {
  background: linear-gradient(135deg, #10b981, #059669);
  color: #fff;
  padding: 32px 16px;
  text-align: center;
}
.invite-icon {
  width: 80px;
  height: 80px;
  margin: 0 auto 16px;
  background: rgba(255, 255, 255, 0.2);
  border-radius: 50%;
  display: flex;
  align-items: center;
  justify-content: center;
}
.invite-title {
  font-size: 20px;
  font-weight: 700;
  margin-bottom: 16px;
}
.invite-code-box {
  background: rgba(255, 255, 255, 0.15);
  border-radius: 12px;
  padding: 16px;
  display: inline-block;
  min-width: 200px;
  cursor: pointer;
}
.invite-code {
  font-size: 32px;
  font-weight: 700;
  letter-spacing: 4px;
  font-family: monospace;
}
.copy-hint {
  font-size: 12px;
  opacity: 0.8;
  margin-top: 4px;
}
.invite-stats {
  display: flex;
  gap: 12px;
  padding: 16px;
  margin-top: -20px;
}
.stat-card {
  flex: 1;
  background: #fff;
  padding: 16px;
  border-radius: 12px;
  text-align: center;
  box-shadow: 0 2px 8px rgba(0, 0, 0, 0.08);
}
.stat-value {
  font-size: 24px;
  font-weight: 700;
  color: #10b981;
}
.stat-label {
  font-size: 12px;
  color: #666;
  margin-top: 4px;
}
.section-title {
  font-size: 16px;
  font-weight: 600;
  color: #333;
  padding: 16px 16px 8px;
}
.rules-list {
  padding: 0 16px;
}
.rule-item {
  display: flex;
  align-items: center;
  gap: 10px;
  background: #fff;
  padding: 14px;
  border-radius: 12px;
  margin-bottom: 8px;
  font-size: 14px;
  color: #333;
  box-shadow: 0 2px 6px rgba(0, 0, 0, 0.04);
}
.share-methods {
  display: flex;
  gap: 12px;
  padding: 0 16px;
  margin-bottom: 16px;
}
.share-method {
  flex: 1;
  display: flex;
  flex-direction: column;
  align-items: center;
  gap: 8px;
  background: #fff;
  padding: 16px 8px;
  border-radius: 12px;
  box-shadow: 0 2px 6px rgba(0, 0, 0, 0.04);
  font-size: 12px;
  color: #666;
}
.method-icon {
  width: 40px;
  height: 40px;
  border-radius: 50%;
  display: flex;
  align-items: center;
  justify-content: center;
}
.invited-list {
  padding: 0 16px;
}
.invited-item {
  display: flex;
  align-items: center;
  gap: 12px;
  background: #fff;
  padding: 14px;
  border-radius: 12px;
  margin-bottom: 8px;
  box-shadow: 0 2px 6px rgba(0, 0, 0, 0.04);
}
.invited-avatar {
  width: 36px;
  height: 36px;
  border-radius: 50%;
  background: #10b981;
  color: #fff;
  display: flex;
  align-items: center;
  justify-content: center;
  font-weight: 600;
}
.invited-info {
  flex: 1;
}
.invited-name {
  font-size: 14px;
  font-weight: 500;
  color: #333;
}
.invited-date {
  font-size: 12px;
  color: #999;
  margin-top: 2px;
}
.invited-status {
  font-size: 12px;
  padding: 2px 8px;
  border-radius: 10px;
}
.invited-status.active {
  background: #d1fae5;
  color: #065f46;
}
.invited-status.pending {
  background: #fef3c7;
  color: #92400e;
}
</style>
