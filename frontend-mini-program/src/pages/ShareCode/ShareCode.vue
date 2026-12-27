<template>
  <van-nav-bar :title="t('shareCode.title')" :left-text="t('common.back')" left-arrow @click-left="router.back()" :border="false" fixed />

  <view class="share-code-page">
    <ErrorBoundary :error="error" @retry="load">
      <van-pull-refresh v-model="refreshing" @refresh="load">
        <SkeletonLoader :loading="loading" :row="6">
          <!-- 邀请码主卡 -->
          <view class="invite-header">
            <view class="invite-icon">
              <van-icon name="share" size="26" color="#fff" />
            </view>
            <view class="invite-title">{{ t('shareCode.subtitle') }}</view>
            <view class="invite-code-box" @click="copyInviteCode">
              <view class="invite-code">{{ store.inviteCode || '----' }}</view>
              <view class="copy-pill">{{ copied ? t('share.copied') : t('shareCode.tap_to_copy') }}</view>
            </view>
          </view>

          <!-- 邀请统计 -->
          <view class="invite-stats">
            <view class="stat-card">
              <view class="stat-value">{{ stats.invited_total || 0 }}</view>
              <view class="stat-label">{{ t('share.invite_count') }}</view>
            </view>
            <view class="stat-card">
              <view class="stat-value">{{ stats.rewarded_count || 0 }}</view>
              <view class="stat-label">{{ t('shareCode.activated') }}</view>
            </view>
            <view class="stat-card">
              <view class="stat-value">{{ stats.earned_points || 0 }}</view>
              <view class="stat-label">{{ t('shareCode.earned_points') }}</view>
            </view>
          </view>

          <!-- 邀请规则 -->
          <view class="section-title">{{ t('shareCode.rules_title') }}</view>
          <view class="rules-list">
            <view class="rule-item">
              <span class="rule-check"><van-icon name="success" /></span>
              <span>{{ t('shareCode.rule_invite_one') }}</span>
            </view>
            <view class="rule-item">
              <span class="rule-check"><van-icon name="success" /></span>
              <span>{{ t('shareCode.rule_daily_double') }}</span>
            </view>
            <view class="rule-item">
              <span class="rule-check"><van-icon name="success" /></span>
              <span>{{ t('shareCode.rule_badge') }}</span>
            </view>
            <view class="rule-item">
              <span class="rule-check"><van-icon name="success" /></span>
              <span>{{ t('shareCode.rule_team_cert') }}</span>
            </view>
          </view>

          <!-- 分享入口 -->
          <view class="section-title">{{ t('share.share_methods') }}</view>
          <view class="share-methods">
            <view class="share-method" @click="shareToWeChat">
              <view class="method-icon" style="background: #07c160;">
                <van-icon name="weibo" size="24" color="#fff" />
              </view>
              <span>{{ t('share.wechat') }}</span>
            </view>
            <view class="share-method" @click="shareToMoments">
              <view class="method-icon" style="background: #2ea86f;">
                <van-icon name="friends-o" size="24" color="#fff" />
              </view>
              <span>{{ t('share.wechat_moments') }}</span>
            </view>
            <view class="share-method" @click="shareToQzone">
              <view class="method-icon" style="background: #6366f1;">
                <van-icon name="qq" size="24" color="#fff" />
              </view>
              <span>{{ t('shareCode.qq_zone') }}</span>
            </view>
            <view class="share-method" @click="downloadPoster">
              <view class="method-icon" style="background: var(--su-accent);">
                <van-icon name="down" size="24" color="#fff" />
              </view>
              <span>{{ t('shareCode.download_poster') }}</span>
            </view>
          </view>

          <!-- 已邀请用户 -->
          <view class="section-title">{{ t('shareCode.invited_users') }}</view>
          <view class="invited-list">
            <view v-for="(user, idx) in invitedUsers" :key="idx" class="invited-item">
              <view class="invited-avatar">{{ user.nickname?.slice(0,1) || '?' }}</view>
              <view class="invited-info">
                <view class="invited-name">{{ user.nickname || t('shareCode.friend') }}</view>
                <view class="invited-date">{{ formatDate(user.created_at) }}</view>
              </view>
              <view class="invited-status" :class="user.is_active ? 'active' : 'pending'">
                {{ user.is_active ? t('shareCode.activated') : t('shareCode.pending') }}
              </view>
            </view>
            <van-empty v-if="!invitedUsers.length" :description="t('shareCode.no_invites')" />
          </view>
        </SkeletonLoader>
      </van-pull-refresh>
    </ErrorBoundary>
  </view>
