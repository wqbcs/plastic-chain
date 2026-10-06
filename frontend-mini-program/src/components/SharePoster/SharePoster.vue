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

const props = defineProps({
  data: {
    type: Object,
    required: true,
    // { nickname, carbon_kg, date, level }
  },
  width: {
    type: Number,
    default: 375,
  },
  height: {
    type: Number,
    default: 667,
  },
})

const canvasId = ref(`poster-${Date.now()}`)
let canvas = null
let ctx = null

async function draw() {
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
  
  // Content
  ctx.fillStyle = '#fff'
  ctx.textAlign = 'center'
  
  // Title
  ctx.font = 'bold 28px sans-serif'
  ctx.fillText('我的减碳贡献', props.width / 2, 80)
  
  // Carbon value
  ctx.font = 'bold 64px sans-serif'
  ctx.fillText(`${props.data.carbon_kg.toFixed(1)}`, props.width / 2, 160)
  ctx.font = '18px sans-serif'
  ctx.fillText('kg CO₂', props.width / 2, 190)
  
  // User info
  ctx.font = '20px sans-serif'
  ctx.fillText(props.data.nickname || '塑链用户', props.width / 2, 240)
  
  // Stats
  ctx.font = '14px sans-serif'
  ctx.fillText(`累计投放 ${props.data.recycles || 0} 次`, props.width / 2, 280)
  ctx.fillText(`获得 ${props.data.points || 0} 积分`, props.width / 2, 310)
  
  // Date
  ctx.font = '12px sans-serif'
  ctx.fillStyle = 'rgba(255,255,255,0.7)'
  ctx.fillText(`生成时间: ${props.data.date || new Date().toLocaleDateString()}`, props.width / 2, props.height - 100)

  // Logo
  ctx.font = 'bold 16px sans-serif'
  ctx.fillStyle = '#fff'
  ctx.fillText('塑链 · 循环再生', props.width / 2, props.height - 60)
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
