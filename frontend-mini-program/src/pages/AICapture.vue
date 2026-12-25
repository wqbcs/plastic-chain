<template>
  <div class="page-container">
    <van-nav-bar :title="t('ai_capture.title')" :border="false" fixed />

    <!-- 统一错误提示：识别/预估/提交失败都在这里给可读文案，不留白屏 -->
    <view v-if="errorMessage" class="error-area" role="alert">
      <van-icon name="warning-o" color="var(--su-danger)" />
      <text class="error-text">{{ errorMessage }}</text>
    </view>

    <!-- Capture Area -->
    <view v-if="!imagePreview && !result" class="capture-area">
      <van-button
        round
        color="var(--su-primary)"
        icon="photo-o"
        @click="handleCapture"
        style="width: 120px; height: 120px; font-size: 24px;"
      >
        {{ recognizing ? t('ai_capture.processing') : t('ai_capture.capture') }}
      </van-button>

      <!-- 真拍照入口：H5/小程序容器支持时由原生文件选择器调起相机 -->
      <input
        ref="cameraInputRef"
        class="camera-input"
        type="file"
        accept="image/jpeg,image/png,image/webp"
        capture="environment"
        @change="onCameraChange"
      />

      <van-uploader
        ref="uploaderRef"
        accept="image/*"
        :after-read="handleUploaderRead"
        style="margin-top: 30px;"
      >
        <van-button round color="var(--su-ground)" border-color="var(--su-text-3)" border-width="2">
          {{ t('ai_capture.album') }}
        </van-button>
      </van-uploader>
    </view>

    <!-- Preview Area -->
    <view v-if="imagePreview && !result" class="preview-area">
      <van-image :src="imagePreview" fit="cover" class="preview-image" />
      <view v-if="recognizing" class="recognizing-mask">{{ t('ai_capture.ai_recognizing') }}</view>
      <van-actions class="action-buttons">
        <van-action-button :content="t('ai_capture.retake')" color="var(--su-text-3)" @click="handleRetake" />
        <van-action-button
          :content="recognizing ? t('ai_capture.processing') : t('ai_capture.confirm_recognition')"
          color="var(--su-primary)"
          @click="performRecognition"
        />
      </van-actions>
    </view>

    <!-- Result Display：只渲染后端真实返回的 material_type / confidence -->
    <view v-if="result && !submitted" class="result-area">
      <van-cell-group inset>
        <van-cell :title="t('ai_capture.material')" :value="result.material_type" />
        <van-cell
          :title="t('ai_capture.confidence')"
          :value="confidencePercent + '%'"
          :label="getConfidenceText(result.confidence)"
        />
      </van-cell-group>

      <!-- 重量由用户如实填写：后端不返回 estimated_weight_kg，占位假数据会让订单重量失真 -->
      <view class="weight-block">
        <view class="weight-label">{{ t('ai_capture.estimated_weight') }}</view>
        <input
          v-model="weightInput"
          class="weight-input"
          type="number"
          inputmode="decimal"
          min="0"
          step="0.01"
          :placeholder="t('ai_capture.weight_placeholder')"
        />
        <view v-if="weightError" class="weight-error">{{ weightError }}</view>
        <view class="weight-hint">{{ t('ai_capture.weight_hint') }}</view>
      </view>

      <van-button
        full-round
        type="default"
        color="var(--su-ground)"
        :loading="previewLoading"
        :disabled="previewLoading"
        style="margin-bottom: 10px;"
        @click="loadPreview"
      >
        {{ t('ai_capture.estimate_points') }}
      </van-button>

      <!-- UX-8 预估卡片 -->
      <view v-if="previewData" class="preview-card">
        <view class="preview-card-title">{{ t('ai_capture.preview_details') }}</view>
        <view class="preview-row">
          <text class="preview-label">{{ t('ai_capture.estimated_points') }}</text>
          <text class="preview-value preview-points">+{{ toFixed(previewData.estimated_points, 0) }}</text>
        </view>
        <view class="preview-row">
          <text class="preview-label">{{ t('ai_capture.estimated_carbon') }}</text>
          <text class="preview-value preview-carbon">{{ toFixed(previewData.estimated_carbon_kg, 2) }} kg CO₂</text>
        </view>
        <view class="preview-row">
          <text class="preview-label">{{ t('ai_capture.formula') }}</text>
          <text class="preview-formula">{{ previewData.estimated_weight_kg }}kg × {{ previewData.factor_value }} {{ previewData.factor_unit }} = {{ toFixed(previewData.estimated_carbon_kg, 2) }}kg CO₂e</text>
        </view>
        <view v-if="previewData.factor_version" class="preview-row">
          <text class="preview-label">{{ t('ai_capture.factor_version') }}</text>
          <text class="preview-value">{{ previewData.factor_version }}</text>
        </view>
        <view v-if="previewData.formula_text" class="preview-row">
          <text class="preview-label">{{ t('ai_capture.methodology') }}</text>
          <text class="preview-formula">{{ previewData.formula_text }}</text>
        </view>
        <view v-if="previewData.review_rule" class="preview-rule">
          <van-icon name="info-o" color="var(--su-accent)" />
          <text>{{ previewData.review_rule }}</text>
        </view>
        <view v-if="previewData.possible_reject_reasons && previewData.possible_reject_reasons.length" class="preview-reject">
          <view class="reject-title">{{ t('ai_capture.possible_rejections') }}</view>
          <view v-for="(reason, idx) in previewData.possible_reject_reasons" :key="idx" class="reject-item">
            <van-icon name="close" color="var(--su-danger)" />
            <text>{{ reason }}</text>
          </view>
        </view>
        <view class="preview-disclaimer">
          <van-icon name="info-o" size="12" />
          <text>{{ t('ai_capture.disclaimer') }}</text>
        </view>
      </view>

      <van-button
        full-round
        color="var(--su-primary)"
        margin-top="20px"
        :loading="isSubmitting"
        :disabled="isSubmitting"
        @click="submitOrder"
      >
        {{ isSubmitting ? t('ai_capture.submitting') : t('ai_capture.submit') }}
      </van-button>

      <van-button
        full-round
        type="default"
        color="var(--su-ground)"
        style="margin-top: 10px;"
        @click="resetCapture"
      >
        {{ t('ai_capture.retake') }}
      </van-button>
    </view>

    <!-- R12 FE-4 智能派单结果：Top-3 候选卡 -->
    <view v-if="submitted" class="dispatch-success">
      <van-cell-group inset>
        <van-cell
          :title="t('ai_capture.dispatch_title')"
          :value="assignedPointId ? ('#' + assignedPointId) : t('ai_capture.pending_assignment')"
        />
        <van-cell
          v-if="resultOrder && resultOrder.verification_code"
          :title="t('ai_capture.verification_code')"
          :value="resultOrder.verification_code"
        />
        <van-cell
          v-if="resultOrder && resultOrder.dispatch && resultOrder.dispatch.saved_carbon_kg"
          :title="t('ai_capture.saved_carbon')"
          :value="toFixed(resultOrder.dispatch.saved_carbon_kg, 3) + 'kg CO₂'"
        />
      </van-cell-group>

      <view v-if="!assignedPointId" class="dispatch-note">
        {{ t('ai_capture.dispatch_note') }}
      </view>

      <view class="cand-title" v-if="candidates.length">{{ t('ai_capture.nearby_points') }}</view>
      <view v-for="c in candidates" :key="c.point_id" class="cand-card">
        <view class="cand-name">{{ c.name }}</view>
        <view class="cand-meta">
          <text>{{ formatDistanceMeters(c.distance_m) }}</text>
          <text class="cand-remain">{{ t('ai_capture.remaining') }} {{ formatRemainingKg(c.remaining_kg) }}</text>
        </view>
      </view>

      <van-button block type="primary" class="cand-home" @click="goHome">
        {{ t('ai_capture.back_home') }}
      </van-button>
    </view>

    <!-- Low Confidence Warning -->
    <view v-if="result && !submitted && result.confidence < LOW_CONFIDENCE_THRESHOLD" class="warning-area">
      <van-cell
        :title="t('ai_capture.low_confidence')"
        :value="t('ai_capture.recommend_retake')"
        :label="getConfidenceText(result.confidence)"
        icon="warning-o"
        icon-color="#ff5000"
      />
      <van-button full-round color="var(--su-accent)" margin-top="15px" @click="retryWithManual">
        {{ t('ai_capture.retake_with_assist') }}
      </van-button>
    </view>

    <!-- Loading Overlay -->
    <van-loading v-if="recognizing" color="var(--su-primary)" :text="t('ai_capture.ai_recognizing')" text-style="font-size: 14px;" />
  </div>
