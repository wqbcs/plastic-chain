<template>
  <van-popup
    v-model:show="visible"
    position="bottom"
    round
    :close-on-click-overlay="false"
    class="satisfaction-popup"
    @closed="onClosed"
  >
    <!-- 感谢态 -->
    <div v-if="done" class="sat-thanks">
      <van-icon name="checked" class="sat-thanks-icon" />
      <div class="sat-thanks-title">感谢您的反馈！</div>
      <div class="sat-thanks-sub">您的声音会帮助我们把塑链做得更好 ♻</div>
    </div>

    <!-- 调研态 -->
    <div v-else class="sat-body">
      <div class="sat-header">
        <div>
          <div class="sat-title">帮我们做得更好</div>
          <div class="sat-sub">30 秒，告诉我们您的真实感受</div>
        </div>
        <van-icon name="cross" class="sat-close" role="button" aria-label="稍后再说" @click="onSkip" />
      </div>

      <!-- NPS：0-10 推荐意愿 -->
      <div class="sat-section">
        <div class="sat-q">您有多大可能将「塑链」推荐给朋友或同学？</div>
        <div class="sat-nps" role="radiogroup" aria-label="推荐意愿 0 到 10 分">
          <button
            v-for="n in 11"
            :key="n - 1"
            type="button"
            class="sat-nps-btn"
            :class="[zoneOf(n - 1), { active: npsScore === n - 1 }]"
            :aria-label="`推荐意愿 ${n - 1} 分`"
            :aria-pressed="npsScore === n - 1"
            @click="onPickNps(n - 1)"
          >
            {{ n - 1 }}
          </button>
        </div>
        <div class="sat-nps-legend">
          <span class="detractor">贬损者</span>
          <span class="passive">被动者</span>
          <span class="promoter">推荐者</span>
        </div>
        <div class="sat-nps-scale">
          <span>非常不可能</span>
          <span>非常可能</span>
        </div>
      </div>

      <!-- CSAT：1-5 满意度 -->
      <div class="sat-section">
        <div class="sat-q">您对本次回收 / 兑换体验的满意度？</div>
        <van-rate
          v-model="csatScore"
          :count="5"
          :size="28"
          color="#ffd21e"
          void-icon="star"
          void-color="#dee0e3"
          class="sat-rate"
        />
        <div class="sat-rate-label">{{ csatLabel }}</div>
      </div>

      <!-- 评论（可选） -->
      <div class="sat-section">
        <van-field
          v-model="comment"
          type="textarea"
          rows="2"
          maxlength="200"
          show-word-limit
          placeholder="还有什么想对我们说的？（选填）"
          class="sat-comment"
        />
      </div>

      <div class="sat-footer">
        <van-button
          type="primary"
          block
          round
          :loading="submitting"
          :disabled="!canSubmit"
          @click="onSubmit"
        >
          提交反馈
        </van-button>
        <div class="sat-later" role="button" @click="onSkip">暂不反馈</div>
      </div>
    </div>
  </van-popup>
</template>

<script setup>
/**
 * SatisfactionSurvey - UX-4 NPS·CSI 全局调研弹层（C 端）
 *
 * 交互参考（不重复造轮子）：
 *   - 小桔 NPS 组件：0-10 推荐意愿色阶（贬损/被动/推荐三区）、多场景弹出、关闭后 30 天不再打扰。
 *   - Formbricks 调研疲劳治理：30 天节流（后端 ErrSatisfactionThrottled）+ 前端本地不重复弹出。
 *
 * 行为：
 *   - 仅在已登录态弹出（api.authToken 非空），避免对游客反复索要。
 *   - 启动后延迟 ~700ms 弹出，先向服务端 can-submit 探活，节流则不打扰。
 *   - 用户在「稍后再说 / 暂不反馈 / 关闭」时写入本地 30 天标记，期间不再弹出（服务端仅在真正提交后节流）。
 *   - 可访问性：NPS 按钮具备 aria-label / aria-pressed，大点击区；CSAT 用 van-rate 原生 a11y。
 */
import { ref, computed, onMounted } from 'vue'
import { Toast } from 'vant'
import api from '@/api'
import { canSubmit, submitSatisfaction } from '@/api/satisfaction'

const DISMISS_KEY = 'satisfaction_dismissed_at'
const DISMISS_WINDOW = 30 * 24 * 3600 * 1000

const visible = ref(false)
const done = ref(false)
const submitting = ref(false)
const npsScore = ref(null)
const csatScore = ref(null)
const comment = ref('')

const canSubmitBtn = computed(() => npsScore.value !== null || csatScore.value !== null)

const csatLabel = computed(() => {
  const map = { 1: '很不满意', 2: '不满意', 3: '一般', 4: '满意', 5: '非常满意' }
  return csatScore.value ? map[csatScore.value] : ''
})

function zoneOf(n) {
  if (n <= 6) return 'detractor'
  if (n <= 8) return 'passive'
  return 'promoter'
}

function onPickNps(n) {
  npsScore.value = npsScore.value === n ? null : n
}

