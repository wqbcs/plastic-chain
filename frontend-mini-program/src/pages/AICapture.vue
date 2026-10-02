<template>
  <div class="page-container">
    <van-nav-bar title="AI回收" :border="false" fixed />

    <!-- Capture Area -->
    <view v-if="!imagePreview && !result" class="capture-area">
      <van-button
        round
        color="#4CAF50"
        icon="camera"
        @click="handleCapture"
        style="width: 120px; height: 120px; font-size: 24px;"
      >
        {{ isProcessing ? $t('ai_capture.processing') : $t('ai_capture.capture') }}
      </van-button>

      <van-uploader
        ref="uploaderRef"
        accept-image
        @file-added="handleFileAdded"
        style="margin-top: 30px;"
      >
        <van-button round color="#f5f5f5" border-color="#999" border-width="2">
          {{ $t('ai_capture.album') }}
        </van-button>
      </van-uploader>
    </view>

    <!-- Preview Area -->
    <view v-if="imagePreview && !result" class="preview-area">
      <van-image :src="imagePreview" fit="cover" class="preview-image" />
      <van-actions class="action-buttons">
        <van-action-button :content="$t('ai_capture.retake')" @click="handleRetake" color="#999" />
        <van-action-button :content="$t('ai_capture.confirm_recognition')" @click="confirmRecognition" color="#4CAF50" />
      </van-actions>
    </view>

    <!-- Result Display -->
    <view v-if="result && !submitted" class="result-area">
      <van-cell-group inset>
        <van-cell :title="$t('ai_capture.material')" :value="result.material_type" :label="$t('ai_capture.confidence')" />
        <van-cell :title="$t('ai_capture.confidence')" :value="toFixed(result.confidence * 100) + '%'" />
        <van-cell :title="$t('ai_capture.estimated_weight')" :value="toFixed(result.estimated_weight_kg, 2) + ' kg'" />
        <van-cell :title="$t('ai_capture.pollution_level')" :value="result.pollution_level" :label="$t('ai_capture.cleanliness')" />
        <van-cell :title="$t('ai_capture.carbon_reduction')" :value="toFixed(result.carbon_reduction_kg, 3) + 'kg CO₂'" :badge-content="$t('ai_capture.carbon_contribution')" badge-style="background:#4CAF50;color:white" />
        <van-cell :title="$t('ai_capture.pending_points')" :value="result.pending_points" :label="$t('ai_capture.points_reward')" :badge-content="$t('ai_capture.verify_pending')" badge-position="end" badge-style="background:#FFB300;color:black" />
      </van-cell-group>

      <!-- UX-8 预估卡片 -->
      <view v-if="previewData" class="preview-card">
        <view class="preview-card-title">{{ $t('ai_capture.preview_details') }}</view>
        <view class="preview-row">
          <text class="preview-label">{{ $t('ai_capture.estimated_points') }}</text>
          <text class="preview-value preview-points">+{{ toFixed(previewData.estimated_points, 0) }}</text>
        </view>
        <view class="preview-row">
          <text class="preview-label">{{ $t('ai_capture.estimated_carbon') }}</text>
          <text class="preview-value preview-carbon">{{ toFixed(previewData.estimated_carbon_kg, 2) }} kg CO₂</text>
        </view>
        <view class="preview-row">
          <text class="preview-label">{{ $t('ai_capture.formula') }}</text>
          <text class="preview-formula">{{ previewData.estimated_weight_kg }}kg × {{ previewData.factor_value }} {{ previewData.factor_unit }} = {{ toFixed(previewData.estimated_carbon_kg, 2) }}kg CO₂e</text>
        </view>
        <view v-if="previewData.factor_version" class="preview-row">
          <text class="preview-label">{{ $t('ai_capture.factor_version') }}</text>
          <text class="preview-value">{{ previewData.factor_version }}</text>
        </view>
        <view v-if="previewData.formula_text" class="preview-row">
          <text class="preview-label">{{ $t('ai_capture.methodology') }}</text>
          <text class="preview-formula">{{ previewData.formula_text }}</text>
        </view>
        <view v-if="previewData.review_rule" class="preview-rule">
          <van-icon name="info-o" color="#ff9800" />
          <text>{{ previewData.review_rule }}</text>
        </view>
        <view v-if="previewData.possible_reject_reasons && previewData.possible_reject_reasons.length" class="preview-reject">
          <view class="reject-title">{{ $t('ai_capture.possible_rejections') }}</view>
          <view v-for="(reason, idx) in previewData.possible_reject_reasons" :key="idx" class="reject-item">
            <van-icon name="close" color="#f44336" />
            <text>{{ reason }}</text>
          </view>
        </view>
        <view class="preview-disclaimer">
          <van-icon name="info-o" size="12" />
          <text>{{ $t('ai_capture.disclaimer') }}</text>
        </view>
      </view>

      <van-button
        full-round
        color="#4CAF50"
        margin-top="20px"
        @click="submitOrder"
        :loading="isSubmitting"
      >
        {{ isSubmitting ? $t('ai_capture.submitting') : $t('ai_capture.submit') }}
      </van-button>

      <van-button
        full-round
        type="default"
        color="#f5f5f5"
        style="margin-top: 10px;"
        @click="resetCapture"
      >
        重新拍照
      </van-button>
    </view>

    <!-- R12 FE-4 智能派单结果：Top-3 候选卡 -->
    <view v-if="submitted" class="dispatch-success">
      <van-cell-group inset>
        <van-cell :title="$t('ai_capture.dispatch_title')" :value="String(assignedPointId)" />
        <van-cell
          v-if="resultOrder && resultOrder.dispatch"
          :title="$t('ai_capture.saved_carbon')"
          :value="toFixed(resultOrder.dispatch.saved_carbon_kg, 3) + 'kg CO₂'"
        />
      </van-cell-group>

      <view class="cand-title" v-if="candidates.length">{{ $t('ai_capture.nearby_points') }}</view>
      <view v-for="c in candidates" :key="c.point_id" class="cand-card">
        <view class="cand-name">{{ c.name }}</view>
        <view class="cand-meta">
          <text>{{ formatDistanceMeters(c.distance_m) }}</text>
          <text class="cand-remain">{{ $t('ai_capture.remaining') }} {{ formatRemainingKg(c.remaining_kg) }}</text>
        </view>
      </view>

      <van-button block type="primary" class="cand-home" @click="goHome">
        返回首页
      </van-button>
    </view>

    <!-- Low Confidence Warning -->
    <view v-if="result && result.needs_manual_review" class="warning-area">
      <van-cell
        :title="$t('ai_capture.low_confidence')"
        value="需要人工审核"
        :label="getConfidenceText(result.confidence)"
        icon="warning-o"
        icon-color="#ff5000"
      />
      <van-button full-round color="#ffc107" margin-top="15px" @click="retryWithManual">
        重新拍摄（尝试辅助）
      </van-button>
    </view>

    <!-- Loading Overlay -->
    <van-loading v-if="recognizing" color="#4CAF50" :text="$t('ai_capture.ai_recognizing')" text-style="font-size: 14px;" />
  </div>
