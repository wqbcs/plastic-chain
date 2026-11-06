<template>
  <!-- OP-3 微动画层（Vant + CSS3，300–500ms，可降级）。
       覆盖全屏、pointer-events:none，仅展示一次性轻量反馈，不阻断交互。 -->
  <view
    class="game-fx-root"
    :class="{ 'is-reduced': reducedMotion }"
    v-if="activeFx"
    :key="activeFx.id"
  >
    <!-- 积分到账：烟花（中心扩散光点 + 文案）。
         UX-7 减弱动效下不渲染扩散光点，只留静态文案 —— 去掉运动、保留信息。 -->
    <view v-if="activeFx.sub === 'POINTS_CREDITED'" class="fx-firework">
      <template v-if="!reducedMotion">
        <view class="fx-spark fx-spark-1" />
        <view class="fx-spark fx-spark-2" />
        <view class="fx-spark fx-spark-3" />
        <view class="fx-spark fx-spark-4" />
      </template>
      <view class="fx-amount">{{ t('gameFx.points_credited_fx', { amount: activeFx.data.amount || 0 }) }}</view>
    </view>

    <!-- 每日首投加倍 / 连续徽章：徽章微光 -->
    <view v-else-if="activeFx.sub === 'DAILY_BONUS' || activeFx.sub === 'STREAK'" class="fx-badge-glow">
      <van-icon name="medal" class="fx-badge-icon" />
      <view class="fx-badge-text">
        {{ activeFx.sub === 'STREAK' ? t('gameFx.streak') : t('gameFx.daily_bonus') }}
      </view>
    </view>

    <!-- 等级提升 / 里程碑：上升光带 -->
    <view v-else-if="activeFx.sub === 'LEVEL_UP' || activeFx.sub === 'MILESTONE'" class="fx-levelup">
      <view class="fx-level-band" />
      <view class="fx-level-text">
        {{ activeFx.sub === 'MILESTONE' ? t('gameFx.milestone_celebrate') : t('gameFx.level_up_with', { level: activeFx.data.level || '' }) }}
      </view>
    </view>
  </view>
</template>

<script setup>
import { ref, watch } from 'vue'
import { useGamificationStore } from '@/store/gamification'
import { useA11yPrefs, useAnnouncer } from '@/composables/useA11y'
import { useI18nStore } from '@/locale/i18n'

const { t } = useI18nStore()
const gamificationStore = useGamificationStore()
const { reducedMotion } = useA11yPrefs()
const { polite } = useAnnouncer()
const activeFx = ref(null)
let timer = null

/** 动画时长：完整动效 500ms；减弱动效不做运动，改为静态停留更久，留出阅读时间。 */
const FULL_MS = 500
const REDUCED_MS = 1500

/** 把一条特效翻译成读屏/减弱动效下的等价文案（信息不因关动画而丢失）。 */
function fxText(fx) {
  if (!fx) return ''
  if (fx.sub === 'POINTS_CREDITED') return t('gameFx.points_credited_aria', { amount: fx.data?.amount || 0 })
  if (fx.sub === 'DAILY_BONUS') return t('gameFx.daily_bonus')
  if (fx.sub === 'STREAK') return t('gameFx.streak')
  if (fx.sub === 'MILESTONE') return t('gameFx.milestone')
  if (fx.sub === 'LEVEL_UP') {
    return fx.data?.level ? t('gameFx.level_up_with', { level: fx.data.level }) : t('gameFx.level_up')
  }
  return ''
}

// 监听 fxQueue：取队首播放，播放完成后消费并播放下一个。
watch(
  () => gamificationStore.fxQueue,
  (queue) => {
    if (activeFx.value || !queue || !queue.length) return
    playNext()
  },
  { deep: true }
)

function playNext() {
  const queue = gamificationStore.fxQueue
  if (!queue || !queue.length) return
  const next = queue[0]
  activeFx.value = next

  // 无论动效开关如何，都走 aria-live 播报一次：
  // 读屏用户看不到烟花，减弱动效用户看不到运动，文案是他们唯一的信息来源。
  const text = fxText(next)
  if (text) polite(text)

  // 动画/停留结束后移除；失败或超时都会被下一次 clearTimeout 安全清理。
  if (timer) clearTimeout(timer)
  timer = setTimeout(() => {
    gamificationStore.consumeFx(next.id)
    activeFx.value = null
    // 若仍有 pending，继续播放下一个。
    if (gamificationStore.fxQueue.length) playNext()
  }, reducedMotion.value ? REDUCED_MS : FULL_MS)
}
</script>

<style scoped>
.game-fx-root {
  position: fixed;
  inset: 0;
  z-index: 3000;
  pointer-events: none;
  display: flex;
  align-items: center;
  justify-content: center;
}
.fx-amount {
  font-size: 28px;
  font-weight: 700;
  color: #ff9800;
  text-shadow: 0 2px 8px rgba(0, 0, 0, 0.18);
  animation: fx-pop 0.5s ease;
}
.fx-firework {
  position: relative;
  width: 160px;
  height: 160px;
}
.fx-spark {
  position: absolute;
  top: 50%;
  left: 50%;
  width: 10px;
  height: 10px;
  border-radius: 50%;
  background: #ffd54f;
  animation: fx-spark 0.5s ease-out forwards;
}
.fx-spark-1 { transform: translate(-50%, -50%); animation-name: fx-spark-1; }
.fx-spark-2 { transform: translate(-50%, -50%); animation-name: fx-spark-2; }
.fx-spark-3 { transform: translate(-50%, -50%); animation-name: fx-spark-3; }
.fx-spark-4 { transform: translate(-50%, -50%); animation-name: fx-spark-4; }

.fx-badge-glow { text-align: center; animation: fx-pop 0.5s ease; }
.fx-badge-icon { font-size: 56px; color: #ffc107; }
.fx-badge-text { margin-top: 8px; font-size: 18px; color: #333; font-weight: 600; }

.fx-levelup { text-align: center; animation: fx-pop 0.5s ease; }
.fx-level-band {
  width: 220px;
  height: 6px;
  margin: 0 auto 10px;
  border-radius: 3px;
  background: linear-gradient(90deg, #4caf50, #8bc34a);
}
.fx-level-text { font-size: 18px; color: #2e7d32; font-weight: 600; }

/* UX-7 减弱动效：只掐掉「运动」，元素、配色、文案一概保留。
   用 0.001ms 而非 none —— animationend / transitionend 仍会触发，
   依赖这些事件收尾的逻辑不会被静默挂死（a11y 社区通行做法）。 */
.game-fx-root.is-reduced,
.game-fx-root.is-reduced * {
  animation-duration: 0.001ms !important;
  animation-iteration-count: 1 !important;
  transition-duration: 0.001ms !important;
}

@keyframes fx-pop {
  0% { transform: scale(0.6); opacity: 0; }
  40% { transform: scale(1.08); opacity: 1; }
  100% { transform: scale(1); opacity: 1; }
}
@keyframes fx-spark-1 { to { transform: translate(-50%, -50%) translate(0, -60px); opacity: 0; } }
@keyframes fx-spark-2 { to { transform: translate(-50%, -50%) translate(60px, 0); opacity: 0; } }
@keyframes fx-spark-3 { to { transform: translate(-50%, -50%) translate(0, 60px); opacity: 0; } }
@keyframes fx-spark-4 { to { transform: translate(-50%, -50%) translate(-60px, 0); opacity: 0; } }
</style>