</template>

<script setup>
import { ref, computed, onMounted } from 'vue'
import { useRouter } from 'vue-router'
import { showToast, showSuccessToast, showFailToast } from 'vant'
import { useMainStore } from '@/store'
// api/index.ts 只导出默认对象（getInviteStats 是对象方法），没有同名具名导出。
// 旧写法 `import { getInviteStats }` 会在构建期直接报 "is not exported"。
import api from '@/api'
import { recordShare } from '@/api/task'
import { userFacingError } from '@/utils/apiFailure'
import SkeletonLoader from '@/components/SkeletonLoader.vue'
import ErrorBoundary from '@/components/ErrorBoundary.vue'
import { useI18nStore } from '@/locale/i18n'

const { t } = useI18nStore()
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
    error.value = userFacingError(e, t, 'shareCode.load_failed')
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
    showFailToast(t('shareCode.no_invite_code'))
    return
  }
  if (typeof wx !== 'undefined' && wx && typeof wx.setClipboardData === 'function') {
    wx.setClipboardData({ data: code })
    copied.value = true
    showSuccessToast(t('shareCode.code_copied'))
  } else if (typeof navigator !== 'undefined' && navigator.clipboard) {
    navigator.clipboard.writeText(code)
    copied.value = true
    showSuccessToast(t('shareCode.code_copied'))
  } else {
    showFailToast(t('shareCode.copy_unsupported'))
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
      title: t('shareCode.share_text_code', { code: store.inviteCode }),
      path: sharePath,
      imageUrl: '', // 使用默认封面
      success: () => reportShare('wechat'),
    })
  } else {
    // Web fallback
    const shareUrl = `${window.location.origin}/pages/Home/Home?inviter=${store.userId}`
    if (navigator.share) {
      navigator.share({
        title: t('shareCode.brand_tagline'),
        text: t('shareCode.share_text_code', { code: store.inviteCode }),
        url: shareUrl,
      })
        .then(() => reportShare('link'))
        .catch(() => {})
    } else if (navigator.clipboard) {
      // 之前这里只弹「已复制」却从未真正复制——链接并没有到剪贴板。
      navigator.clipboard.writeText(shareUrl)
        .then(() => {
          showSuccessToast(t('shareCode.link_copied'))
          reportShare('link')
        })
        .catch(() => showFailToast(t('shareCode.copy_failed_manual')))
    } else {
      showFailToast(t('shareCode.share_unsupported'))
    }
  }
}

function shareToMoments() {
  // updateAppMessageShareData 的 success 只代表「分享卡片数据设置成功」，
  // 不代表用户真的发布了朋友圈；因此如实提示，且不上报分享任务进度。
  if (typeof wx !== 'undefined' && wx && typeof wx.updateAppMessageShareData === 'function') {
    wx.updateAppMessageShareData({
      title: t('shareCode.brand_tagline'),
      desc: t('shareCode.invite_code_desc', { code: store.inviteCode }),
      link: `/pages/Home/Home?inviter=${store.userId}`,
      success: () => showSuccessToast(t('shareCode.moments_card_set')),
    })
  } else {
    showSuccessToast(t('shareCode.share_in_wechat'))
  }
}

function shareToQzone() {
  // QQ Mini Program share
  if (typeof qq !== 'undefined' && qq && typeof qq.invoke === 'function') {
    qq.invoke('shareToQzone', {
      title: t('shareCode.brand_tagline'),
      content: t('shareCode.invite_code_desc', { code: store.inviteCode }),
      imageUrl: '',
      success: () => reportShare('qzone'),
    })
  } else {
    showSuccessToast(t('shareCode.share_in_qq'))
  }
}

function downloadPoster() {
  // 海报生成尚未接入：此前传空 filePath 调保存相册，必然失败并提示
  // 「保存失败」，让用户误以为是自己操作问题。桩能力如实标注暂未开放。
  showToast(t('shareCode.poster_unavailable'))
}

onMounted(load)
</script>

<style scoped>
.share-code-page {
  min-height: 100vh;
  padding-top: 46px;
  padding-bottom: 24px;
  background: var(--su-ground);
}