</template>

<script setup>
import { ref, computed } from 'vue'
import { useRouter } from 'vue-router'
import { showLoadingToast, closeToast, showToast } from 'vant'
import api from '@/api'
import { useI18nStore } from '@/locale/i18n'
import {
  pickTopCandidates,
  formatDistanceMeters,
  formatRemainingKg,
} from '@/utils/dispatch'

const router = useRouter()
const { t } = useI18nStore()

/** 上传白名单与大小上限：在进入识别前拦截，避免把非图片/超大文件送进 AI。 */
const ALLOWED_IMAGE_TYPES = ['image/jpeg', 'image/png', 'image/webp']
const MAX_IMAGE_BYTES = 5 * 1024 * 1024
/** 低于该置信度提示重拍；后端不返回 needs_manual_review，由前端按真实 confidence 判定。 */
const LOW_CONFIDENCE_THRESHOLD = 0.6

const cameraInputRef = ref(null)
const uploaderRef = ref(null)
const imagePreview = ref(null)
const result = ref(null)
const recognizing = ref(false)
const isSubmitting = ref(false)
const errorMessage = ref('')
const previewData = ref(null)
const previewLoading = ref(false)
const weightInput = ref('')
const weightError = ref('')

// R12 FE-4：提交结果态的派单展示状态
const candidates = ref([])
const assignedPointId = ref(0)
const submitted = ref(false)
const resultOrder = ref(null)