</template>

<script setup>
import { ref } from 'vue'
import { useRouter } from 'vue-router'
import { Toast, Dialog, showLoadingToast, closeToast } from 'vant'
import api from '@/api'
import { useMainStore } from '@/store'
import { useI18nStore } from '@/locale/i18n'
import { getNearby } from '@/api/map'
import {
  pickTopCandidates,
  formatDistanceMeters,
  formatRemainingKg,
  hasAvailableCandidates,
} from '@/utils/dispatch'

const router = useRouter()
const mainStore = useMainStore()
const i18nStore = useI18nStore()
const imagePreview = ref(null)
const result = ref(null)
const isProcessing = ref(false)
const recognized = ref(false)
const isSubmitting = ref(false)
const uploaderRef = ref(null)
const previewData = ref(null)
const previewLoading = ref(false)

// R12 FE-4：提交结果态的派单展示状态
const candidates = ref([])
const assignedPointId = ref(0)
const submitted = ref(false)
const resultOrder = ref(null)

// 格式化小数
function toFixed(num, digits = 2) {
  return Number(num).toFixed(digits)
}

// 获取置信度文本
function getConfidenceText(confidence) {
  if (confidence < 0.6) return '过低，建议重拍'
  if (confidence < 0.8) return '中等，可能存在误差'
  return '高，可信度高'
}

// 拍照识别（模拟）
async function handleCapture() {
  isProcessing.value = true
  
  try {
    // 实际开发中调用微信摄像头 API
    await new Promise(resolve => setTimeout(resolve, 1000))
    
    // Base64 编码的图片数据（模拟）
    const base64Image = 'data:image/png;base64,iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mNkYPhfDwAChwGA60e6kgAAAABJRU5ErkJggg=='
    imagePreview.value = base64Image
    
    // 自动开始识别
    await performRecognition(base64Image)
  } catch (err) {
    Toast('无法调用相机权限')
    isProcessing.value = false
  }
}

