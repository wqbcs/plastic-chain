<template>
  <div class="cert-view">
    <OfflineTip :show="offline" />

    <ErrorState
      v-if="error"
      :show="!!error"
      :message="error"
      :loading="loading"
      @retry="load"
    />

    <div v-else class="cert-canvas-wrap">
      <div v-if="loading" class="cert-loading">证书生成中…</div>
      <canvas
        v-show="!loading && cert"
        ref="canvasRef"
        :width="canvasWidth"
        :height="canvasHeight"
        class="cert-canvas"
      ></canvas>

      <van-button
        v-if="cert && !loading"
        type="primary"
        block
        :loading="saving"
        class="cert-save"
        @click="saveImage"
      >
        保存图片
      </van-button>
    </div>
  </div>
</template>

<script setup>
import { ref, onMounted, computed } from 'vue'
import { useRoute } from 'vue-router'
import { requestWithRetry } from '@/utils/request'
import { getCertificate } from '@/api/certificate'
import ErrorState from '@/components/ErrorState.vue'
import OfflineTip from '@/components/OfflineTip.vue'

const route = useRoute()
const canvasRef = ref(null)
const cert = ref(null)
const loading = ref(false)
const saving = ref(false)
const error = ref('')
const offline = ref(false)

const canvasWidth = 640
const canvasHeight = 420

const certNo = computed(() => route.params.cert_no || route.query.cert_no || '')

onMounted(load)

async function load() {
  if (!certNo.value) {
    error.value = '缺少证书编号'
    return
  }
  loading.value = true
  error.value = ''
  try {
    const env = await requestWithRetry(
      { url: `/certificates/${certNo.value}` },
      {
        onOffline: () => {
          offline.value = true
        },
      }
    )
    if (env && env.code === 0 && env.data) {
      cert.value = env.data
      offline.value = false
      // 等待 canvas 渲染后绘制
      requestAnimationFrame(() => drawCertificate())
    } else {
      error.value = (env && env.message) || '证书加载失败'
    }
  } catch (e) {
    error.value = e && e.offline ? '网络已断开，请检查网络后重试' : '证书加载失败'
  } finally {
    loading.value = false
  }
}

// 在 canvas 上绘制证书（标准 2D Context，DPR 缩放；测试可 mock ctx）。
function drawCertificate() {
  const canvas = canvasRef.value
  if (!canvas) return
  const ctx = canvas.getContext ? canvas.getContext('2d') : null
  if (!ctx) return

  const dpr = (typeof window !== 'undefined' && window.devicePixelRatio) || 1
  canvas.width = canvasWidth * dpr
  canvas.height = canvasHeight * dpr
  ctx.scale(dpr, dpr)

  const c = cert.value || {}
  const subjectLabel = c.subject_type === 'TEAM' ? '团队' : '个人'
  const carbon = (Number(c.carbon_kg) || 0).toFixed(2)
  const issuedAt = c.issued_at ? new Date(c.issued_at).toLocaleDateString('zh-CN') : ''

  // 背景
  ctx.fillStyle = '#0f7a4d'
  ctx.fillRect(0, 0, canvasWidth, canvasHeight)
  ctx.fillStyle = '#ffffff'
  ctx.fillRect(16, 16, canvasWidth - 32, canvasHeight - 32)

  // 标题
  ctx.fillStyle = '#0f7a4d'
  ctx.font = 'bold 28px sans-serif'
  ctx.textAlign = 'center'
  ctx.fillText('塑链 · 碳减排证书', canvasWidth / 2, 70)

  // 分隔线
  ctx.strokeStyle = '#0f7a4d'
  ctx.lineWidth = 2
  ctx.beginPath()
  ctx.moveTo(40, 90)
  ctx.lineTo(canvasWidth - 40, 90)
  ctx.stroke()

  // 主体
  ctx.textAlign = 'left'
  ctx.fillStyle = '#333333'
  ctx.font = '18px sans-serif'
  ctx.fillText(`持证主体：${subjectLabel}`, 48, 140)
  ctx.fillText(`名称：${c.subject_name || '—'}`, 48, 172)
  ctx.fillText(`累计减排量：${carbon} kg CO₂e`, 48, 204)

  ctx.fillStyle = '#0f7a4d'
  ctx.font = 'bold 22px sans-serif'
  ctx.fillText(`等级：${c.level || '—'}`, 48, 244)

  // 证书编号 + 日期
  ctx.fillStyle = '#666666'
  ctx.font = '14px sans-serif'
  ctx.fillText(`证书编号：${c.cert_no || '—'}`, 48, 300)
  ctx.fillText(`签发日期：${issuedAt}`, 48, 326)
  ctx.fillText(`防伪摘要：${(c.payload_hash || '').slice(0, 24)}…`, 48, 352)
}

function saveImage() {
  const canvas = canvasRef.value
  if (!canvas) return
  saving.value = true
  const done = () => {
    saving.value = false
  }
  try {
    if (typeof wx !== 'undefined' && wx.canvasToTempFilePath) {
      wx.canvasToTempFilePath({
        canvas,
        success: () => {
          if (wx.showToast) wx.showToast({ title: '已生成图片', icon: 'success' })
        },
        fail: () => {},
        complete: done,
      })
    } else if (typeof canvas.toDataURL === 'function') {
      const url = canvas.toDataURL('image/png')
      const a = document.createElement('a')
      a.href = url
      a.download = `cert-${cert.value?.cert_no || 'carbon'}.png`
      a.click()
      done()
    } else {
      done()
    }
  } catch (e) {
    done()
  }
}
</script>

<style scoped>
.cert-view {
  padding: 12px;
}
.cert-canvas-wrap {
  display: flex;
  flex-direction: column;
  align-items: center;
  gap: 12px;
}
.cert-canvas {
  width: 320px;
  height: 210px;
  border-radius: 8px;
  box-shadow: 0 2px 8px rgba(0, 0, 0, 0.12);
}
.cert-save {
  width: 320px;
}
.cert-loading {
  padding: 40px;
  color: #999;
}
</style>
