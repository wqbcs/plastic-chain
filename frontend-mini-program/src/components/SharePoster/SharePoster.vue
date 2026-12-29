/**
 * 分享海报组件 - 生成碳减排分享图
 * 参考: 支付宝"蚂蚁森林"分享海报模式
 */
<template>
  <view class="share-poster">
    <!-- 小程序运行时：原生 canvas（可 toDataURL 导出成图） -->
    <canvas
      v-if="isMiniProgram"
      type="2d"
      :id="canvasId"
      :style="{ width: width + 'px', height: height + 'px' }"
    />
    <!-- H5 / 浏览器：同一套文案的 HTML 海报。
         为什么需要：canvas 分支在无 uni 运行时的环境里 draw() 会直接 return，
         留下一块 375×667 的纯空白 —— 在 390 宽的手机上等于把「生成分享卡」按钮
         挤到一屏以外。这里用同一份数据渲染可读版本，H5 端才不是个空壳。 -->
    <view v-else class="poster-fallback" :aria-label="titleText">
      <div class="pf-kicker">{{ titleText }}</div>
      <div class="pf-value">
        {{ carbonText }}<span class="pf-unit">{{ unit }}</span>
      </div>
      <div class="pf-name">{{ identityText }}</div>
      <div v-if="statLines.length" class="pf-stats">
        <span v-for="(line, i) in statLines" :key="i">{{ line }}</span>
      </div>
      <div class="pf-foot">
        <img v-if="qr" class="pf-qr" :src="qr" :alt="t('sharedCarbon.qr_alt')" />
        <span>{{ dateText }}</span>
        <span class="pf-brand">{{ t('sharePoster.brand') }}</span>
      </div>
    </view>
  </view>
</template>

<script setup>
import { computed, ref, onMounted } from 'vue'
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
  // 分享链接的二维码图片地址（后端 /open/qr/share-link 出图）。
  // 只在 H5 的 HTML 海报里渲染：小程序 canvas 画 QR 需要先下载图片再 drawImage，
  // 那条路径尚未实现，传空即不画 —— 不允许出现「有个方框但扫不出来」。
  qr: {
    type: String,
    default: '',
  },
  // 碳量单位。必须由调用方给（t('myImpact.kg_co2e')），不能在这里写死：
  // 同一屏里顶部大卡写 CO₂e、海报写 CO₂ 就是自相矛盾的数据错误，
  // 而这个组件同时被 Trace / MyImpact / 团队卡复用，单位只能有一个来源。
  unit: {
    type: String,
    default: 'kg CO₂e',
  },
})

const canvasId = ref(`poster-${Date.now()}`)
let canvas = null
let ctx = null

// 运行期判定一次即可：H5 与小程序不会在同一次运行里互换
const isMiniProgram = typeof uni !== 'undefined' && !!uni.createSelectorQuery
const isTeam = computed(() => props.variant === 'team')

// 下面四个 computed 与 renderPoster() 里画的文案一一对应，
// 保证 H5 预览与小程序导出的海报说的是同一句话。
const titleText = computed(() =>
  isTeam.value ? t('sharePoster.team_title') : t('sharePoster.personal_title')
)
const carbonText = computed(() => Number((props.data || {}).carbon_kg || 0).toFixed(1))
const identityText = computed(() => {
  const d = props.data || {}
  return d.nickname || (isTeam.value ? t('sharePoster.team_fallback') : t('sharePoster.user_fallback'))
})
const statLines = computed(() => {
  const d = props.data || {}
  const out = []
  if (isTeam.value) {
    if (d.members) out.push(t('sharePoster.members', { count: d.members }))
    if (d.rank) out.push(t('sharePoster.rank', { rank: d.rank }))
    if (d.tier) out.push(t('sharePoster.tier', { tier: d.tier }))
  } else {
    // 缺失省略，不编造 0
    if (d.recycles) out.push(t('sharePoster.recycles', { count: d.recycles }))
    if (d.points) out.push(t('sharePoster.points', { points: d.points }))
  }
  return out
})
const dateText = computed(() => {
  const d = props.data || {}
  return t('sharePoster.generated_at', {
    date: d.date || new Date().toLocaleDateString(locale.value),
  })
})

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

  ctx.fillStyle = '#fff'
  ctx.textAlign = 'center'

  // Title (variant-aware: 团队卡 vs 个人卡)
  ctx.font = 'bold 28px sans-serif'
  ctx.fillText(titleText.value, props.width / 2, 80)

  // Carbon value (shared: 团队/个人的核心数字)
  ctx.font = 'bold 64px sans-serif'
  ctx.fillText(carbonText.value, props.width / 2, 160)
  ctx.font = '18px sans-serif'
  ctx.fillText(props.unit, props.width / 2, 190)

  // Identity line (团队名 vs 昵称)
  ctx.font = '20px sans-serif'
  ctx.fillText(identityText.value, props.width / 2, 240)

  // Stats — variant-aware：团队卡展示 成员/排名/徽章；个人卡展示 投放/积分
  ctx.font = '14px sans-serif'
  if (isTeam.value) {
    const ys = [280, 305, 330]
    statLines.value.forEach((line, i) => {
      ctx.fillText(line, props.width / 2, ys[i] || 330 + (i - 2) * 25)
    })
  } else {
    statLines.value.forEach((line, i) => {
      ctx.fillText(line, props.width / 2, 280 + i * 30)
    })
  }

  // Date
  ctx.font = '12px sans-serif'
  ctx.fillStyle = 'rgba(255,255,255,0.7)'
  ctx.fillText(dateText.value, props.width / 2, props.height - 100)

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

.poster-fallback {
  width: 100%;
  /* 缩略图尺度：卡片的用途是「让人一眼看到海报长什么样、可长按保存」，
     不是把整屏让给预览。真实导出的是小程序里 375×667 的 canvas。 */
  max-width: 180px;
  aspect-ratio: 375 / 667;
  max-height: 320px;
  display: flex;
  flex-direction: column;
  justify-content: space-between;
  align-items: center;
  gap: 6px;
  padding: 16px 12px;
  border-radius: 12px;
  background: linear-gradient(160deg, #10b981 0%, #059669 100%);
  color: #fff;
  text-align: center;
  box-sizing: border-box;
}
.pf-kicker {
  font-size: 12px;
  font-weight: 700;
}
.pf-value {
  font-size: 30px;
  font-weight: 700;
  line-height: 1.1;
}
.pf-unit {
  margin-left: 3px;
  font-size: 11px;
  font-weight: 500;
  opacity: 0.9;
}
.pf-name {
  font-size: 12px;
  opacity: 0.94;
}
.pf-stats {
  display: flex;
  flex-wrap: wrap;
  gap: 4px 10px;
  justify-content: center;
  font-size: 11px;
  opacity: 0.92;
}
.pf-foot {
  margin-top: 8px;
  display: flex;
  flex-direction: column;
  gap: 2px;
  font-size: 10px;
  opacity: 0.72;
}
.pf-brand {
  font-weight: 700;
  letter-spacing: 0.5px;
  opacity: 1;
}
.pf-qr {
  width: 68px;
  height: 68px;
  margin: 0 auto 6px;
  padding: 3px;
  border-radius: 6px;
  background: #fff;
  display: block;
}
</style>
