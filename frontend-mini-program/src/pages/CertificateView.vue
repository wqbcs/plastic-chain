<template>
  <div class="cert-view">
    <OfflineTip :show="offline" />

    <ErrorState
      v-if="error"
      :show="!!error"
      :description="error"
      :loading="loading"
      @retry="load"
    />

    <div v-else class="cert-canvas-wrap">
      <div v-if="loading" class="cert-loading">{{ t('certificate.generating') }}</div>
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
        {{ t('certificate.save_image') }}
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
import { useI18nStore } from '@/locale/i18n'
import { isUserFacingMessage } from '@/utils/apiFailure'

const route = useRoute()
const { t, locale } = useI18nStore()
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
    error.value = t('certificate.missing_cert_no')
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
      // 等一帧再画，确保 canvas 已经按 :width/:height 定好尺寸。
      // 但 rAF 不是一定会来：视口 0 尺寸、某些 WebView、打印预览、隐藏 iframe 里
      // 它都可能永远不触发，那样这张证书就是一片空白且没有任何提示（实测踩到过）。
      // 所以 rAF 与 300ms 定时器谁先到谁画，只画一次。
      schedulePaint()
    } else {
      // 信封里的 message 是后端给的业务话（中文），但网关/体验站可能回英文，只认中文那条
      const bizMsg = env && env.message
      error.value = isUserFacingMessage(bizMsg) ? bizMsg : t('certificate.load_failed')
    }
  } catch (e) {
    error.value = e && e.offline ? t('certificate.network_offline') : t('certificate.load_failed')
  } finally {
    loading.value = false
  }
}

// 在 canvas 上绘制证书（标准 2D Context，DPR 缩放；测试可 mock ctx）。
let painted = false
function paintOnce() {
  if (painted) return
  painted = true
  drawCertificate()
}
function schedulePaint() {
  painted = false
  if (typeof requestAnimationFrame === 'function') {
    requestAnimationFrame(() => requestAnimationFrame(paintOnce))
  }
  setTimeout(paintOnce, 300)
}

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
  const subjectLabel = c.subject_type === 'TEAM' ? t('certificate.team') : t('certificate.user')
  const carbon = (Number(c.carbon_kg) || 0).toFixed(2)
  const issuedAt = c.issued_at ? new Date(c.issued_at).toLocaleDateString(locale.value) : ''

  // 背景
  ctx.fillStyle = '#0f7a4d'
  ctx.fillRect(0, 0, canvasWidth, canvasHeight)
  ctx.fillStyle = '#ffffff'
  ctx.fillRect(16, 16, canvasWidth - 32, canvasHeight - 32)

  // 标题
  ctx.fillStyle = '#0f7a4d'
  ctx.font = 'bold 28px sans-serif'
  ctx.textAlign = 'center'
  ctx.fillText(t('certificate.canvas_title'), canvasWidth / 2, 70)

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
  ctx.fillText(t('certificate.subject_label', { type: subjectLabel }), 48, 140)
  ctx.fillText(t('certificate.name_label', { name: c.subject_name || '—' }), 48, 172)
  ctx.fillText(t('certificate.carbon_label', { value: carbon }), 48, 204)

  ctx.fillStyle = '#0f7a4d'
  ctx.font = 'bold 22px sans-serif'
  ctx.fillText(t('certificate.level_label', { level: c.level || '—' }), 48, 244)

  // 证书编号 + 日期
  ctx.fillStyle = '#666666'
  ctx.font = '14px sans-serif'
  ctx.fillText(t('certificate.cert_no_label', { no: c.cert_no || '—' }), 48, 300)
  ctx.fillText(t('certificate.issued_date_label', { date: issuedAt }), 48, 326)
  ctx.fillText(t('certificate.hash_label', { hash: (c.payload_hash || '').slice(0, 24) }), 48, 352)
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
          if (wx.showToast) wx.showToast({ title: t('certificate.saved_image'), icon: 'success' })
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
  color: var(--su-text-3);
}
</style>