const confidencePercent = computed(() =>
  result.value ? toFixed(Number(result.value.confidence) * 100, 0) : '0'
)

// 格式化小数
function toFixed(num, digits = 2) {
  const n = Number(num)
  return Number.isFinite(n) ? n.toFixed(digits) : '0'
}

// 获取置信度文本
function getConfidenceText(confidence) {
  if (confidence < LOW_CONFIDENCE_THRESHOLD) return t('ai_capture.confidence_too_low')
  if (confidence < 0.8) return t('ai_capture.confidence_medium')
  return t('ai_capture.confidence_high')
}

/** 真实拍照：调起原生文件选择器（capture=environment 时优先相机）。 */
function handleCapture() {
  if (!cameraInputRef.value || typeof cameraInputRef.value.click !== 'function') {
    errorMessage.value = t('ai_capture.camera_unsupported')
    return
  }
  cameraInputRef.value.click()
}

function onCameraChange(event) {
  const file = event && event.target && event.target.files ? event.target.files[0] : null
  // 清空 value，允许用户再次选择同一张照片
  if (event && event.target) event.target.value = ''
  if (file) handleSelectedFile(file)
}

/** Vant Uploader after-read：file.file 是原始 File，file.content 是 data URL。 */
function handleUploaderRead(payload) {
  if (!payload) return
  const file = payload.file || payload
  const dataUrl = typeof payload.content === 'string' ? payload.content : null
  handleSelectedFile(file, dataUrl)
}

function validateImageFile(file) {
  if (!file || typeof file !== 'object' || !file.size) {
    return t('ai_capture.image_unreadable')
  }
  if (!ALLOWED_IMAGE_TYPES.includes(file.type)) {
    return t('ai_capture.image_type_unsupported')
  }
  if (file.size > MAX_IMAGE_BYTES) {
    return t('ai_capture.image_too_large')
  }
  return ''
}