// ===== 本地存储（wx 优先，localStorage 降级），仅用于「跳过」标记 =====
function storeGet(key) {
  try {
    if (typeof wx !== 'undefined' && wx.getStorageSync) {
      const v = wx.getStorageSync(key)
      return v == null ? null : v
    }
  } catch (e) {
    /* ignore */
  }
  try {
    return localStorage.getItem(key)
  } catch (e) {
    return null
  }
}
function storeSet(key, val) {
  try {
    if (typeof wx !== 'undefined' && wx.setStorageSync) {
      wx.setStorageSync(key, val)
      return
    }
  } catch (e) {
    /* ignore */
  }
  try {
    localStorage.setItem(key, val)
  } catch (e) {
    /* ignore */
  }
}
function isDismissedRecently() {
  const t = Number(storeGet(DISMISS_KEY) || 0)
  if (!t) return false
  return Date.now() - t < DISMISS_WINDOW
}
function markDismissed() {
  storeSet(DISMISS_KEY, String(Date.now()))
}

onMounted(() => {
  // 游客态不打扰
  if (!api.authToken.value) return
  if (isDismissedRecently()) return
  // 延迟弹出，避免进入页面瞬间打扰
  setTimeout(maybeShow, 700)
})

async function maybeShow() {
  try {
    const data = await canSubmit()
    if (data && data.can_submit) visible.value = true
  } catch (e) {
    // 探活失败（如 401 刷新中）静默，下次启动再试
  }
}

async function onSubmit() {
  if (!canSubmitBtn.value || submitting.value) return
  submitting.value = true
  try {
    const result = await submitSatisfaction({
      scope: 'global',
      nps_score: npsScore.value,
      csat_score: csatScore.value,
      comment: comment.value || '',
    })
    if (result && result.throttled) {
      Toast(result.message || '您最近已参与调研，感谢支持')
      markDismissed()
      visible.value = false
      return
    }
    done.value = true
    setTimeout(() => {
      visible.value = false
    }, 1600)
  } catch (e) {
    Toast('提交失败，请稍后再试')
  } finally {
    submitting.value = false
  }
}

function onSkip() {
  markDismissed()
  visible.value = false
}

function onClosed() {
  // 弹层关闭后复位内部态（感谢态展示完也走这里）
  if (!visible.value) {
    done.value = false
    npsScore.value = null
    csatScore.value = null
    comment.value = ''
  }
}
</script>

<style scoped>
.satisfaction-popup {
  max-height: 86vh;
  overflow-y: auto;
  padding: 24rpx 28rpx calc(28rpx + env(safe-area-inset-bottom));
  box-sizing: border-box;
}
.sat-body {
  display: flex;
  flex-direction: column;
  gap: 28rpx;
}
.sat-header {
  display: flex;
  align-items: flex-start;
  justify-content: space-between;
}
.sat-title {
  font-size: 34rpx;
  font-weight: 700;
  color: #212121;
}
.sat-sub {
  margin-top: 6rpx;
  font-size: 24rpx;
  color: #909399;
}
.sat-close {
  font-size: 40rpx;
  color: #c0c4cc;
  padding: 4rpx;
}
.sat-section {
  display: flex;
  flex-direction: column;
}
.sat-q {
  font-size: 28rpx;
  color: #303133;
  font-weight: 600;
  margin-bottom: 16rpx;
}
.sat-nps {
  display: flex;
  flex-wrap: wrap;
  gap: 12rpx;
}
.sat-nps-btn {
  width: 64rpx;
  height: 64rpx;
  border-radius: 12rpx;
  border: 2rpx solid #ebedf0;
  background: #f7f8fa;
  color: #323233;
  font-size: 26rpx;
  font-weight: 600;
  display: flex;
  align-items: center;
  justify-content: center;
  transition: transform 0.08s ease;
}
.sat-nps-btn:active {
  transform: scale(0.92);
}
.sat-nps-btn.active.detractor {
  background: #ee0a24;
  border-color: #ee0a24;
  color: #fff;
}
.sat-nps-btn.active.passive {
  background: #ff976a;
  border-color: #ff976a;
  color: #fff;
}
.sat-nps-btn.active.promoter {
  background: #07c160;
  border-color: #07c160;
  color: #fff;
}
.sat-nps-legend {
  display: flex;
  justify-content: space-between;
  margin-top: 12rpx;
  font-size: 20rpx;
}
.sat-nps-legend .detractor {
  color: #ee0a24;
}
.sat-nps-legend .passive {
  color: #ff976a;
}
.sat-nps-legend .promoter {
  color: #07c160;
}
.sat-nps-scale {
  display: flex;
  justify-content: space-between;
  margin-top: 4rpx;
  font-size: 20rpx;
  color: #c0c4cc;
}
.sat-rate {
  padding: 4rpx 0;
}
.sat-rate-label {
  margin-top: 8rpx;
  font-size: 24rpx;
  color: #909399;
  min-height: 32rpx;
}
.sat-comment {
  background: #f7f8fa;
  border-radius: 12rpx;
  padding: 4rpx 8rpx;
}
.sat-footer {
  display: flex;
  flex-direction: column;
  align-items: center;
  gap: 16rpx;
  margin-top: 4rpx;
}
.sat-later {
  font-size: 24rpx;
  color: #909399;
  padding: 8rpx;
}
.sat-thanks {
  display: flex;
  flex-direction: column;
  align-items: center;
  gap: 16rpx;
  padding: 48rpx 0;
}
.sat-thanks-icon {
  font-size: 96rpx;
  color: #07c160;
}
.sat-thanks-title {
  font-size: 32rpx;
  font-weight: 700;
  color: #212121;
}
.sat-thanks-sub {
  font-size: 24rpx;
  color: #909399;
}
</style>
