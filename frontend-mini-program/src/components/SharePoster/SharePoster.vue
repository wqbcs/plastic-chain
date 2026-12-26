/**
 * 分享海报组件 - 生成碳减排分享图
 * 参考: 支付宝"蚂蚁森林"分享海报模式
 */
<template>
  <view class="share-poster">
    <canvas
      type="2d"
      :id="canvasId"
      :style="{ width: width + 'px', height: height + 'px' }"
    />
  </view>
</template>

<script setup>
import { ref, onMounted, defineProps } from 'vue'
import { useI18nStore } from '@/locale/i18n'

const { t, locale } = useI18nStore()

const props = defineProps({
  data: {
    type: Object,
    required: true,
    // personal: { nickname, carbon_kg, date, level }
    // team:     { nickname(团队名), carbon_kg, members, rank, tier, date }
  },
  width: {
    type: Number,
    default: 375,
  },
  height: {
    type: Number,
    default: 667,
  },
  // variant: 海报版式。'personal'（默认，"我的减碳贡献"卡）/ 'team'（团队卡：
  // 团队名 + 成员数 + 排名 + 徽章）。同一 canvas 引擎按 variant 切换标题与
  // 统计行，老调用方（Trace/MyImpact）不传 → 保持个人版式，零回归。
  variant: {
    type: String,
    default: 'personal',
  },
})

const canvasId = ref(`poster-${Date.now()}`)
let canvas = null
let ctx = null

async function draw() {
  // H5 浏览器无 uni 运行时：跳过小程序 canvas 查询，画布留空但不抛错。
  if (typeof uni === 'undefined' || !uni.createSelectorQuery) return
  const query = uni.createSelectorQuery()
  query.select(`#${canvasId.value}`)
    .fields({ node: true, size: true })
    .exec((res) => {
      if (!res[0]) return
      canvas = res[0].node
      ctx = canvas.getContext('2d')
      
      const dpr = uni.getSystemInfoSync().pixelRatio
      canvas.width = props.width * dpr
      canvas.height = props.height * dpr
      ctx.scale(dpr, dpr)
      
      renderPoster()
    })
}

function renderPoster() {
  if (!ctx) return

  // Background gradient
  const gradient = ctx.createLinearGradient(0, 0, 0, props.height)
  gradient.addColorStop(0, '#10b981')
  gradient.addColorStop(1, '#059669')
  ctx.fillStyle = gradient
  ctx.fillRect(0, 0, props.width, props.height)

  const d = props.data || {}
  const isTeam = props.variant === 'team'

  ctx.fillStyle = '#fff'
  ctx.textAlign = 'center'

  // Title (variant-aware: 团队卡 vs 个人卡)
  ctx.font = 'bold 28px sans-serif'
  const title = isTeam ? t('sharePoster.team_title') : t('sharePoster.personal_title')
  ctx.fillText(title, props.width / 2, 80)

  // Carbon value (shared: 团队/个人的核心数字)
  ctx.font = 'bold 64px sans-serif'
  ctx.fillText(`${Number(d.carbon_kg || 0).toFixed(1)}`, props.width / 2, 160)
  ctx.font = '18px sans-serif'
  ctx.fillText('kg CO₂', props.width / 2, 190)

  // Identity line (团队名 vs 昵称)
  ctx.font = '20px sans-serif'
  const identity = d.nickname || (isTeam ? t('sharePoster.team_fallback') : t('sharePoster.user_fallback'))
  ctx.fillText(identity, props.width / 2, 240)

  // Stats — variant-aware：团队卡展示 成员/排名/徽章；个人卡展示 投放/积分
  ctx.font = '14px sans-serif'
  if (isTeam) {
    // 成员数（缺失省略，不编造）
    if (d.members) {
      ctx.fillText(t('sharePoster.members', { count: d.members }), props.width / 2, 280)
    }
    // 排名（缺失省略）
    if (d.rank) {
      ctx.fillText(t('sharePoster.rank', { rank: d.rank }), props.width / 2, 305)
    }
    // 徽章（缺失省略）
    if (d.tier) {
      ctx.fillText(t('sharePoster.tier', { tier: d.tier }), props.width / 2, 330)
    }
  } else {
    // 个人卡：累计投放 + 积分（缺失省略，不编造 0）
    if (d.recycles) {
      ctx.fillText(t('sharePoster.recycles', { count: d.recycles }), props.width / 2, 280)
    }
    if (d.points) {
      ctx.fillText(t('sharePoster.points', { points: d.points }), props.width / 2, 310)
    }
  }

  // Date
  ctx.font = '12px sans-serif'
  ctx.fillStyle = 'rgba(255,255,255,0.7)'
  ctx.fillText(t('sharePoster.generated_at', { date: d.date || new Date().toLocaleDateString(locale.value) }), props.width / 2, props.height - 100)

  // Logo
  ctx.font = 'bold 16px sans-serif'
  ctx.fillStyle = '#fff'
  ctx.fillText(t('sharePoster.brand'), props.width / 2, props.height - 60)
}

// toDataURL exports the rendered poster as a PNG data URL so the C-end can
// share it to the WeChat moment / friends (the 履历可分享 flywheel). It is a
// no-op (returns "") when the canvas is not in the mini-program runtime or the
// native export is unavailable — a failed export must never crash the share
// flow; the caller falls back to a toast. The async signature keeps the
// component runtime-agnostic (jsdom test env has no native canvas).
async function toDataURL() {
  if (!canvas) {
    return ""
  }
  try {
    return canvas.toDataURL("image/png")
  } catch (err) {
    return ""
  }
}

defineExpose({ toDataURL })

onMounted(draw)
</script>

<style scoped>
.share-poster {
  display: flex;
  justify-content: center;
  padding: 20px;
}
</style>