// 处理文件上传
async function handleFileAdded(file) {
  if (!file) return
  
  isProcessing.value = true
  try {
    const reader = new FileReader()
    reader.onload = async (e) => {
      imagePreview.value = e.target.result
      
      // 立即开始识别
      await performRecognition(e.target.result)
    }
    reader.readAsDataURL(file)
  } finally {
    isProcessing.value = false
  }
}

// 执行 AI 识别
async function performRecognition(imageData) {
  recognizing.value = true
  showLoadingToast({ message: i18nStore.t('ai_capture.ai_recognizing'), forbidClick: true })

  try {
    // 构造 FormData
    const formData = new FormData()
    let fileData

    if (imageData.startsWith('base64,')) {
      const base64 = imageData.split(',')[1]
      const byteCharacters = atob(base64)
      const byteArrays = []
      for (let i = 0; i < byteCharacters.length; i++) {
        byteArrays.push(byteCharacters.charCodeAt(i) & 0xFF)
      }
      fileData = new Uint8Array(byteArrays)
    } else {
      fileData = imageData
    }

    const blob = new Blob([fileData], { type: 'image/jpeg' })
    formData.append('image', blob, 'photo.jpg')

    // 调用后端 AI 接口 - /api/v1/ai/recognize
    const response = await api.recognizeImage(formData)

    result.value = response.data

    if (response.data.needs_manual_review || response.data.confidence < 0.6) {
      Toast(`置信度${toFixed(response.data.confidence * 100)}%，需人工审核`)
    } else {
      Toast('识别成功！')
    }

    // UX-8：调用预览接口获取预估详情
    await loadPreview()
  } catch (error) {
    console.error('识别失败:', error)
    Toast('识别失败，请重试')
  } finally {
    hidingLoading()
    recognizing.value = false
  }
}

// UX-8：调用预览接口获取预估积分和碳减排数据
async function loadPreview() {
  if (!result.value) return
  previewLoading.value = true
  try {
    const data = await api.previewRecyclingOrder({
      input_kg: result.value.estimated_weight_kg,
      material_type: result.value.material_type,
    })
    previewData.value = data
  } catch (e) {
    console.error('获取预览数据失败:', e)
  } finally {
    previewLoading.value = false
  }
}

// 确认识别（点击预览图）
function confirmRecognition() {
  if (!imagePreview.value) return
  if (!result.value) return

  // UX-2：提交前按定位预选最近回收点（弱网/无定位时安全跳过，submitOrder 回退首个点）。
  preselectNearest()
  submitOrder()
}

// UX-2：若已授权定位，调用 /recovery-points/near 取最近点并持久化到 mainStore，
// 供 submitOrder 优先选用。失败（无定位/网络）静默忽略，不阻断投放流程。
async function preselectNearest() {
  if (typeof wx === 'undefined' || !wx.getLocation) return
  try {
    const loc = await new Promise((resolve, reject) => {
      wx.getLocation({ type: 'gcj02', success: resolve, fail: reject })
    })
    const data = await getNearby(loc.latitude, loc.longitude, 1)
    if (data && Array.isArray(data.points) && data.points.length) {
      mainStore.setPreferredRecoveryPointId(data.points[0].id)
    }
  } catch (e) {
    /* 静默降级 */
  }
}

// 重新拍摄
function handleRetake() {
  imagePreview.value = null
  result.value = null
  previewData.value = null
}

// 重置页面
function resetCapture() {
  imagePreview.value = null
  result.value = null
  previewData.value = null
}

// R12 FE-4：提交前获取定位（弱网/无权限时安全跳过，后端回退既有手动点路径）。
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