function readAsDataUrl(file) {
  return new Promise((resolve, reject) => {
    const reader = new FileReader()
    reader.onload = (e) => resolve(String((e && e.target && e.target.result) || ''))
    reader.onerror = () => reject(new Error('read image failed'))
    reader.readAsDataURL(file)
  })
}

async function handleSelectedFile(file, preloadedDataUrl) {
  errorMessage.value = ''
  weightError.value = ''
  result.value = null
  previewData.value = null
  submitted.value = false
  resultOrder.value = null
  candidates.value = []

  const invalid = validateImageFile(file)
  if (invalid) {
    imagePreview.value = null
    errorMessage.value = invalid
    showToast(invalid)
    return
  }

  try {
    imagePreview.value = preloadedDataUrl || (await readAsDataUrl(file))
  } catch (e) {
    imagePreview.value = null
    errorMessage.value = t('ai_capture.image_read_failed')
  }
}

/** 只取 data URL 里的 base64 段；后端 Recognize 只认裸 base64。 */
function extractBase64(dataUrl) {
  if (typeof dataUrl !== 'string') return ''
  const marker = ';base64,'
  const idx = dataUrl.indexOf(marker)
  if (idx < 0) return ''
  return dataUrl.slice(idx + marker.length)
}

function describeRecognitionError(error) {
  const status = Number((error && error.response && error.response.status) || 0)
  const serverMessage =
    error && error.response && error.response.data && typeof error.response.data.message === 'string'
      ? error.response.data.message
      : ''

  if (status === 0) return t('ai_capture.network_check_retry')
  if (status === 401 || status === 403) return t('ai_capture.session_expired')
  if (status === 400) return serverMessage || t('ai_capture.image_invalid')
  if (status >= 500) return t('ai_capture.ai_service_unavailable')
  return serverMessage || t('ai_capture.recognition_failed')
}

function describeSubmitError(error) {
  const status = Number((error && error.response && error.response.status) || 0)
  const data = error && error.response && error.response.data ? error.response.data : null
  const code = data ? Number(data.code) : 0
  const serverMessage = data && typeof data.message === 'string' ? data.message : ''

  // 4013：后端「无可用回收点」业务码（errcode.NoAvailableRecoveryPoint）。
  if (code === 4013) return t('ai_capture.no_recovery_point')
  if (status === 0) return t('ai_capture.network_retry')
  if (status === 401 || status === 403) return t('ai_capture.session_expired')
  if (status >= 500) return t('ai_capture.submit_failed_retry')
  return serverMessage || t('ai_capture.submit_failed')
}

function parseWeight() {
  const kg = Number(weightInput.value)
  return Number.isFinite(kg) && kg > 0 ? kg : 0
}

// 执行 AI 识别：JSON { image_base64 }，响应按 API 层解包后的真实层级读取
async function performRecognition() {
  if (!imagePreview.value || recognizing.value) return

  const base64 = extractBase64(imagePreview.value)
  if (!base64) {
    errorMessage.value = t('ai_capture.image_format_invalid')
    return
  }

  recognizing.value = true
  errorMessage.value = ''
  weightError.value = ''
  if (typeof showLoadingToast === 'function') {
    showLoadingToast({ message: t('ai_capture.ai_recognizing'), forbidClick: true })
  }

  try {
    const data = await api.recognizeImage({ image_base64: base64 })
    const materialType = data && data.material_type
    if (!materialType) throw new Error('empty recognition result')

    const confidence = Number(data.confidence)
    result.value = {
      material_type: materialType,
      confidence: Number.isFinite(confidence) ? confidence : 0,
    }
    weightInput.value = ''
    previewData.value = null

    if (result.value.confidence < LOW_CONFIDENCE_THRESHOLD) {
      showToast(t('ai_capture.low_confidence_toast'))
    }
  } catch (error) {
    errorMessage.value = describeRecognitionError(error)
    showToast(errorMessage.value)
  } finally {
    if (typeof closeToast === 'function') closeToast()
    recognizing.value = false
  }
}