/* 邀请主卡 */
.invite-header {
  position: relative;
  background: linear-gradient(160deg, var(--su-primary-deep) 0%, var(--su-primary) 60%);
  color: #fff;
  padding: 32px 20px 36px;
  text-align: center;
  overflow: hidden;
}
.invite-icon {
  width: 56px;
  height: 56px;
  margin: 0 auto 16px;
  background: rgba(255, 255, 255, 0.16);
  border-radius: var(--su-radius-icon);
  display: flex;
  align-items: center;
  justify-content: center;
}
.invite-title {
  font-size: 20px;
  font-weight: 700;
  letter-spacing: 0.02em;
}
.invite-code-box {
  margin: 20px auto 0;
  display: inline-flex;
  align-items: center;
  gap: 14px;
  background: rgba(255, 255, 255, 0.14);
  border: 1px solid rgba(255, 255, 255, 0.22);
  border-radius: var(--su-radius-btn);
  padding: 14px 18px;
  cursor: pointer;
}
.invite-code {
  font-size: 28px;
  font-weight: 700;
  letter-spacing: 4px;
  font-family: monospace;
}
.copy-pill {
  display: inline-flex;
  align-items: center;
  height: 30px;
  padding: 0 14px;
  border-radius: 999px;
  background: var(--su-accent);
  color: #fff;
  font-size: 13px;
  font-weight: 600;
}

/* 统计 */
.invite-stats {
  display: flex;
  gap: 0;
  margin: -20px 16px 0;
  background: var(--su-surface);
  border-radius: var(--su-radius-card);
  box-shadow: var(--su-shadow);
  padding: 18px 0;
}
.stat-card {
  flex: 1;
  text-align: center;
}
.stat-card + .stat-card {
  border-left: 1px solid var(--su-line);
}
.stat-value {
  font-size: 26px;
  font-weight: 700;
  color: var(--su-primary);
}
.stat-label {
  font-size: 12px;
  color: var(--su-text-2);
  margin-top: 4px;
}

.section-title {
  font-size: 16px;
  font-weight: 600;
  color: var(--su-text-1);
  padding: 22px 16px 10px;
}

/* 规则卡 */
.rules-list {
  margin: 0 16px;
  background: var(--su-surface);
  border-radius: var(--su-radius-card);
  box-shadow: var(--su-shadow);
  padding: 4px 16px;
}
.rule-item {
  display: flex;
  align-items: center;
  gap: 12px;
  padding: 15px 0;
  font-size: 14px;
  color: var(--su-text-1);
}
.rule-item + .rule-item {
  border-top: 1px solid var(--su-line);
}
.rule-check {
  display: inline-flex;
  width: 26px;
  height: 26px;
  border-radius: 50%;
  background: var(--su-primary-tint);
  color: var(--su-primary);
  align-items: center;
  justify-content: center;
  flex: none;
}

/* 分享方式 */
.share-methods {
  display: flex;
  gap: 12px;
  padding: 0 16px;
}
.share-method {
  flex: 1;
  display: flex;
  flex-direction: column;
  align-items: center;
  gap: 10px;
  background: var(--su-surface);
  padding: 18px 8px;
  border-radius: var(--su-radius-card);
  box-shadow: var(--su-shadow);
  font-size: 12px;
  color: var(--su-text-2);
}
.method-icon {
  width: 44px;
  height: 44px;
  border-radius: 50%;
  display: flex;
  align-items: center;
  justify-content: center;
}

/* 已邀请 */
.invited-list {
  padding: 0 16px;
}
.invited-item {
  display: flex;
  align-items: center;
  gap: 12px;
  background: var(--su-surface);
  padding: 14px;
  border-radius: var(--su-radius-card);
  margin-bottom: 10px;
  box-shadow: var(--su-shadow);
}
.invited-avatar {
  width: 38px;
  height: 38px;
  border-radius: 50%;
  background: var(--su-primary);
  color: #fff;
  display: flex;
  align-items: center;
  justify-content: center;
  font-weight: 600;
  flex: none;
}
.invited-info {
  flex: 1;
  min-width: 0;
}
.invited-name {
  font-size: 14px;
  font-weight: 500;
  color: var(--su-text-1);
}
.invited-date {
  font-size: 12px;
  color: var(--su-text-3);
  margin-top: 2px;
}
.invited-status {
  font-size: 12px;
  padding: 3px 10px;
  border-radius: 999px;
}
.invited-status.active {
  background: var(--su-primary-tint);
  color: var(--su-primary);
}
.invited-status.pending {
  background: rgba(224, 163, 60, 0.16);
  color: var(--su-accent);
}
</style>