// 提交订单（R12 FE-4：携带 origin 触发智能派单，并展示 Top-3 候选卡）
async function submitOrder() {
  if (!result.value) return

  isSubmitting.value = true
  try {
    // UX-2：优先使用「定位预选的最近回收点」，否则回退首个可用点。
    let selectedPoint = null
    const preferredId = mainStore.preferredRecoveryPointId
    const recoveryPoints = await api.getRecoveryPoints()
    const items = (recoveryPoints && recoveryPoints.items) || []
    if (preferredId != null) {
      selectedPoint = items.find((p) => p.id === preferredId) || null
    }
    if (!selectedPoint) selectedPoint = items[0] || { id: 1, name: '默认回收点' }

    const payload = {
      session_id: 'ai_recog_' + Date.now(),
      recovery_point_id: selectedPoint.id,
      est_weight_kg: result.value.estimated_weight_kg,
      manual_material_type: null,
    }
    // R12 FE-4：携带定位发起智能派单（无定位则后端回退手动点）。
    const loc = await getSubmitLocation()
    if (loc) {
      payload.origin_lat = loc.lat
      payload.origin_lng = loc.lng
    }

    const orderResponse = await api.submitRecyclingOrder(payload)

    // R12 FE-4：展示 Top-3 候选卡（数据来自 submit 响应 dispatch.candidates）。
    const dispatch = (orderResponse && orderResponse.dispatch) || {}
    candidates.value = pickTopCandidates(dispatch.candidates || [], 3)
    assignedPointId.value =
      dispatch.assigned_point_id || orderResponse.recovery_point_id || selectedPoint.id
    resultOrder.value = orderResponse
    submitted.value = true
  } catch (error) {
    console.error('提交订单失败:', error)
    Toast('提交失败，请重试')
  } finally {
    isSubmitting.value = false
  }
}

// 返回首页并重置识别态
function goHome() {
  submitted.value = false
  resultOrder.value = null
  candidates.value = []
  result.value = null
  imagePreview.value = null
  previewData.value = null
  router.push('/home')
}

// 带人工模式重新拍摄
function retryWithManual() {
  handleRetake()
  Toast('已切换至人工辅助模式，请尽量清晰地拍摄物体表面')
}

function hidingLoading() {
  closeToast()
}
</script>

<style scoped>
.page-container { padding: 10px; background: #f5f5f5; min-height: calc(100vh - 48px); }
.capture-area, .preview-area, .result-area { padding: 20px; background: white; border-radius: 12px; margin: 10px; box-shadow: 0 2px 8px rgba(0,0,0,0.08); text-align: center; }
.preview-area { position: relative; height: 300px; }
.preview-image { width: 100%; height: 100%; object-fit: cover; border-radius: 8px; }
.action-buttons { position: absolute; bottom: 15px; left: 50%; transform: translateX(-50%); display: flex; gap: 15px; }
.result-area { text-align: left; }
.warning-area { background: #fff3cd; border: 1px solid #ffeaa7; border-radius: 8px; padding: 15px; margin: 10px; text-align: center; color: #856404; }
.dispatch-success { padding: 20px; background: white; border-radius: 12px; margin: 10px; box-shadow: 0 2px 8px rgba(0,0,0,0.08); text-align: left; }
.cand-title { font-size: 14px; color: #4CAF50; font-weight: 600; margin: 16px 4px 8px; }
.cand-card { padding: 12px; border: 1px solid #e8f5e9; border-radius: 10px; margin: 8px 0; background: #f6fff8; }
.cand-name { font-size: 15px; font-weight: 600; color: #222; }
.cand-meta { display: flex; justify-content: space-between; margin-top: 6px; font-size: 13px; color: #666; }
.cand-remain { color: #4CAF50; }
.cand-home { margin-top: 18px; }

/* UX-8 预估卡片样式 */
.preview-card {
  margin: 12px 10px;
  padding: 16px;
  background: linear-gradient(135deg, #e8f5e9, #f1f8e9);
  border-radius: 12px;
  border: 1px solid #c8e6c9;
}
.preview-card-title {
  font-size: 14px;
  font-weight: 600;
  color: #2e7d32;
  margin-bottom: 12px;
}
.preview-row {
  display: flex;
  justify-content: space-between;
  align-items: center;
  padding: 8px 0;
  border-bottom: 1px solid #e0e0e0;
}
.preview-row:last-of-type { border-bottom: none; }
.preview-label { font-size: 13px; color: #666; }
.preview-value { font-size: 14px; font-weight: 600; color: #333; }
.preview-points { color: #4caf50; font-size: 18px; }
.preview-carbon { color: #2196f3; }
.preview-formula { font-size: 12px; color: #666; margin-top: 4px; word-break: break-all; }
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
.reject-title { font-size: 12px; color: #f44336; font-weight: 600; margin-bottom: 6px; }
.reject-item {
  display: flex;
  align-items: center;
  gap: 6px;
  font-size: 12px;
  color: #666;
  padding: 4px 0;
}
.preview-disclaimer {
  display: flex;
  align-items: center;
  gap: 4px;
  margin-top: 12px;
  padding-top: 10px;
  border-top: 1px dashed #c8e6c9;
  font-size: 11px;
  color: #999;
}
</style>