// 预估接口：后端要求 input_kg + material_type，重量必须来自用户输入
async function loadPreview() {
  if (!result.value) return
  const kg = parseWeight()
  if (!kg) {
    weightError.value = t('ai_capture.weight_required')
    return
  }
  weightError.value = ''
  errorMessage.value = ''
  previewLoading.value = true
  try {
    previewData.value = await api.previewRecyclingOrder({
      input_kg: kg,
      material_type: result.value.material_type,
    })
  } catch (error) {
    errorMessage.value = describeSubmitError(error)
  } finally {
    previewLoading.value = false
  }
}

// 重新拍摄
function handleRetake() {
  imagePreview.value = null
  result.value = null
  previewData.value = null
  weightInput.value = ''
  weightError.value = ''
  errorMessage.value = ''
}

// 重置页面
function resetCapture() {
  handleRetake()
  submitted.value = false
  resultOrder.value = null
  candidates.value = []
  assignedPointId.value = 0
}

// R12 FE-4：提交前获取定位（弱网/无权限时安全跳过，仅带真实坐标触发派单）
async function getSubmitLocation() {
  if (typeof wx === 'undefined' || !wx.getLocation) return null
  try {
    const loc = await new Promise((resolve, reject) => {
      wx.getLocation({ type: 'gcj02', success: resolve, fail: reject })
    })
    return { lat: loc.latitude, lng: loc.longitude }
  } catch (e) {
    return null
  }
}

// 提交订单：按后端真实契约 material_type + est_weight_kg（+ 可选 origin）
async function submitOrder() {
  if (!result.value) return
  const kg = parseWeight()
  if (!kg) {
    weightError.value = t('ai_capture.weight_required')
    return
  }

  isSubmitting.value = true
  errorMessage.value = ''
  try {
    const payload = {
      material_type: result.value.material_type,
      est_weight_kg: kg,
    }
    const loc = await getSubmitLocation()
    if (loc) {
      payload.origin_lat = loc.lat
      payload.origin_lng = loc.lng
    }

    const orderResponse = await api.submitRecyclingOrder(payload)

    const dispatch = (orderResponse && orderResponse.dispatch) || {}
    candidates.value = pickTopCandidates(dispatch.candidates || [], 3)
    // 没有派单（无定位）时如实显示“待分配”，不再用本地假点位兜底
    assignedPointId.value = Number(dispatch.assigned_point_id) || 0
    resultOrder.value = orderResponse
    submitted.value = true
  } catch (error) {
    errorMessage.value = describeSubmitError(error)
    showToast(errorMessage.value)
  } finally {
    isSubmitting.value = false
  }
}

// 返回首页并重置识别态
function goHome() {
  resetCapture()
  router.push('/home')
}

// 带人工模式重新拍摄
function retryWithManual() {
  handleRetake()
  showToast(t('ai_capture.manual_mode_enabled'))
}
</script>

<style scoped>
.page-container { padding: 10px; background: var(--su-ground); min-height: calc(100vh - 48px); }
.camera-input { display: none; }
.error-area {
  display: flex;
  align-items: flex-start;
  gap: 8px;
  margin: 10px;
  padding: 12px;
  background: #ffebee;
  border: 1px solid #ffcdd2;
  border-radius: 8px;
  color: var(--su-danger);
}
.error-text { flex: 1; font-size: 13px; line-height: 1.5; }
.capture-area, .preview-area, .result-area { padding: 20px; background: var(--su-surface); border-radius: var(--su-radius-card); margin: 10px; box-shadow: var(--su-shadow); text-align: center; }
.preview-area { position: relative; height: 300px; }
.preview-image { width: 100%; height: 100%; object-fit: cover; border-radius: 8px; }
.recognizing-mask {
  position: absolute;
  inset: 0;
  display: flex;
  align-items: center;
  justify-content: center;
  background: rgba(0, 0, 0, 0.55);
  color: #fff;
  font-size: 14px;
  border-radius: 8px;
}
.action-buttons { position: absolute; bottom: 15px; left: 50%; transform: translateX(-50%); display: flex; gap: 15px; }
.result-area { text-align: left; }
.weight-block { margin: 14px 0; }
.weight-label { font-size: 13px; color: var(--su-text-2); margin-bottom: 6px; }
.weight-input {
  width: 100%;
  box-sizing: border-box;
  height: 40px;
  padding: 0 12px;
  border: 1px solid var(--su-line);
  border-radius: 8px;
  font-size: 15px;
  outline: none;
}
.weight-input:focus { border-color: var(--su-primary); }
.weight-error { margin-top: 6px; font-size: 12px; color: var(--su-danger); }
.weight-hint { margin-top: 6px; font-size: 12px; color: var(--su-text-3); }
.warning-area { background: #fff3cd; border: 1px solid #ffeaa7; border-radius: 8px; padding: 15px; margin: 10px; text-align: center; color: #856404; }
.dispatch-success { padding: 20px; background: var(--su-surface); border-radius: var(--su-radius-card); margin: 10px; box-shadow: var(--su-shadow); text-align: left; }
.dispatch-note { margin: 12px 4px 0; padding: 10px 12px; background: #fff8e1; border-radius: 8px; font-size: 12px; color: #8d6e63; line-height: 1.5; }
.cand-title { font-size: 14px; color: var(--su-primary); font-weight: 600; margin: 16px 4px 8px; }
.cand-card { padding: 12px; border: 1px solid var(--su-primary-tint); border-radius: 10px; margin: 8px 0; background: var(--su-primary-tint); }
.cand-name { font-size: 15px; font-weight: 600; color: var(--su-text-1); }
.cand-meta { display: flex; justify-content: space-between; margin-top: 6px; font-size: 13px; color: var(--su-text-2); }
.cand-remain { color: var(--su-primary); }
.cand-home { margin-top: 18px; }

/* UX-8 预估卡片样式 */
.preview-card {
  margin: 12px 10px;
  padding: 16px;
  background: linear-gradient(135deg, var(--su-primary-tint), var(--su-primary-tint));
  border-radius: 12px;
  border: 1px solid var(--su-primary-tint);
}
.preview-card-title {
  font-size: 14px;
  font-weight: 600;
  color: var(--su-primary);
  margin-bottom: 12px;
}
.preview-row {
  display: flex;
  justify-content: space-between;
  align-items: center;
  padding: 8px 0;
  border-bottom: 1px solid var(--su-line);
}
.preview-row:last-of-type { border-bottom: none; }
.preview-label { font-size: 13px; color: var(--su-text-2); }
.preview-value { font-size: 14px; font-weight: 600; color: var(--su-text-1); }
.preview-points { color: var(--su-primary); font-size: 18px; }
.preview-carbon { color: #2196f3; }
.preview-formula { font-size: 12px; color: var(--su-text-2); margin-top: 4px; word-break: break-all; }
.preview-rule {
  display: flex;
  align-items: center;
  gap: 6px;
  margin-top: 10px;
  padding: 8px 12px;
  background: #fff3e0;
  border-radius: 8px;
  font-size: 12px;
  color: #e65100;
}
.preview-reject { margin-top: 10px; }
.reject-title { font-size: 12px; color: var(--su-danger); font-weight: 600; margin-bottom: 6px; }
.reject-item {
  display: flex;
  align-items: center;
  gap: 6px;
  font-size: 12px;
  color: var(--su-text-2);
  padding: 4px 0;
}
.preview-disclaimer {
  display: flex;
  align-items: center;
  gap: 4px;
  margin-top: 12px;
  padding-top: 10px;
  border-top: 1px dashed var(--su-primary-tint);
  font-size: 11px;
  color: var(--su-text-3);
}
</style>
