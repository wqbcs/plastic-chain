<template>
  <van-nav-bar :title="$t('certificate.title')" :left-text="$t('common.back')" left-arrow @click-left="router.back()" :border="false" fixed>
    <template #right>
      <van-button size="small" type="primary" @click="showIssueModal = true">{{ $t('certificate.issue') }}</van-button>
    </template>
  </van-nav-bar>

  <view class="certificate-center-page">
    <ErrorBoundary :error="error" @retry="load">
      <van-pull-refresh v-model="refreshing" @refresh="load">
        <SkeletonLoader :loading="loading" :row="6">
          <!-- 证书统计卡片 -->
          <view class="stats-section">
            <view class="stat-card">
              <view class="stat-value">{{ certificates.length }}</view>
              <view class="stat-label">{{ $t('certificate.held') }}</view>
            </view>
            <view class="stat-card">
              <view class="stat-value">{{ totalCarbon.toFixed(1) }}</view>
              <view class="stat-label">{{ $t('certificate.total_carbon') }}</view>
            </view>
            <view class="stat-card">
              <view class="stat-value">{{ teamCertCount }}</view>
              <view class="stat-label">{{ $t('certificate.team_cert') }}</view>
            </view>
          </view>

          <!-- 证书筛选 -->
          <view class="filter-tabs">
            <van-tabs :active="activeTab" @change="onTabChange">
            <van-tab :title="$t('certificate.all')" name="all"></van-tab>
            <van-tab :title="$t('certificate.user')" name="user"></van-tab>
            <van-tab :title="$t('certificate.team')" name="team"></van-tab>
            </van-tabs>
          </view>

          <!-- 证书列表 -->
          <view class="certificate-list">
            <view
              v-for="cert in filteredCertificates"
              :key="cert.cert_no"
              class="cert-item"
              @click="viewCertificate(cert)"
            >
              <view class="cert-badge">
                <van-icon name="award" size="32" color="var(--su-accent)"></van-icon>
              </view>
              <view class="cert-info">
                <view class="cert-no">{{ cert.cert_no }}</view>
                <view class="cert-subject">{{ cert.subject_name }}</view>
                <view class="cert-meta">
                  <span>{{ cert.subject_type === 'USER' ? $t('certificate.user_type') : $t('certificate.team_type') }}</span>
                  <span>{{ formatDate(cert.issued_at) }}</span>
                </view>
              </view>
              <view class="cert-carbon">
                <view class="carbon-value">{{ cert.carbon_kg.toFixed(1) }}</view>
                <view class="carbon-unit">kg</view>
              </view>
            </view>
            <van-empty v-if="!filteredCertificates.length" :description="$t('certificate.empty')"></van-empty>
          </view>
        </SkeletonLoader>
      </van-pull-refresh>
    </ErrorBoundary>

    <!-- 签发证书弹窗 -->
    <van-popup v-model:show="showIssueModal" position="bottom" round>
      <view class="issue-modal">
        <view class="modal-title">{{ $t('certificate.issue_modal_title') }}</view>
        <!-- 证书载的是「签发这一刻的累计减碳量」，是快照不是增量。减碳量没变时
             再签一张，内容会和上一张一模一样——先说清楚，别让用户以为系统重了。 -->
        <view class="modal-hint">{{ $t('certificate.issue_hint') }}</view>
        <!-- 「类型」不能直接绑 subjectType：那是 USER / TEAM 枚举码，实拍到
             输入框里赤裸裸显示「USER」。展示走标签，选中态靠按钮实心/描边区分，
             两个大实心按钮并排时用户根本看不出自己选的是哪个。 -->
        <van-field :model-value="subjectTypeLabel" :label="$t('certificate.type')" readonly>
          <template #button>
            <van-button
              size="small"
              :type="issueForm.subjectType === 'USER' ? 'primary' : 'default'"
              @click="issueForm.subjectType = 'USER'"
            >{{ $t('certificate.user_type') }}</van-button>
            <van-button
              size="small"
              :type="issueForm.subjectType === 'TEAM' ? 'primary' : 'default'"
              @click="issueForm.subjectType = 'TEAM'"
            >{{ $t('certificate.team_type') }}</van-button>
          </template>
        </van-field>
        <van-field v-if="issueForm.subjectType === 'TEAM'" v-model="issueForm.subjectId" :label="$t('certificate.team_id')" type="number" :placeholder="$t('certificate.team_id_placeholder')"></van-field>
        <view class="modal-actions">
          <van-button block @click="showIssueModal = false">{{ $t('common.cancel') }}</van-button>
          <van-button block type="primary" :loading="issuing" @click="submitIssue">{{ $t('certificate.issue_confirm') }}</van-button>
        </view>
      </view>
    </van-popup>

    <!-- 证书详情弹窗 -->
    <van-popup v-model:show="showDetailModal" position="bottom" round :style="{ height: '80%' }">
      <view v-if="selectedCert" class="detail-modal">
        <view class="detail-header">
          <view class="cert-icon">
            <van-icon name="medal-o" size="48" color="var(--su-accent)"></van-icon>
          </view>
          <view class="cert-title">{{ selectedCert.subject_name }}</view>
        </view>
        <view class="detail-stats">
          <view class="detail-stat">
            <view class="detail-value">{{ selectedCert.carbon_kg.toFixed(1) }}</view>
            <view class="detail-label">{{ $t('certificate.carbon_amount') }}</view>
          </view>
          <view class="detail-stat">
            <view class="detail-value">{{ formatDate(selectedCert.issued_at) }}</view>
            <view class="detail-label">{{ $t('certificate.issued_date') }}</view>
          </view>
        </view>
        <view class="detail-info">
          <van-cell :title="$t('certificate.cert_no')" :value="selectedCert.cert_no"></van-cell>
          <van-cell :title="$t('certificate.type')" :value="selectedCert.subject_type === 'USER' ? $t('certificate.user_cert') : $t('certificate.team_cert_label')"></van-cell>
          <!-- 这里放的是平台内部哈希链的摘要，不是公链上的交易哈希。
               早前写「链上存证」，等于让用户以为有第三方共识在替这一页背书 ——
               本项目没有链，这句话本身就是最该被剿掉的「界面说假话」。 -->
          <van-cell
            :title="$t('certificate.on_chain')"
            :value="truncateHash(selectedCert.payload_hash) || '—'"
            :label="$t('certificate.on_chain_hint')"
          ></van-cell>
        </view>
        <view class="detail-actions">
          <!-- 证书只是「减碳了多少」，读者真正想核对的是「这一批料是不是真的」。
               链路由后端给（verify_url），前端不拼批次号：source_ref 在真实库里
               未必是批次号，猜一个跳过去只会跳到空页。 -->
          <van-button
            v-if="selectedCert.verify_url"
            block
            type="primary"
            plain
            @click="openVerifySource"
          >
            <van-icon name="scan"></van-icon> {{ $t('certificate.verify_source') }}
          </van-button>
          <van-button block type="primary" @click="shareCertificate">{{ $t('certificate.share') }}</van-button>
          <van-button block @click="showDetailModal = false">{{ $t('common.back') }}</van-button>
        </view>
      </view>
    </van-popup>
  </view>
</template>

<script setup>
import { ref, computed, onMounted } from 'vue'
import { useRouter } from 'vue-router'
import { showSuccessToast, showFailToast } from 'vant'
import { getMyCertificates, issueCertificate } from '@/api/certificate'
import { resolveLinkTarget } from '@/utils/linkTarget'
import { userFacingError } from '@/utils/apiFailure'
import SkeletonLoader from '@/components/SkeletonLoader.vue'
import ErrorBoundary from '@/components/ErrorBoundary.vue'
import { useI18nStore } from '@/locale/i18n'

const router = useRouter()
const { t, locale } = useI18nStore()
const loading = ref(true)
const refreshing = ref(false)
const error = ref(null)
const certificates = ref([])
const activeTab = ref('all')
const showIssueModal = ref(false)
const showDetailModal = ref(false)
const issuing = ref(false)
const selectedCert = ref(null)

const issueForm = ref({
  subjectType: 'USER',
  subjectId: '',
})

// 「累计减碳」不能把证书的 carbon_kg 加起来：每张证书载的是**签发那一刻的
// 累计减碳量**（后端 IssueCert 取碳账户总量），是快照不是增量。同一个人同一
// 批料连签两张，相加就把这份减碳数了两遍（实拍：7.65kg 连签两次 → 页面 15.3）。
// 所以取最大值 = 最新一张快照 = 这个人真实的累计减碳。
const totalCarbon = computed(() =>
  certificates.value.reduce((max, c) => Math.max(max, Number(c.carbon_kg) || 0), 0),
)
// 团队证书张数：computed 已经是数字，模板里直接插值。
// 早前模板写成 `teams.length`，对数字取 length 恒为 undefined，
// 第三张统计卡在页面上永远是个空白格（实拍抓到的）。
const teamCertCount = computed(() => certificates.value.filter(c => c.subject_type === 'TEAM').length)
// 签发类型的中文展示：USER / TEAM 只活在下发参数里，不直接上屏。
const subjectTypeLabel = computed(() =>
  issueForm.value.subjectType === 'TEAM' ? t('certificate.team_type') : t('certificate.user_type'),
)

const filteredCertificates = computed(() => {
  if (activeTab.value === 'all') return certificates.value
  return certificates.value.filter(c => c.subject_type === activeTab.value.toUpperCase())
})

function formatDate(dateStr) {
  if (!dateStr) return '-'
  return new Date(dateStr).toLocaleDateString(locale.value)
}

function truncateHash(hash) {
  if (!hash) return '-'
  return `${hash.slice(0, 8)}...${hash.slice(-6)}`
}

function onTabChange(name) {
  activeTab.value = name
}

function viewCertificate(cert) {
  selectedCert.value = cert
  showDetailModal.value = true
}

// verify_url 可能是站内路由（/dpp-scan?batch=…），也可能是签发方给的绝对地址。
// 判别逻辑在 utils/linkTarget（纯函数，可单测）：站内用 router.push 保住 SPA，
// 站外整页跳转——把外链塞给 vue-router 会跳成站内 404。
function openVerifySource() {
  const target = resolveLinkTarget(selectedCert.value && selectedCert.value.verify_url)
  if (target.kind === 'none' || target.kind === 'invalid') return
  showDetailModal.value = false
  if (target.kind === 'external') {
    window.location.href = target.href
    return
  }
  router.push(target.href)
}

async function load() {
  loading.value = true
  refreshing.value = false
  error.value = null
  try {
    const result = await getMyCertificates()
    certificates.value = result.certificates || []
  } catch (e) {
    // 不直传 e?.message：接口一挂就变成英文原文，用户以为是证书有问题
    error.value = userFacingError(e, t, 'certificate.load_failed')
  } finally {
    loading.value = false
    refreshing.value = false
  }
}

async function submitIssue() {
  if (!issueForm.value.subjectType) {
    showFailToast(t('certificate.issue_select_type'))
    return
  }
  if (issueForm.value.subjectType === 'TEAM' && !issueForm.value.subjectId) {
    showFailToast(t('certificate.issue_team_id_required'))
    return
  }
  issuing.value = true
  try {
    await issueCertificate({
      subject_type: issueForm.value.subjectType,
      subject_id: issueForm.value.subjectType === 'TEAM' ? parseInt(issueForm.value.subjectId) : undefined,
    })
    showSuccessToast(t('certificate.issue_success'))
    showIssueModal.value = false
    await load()
  } catch (e) {
    showFailToast(userFacingError(e, t, 'certificate.issue_failed'))
  } finally {
    issuing.value = false
  }
}

function shareCertificate() {
  if (typeof wx !== 'undefined' && wx && typeof wx.shareAppMessage === 'function') {
    wx.shareAppMessage({
      title: t('certificate.share_title', { value: selectedCert.value?.carbon_kg.toFixed(1) }),
      path: `/pages/CertificateView?cert_no=${selectedCert.value?.cert_no}`,
    })
  } else {
    // Web fallback: copy link
    const url = `${window.location.origin}/pages/CertificateView?cert_no=${selectedCert.value?.cert_no}`
    navigator.clipboard?.writeText(url)
    showSuccessToast(t('certificate.link_copied'))
  }
}

onMounted(load)
</script>

<style scoped>
.certificate-center-page {
  min-height: 100vh;
  background: var(--su-ground);
  padding-top: 56px;
  padding-bottom: 24px;
}
.stats-section {
  display: flex;
  gap: 12px;
  padding: 16px 12px;
}
.stat-card {
  flex: 1;
  background: var(--su-surface);
  padding: 16px 10px;
  border-radius: var(--su-radius-card);
  text-align: center;
  box-shadow: var(--su-shadow);
}
.stat-value {
  font-size: 24px;
  font-weight: 700;
  color: var(--su-accent);
}
.stat-label {
  font-size: 12px;
  color: var(--su-text-2);
  margin-top: 4px;
}
.filter-tabs {
  padding: 0 16px;
  margin-bottom: 8px;
}
.certificate-list {
  padding: 0 16px;
}
.cert-item {
  display: flex;
  align-items: center;
  gap: 12px;
  background: var(--su-surface);
  padding: 14px;
  border-radius: var(--su-radius-card);
  margin-bottom: 10px;
  box-shadow: var(--su-shadow);
}
.cert-badge {
  width: 48px;
  height: 48px;
  border-radius: 50%;
  background: rgba(224, 163, 60, 0.14);
  display: flex;
  align-items: center;
  justify-content: center;
}
.cert-info {
  flex: 1;
}
.cert-no {
  font-size: 14px;
  font-weight: 600;
  color: var(--su-text-1);
}
.cert-subject {
  font-size: 13px;
  color: var(--su-text-2);
  margin-top: 2px;
}
.cert-meta {
  font-size: 11px;
  color: var(--su-text-3);
  margin-top: 4px;
  display: flex;
  gap: 8px;
}
.cert-carbon {
  text-align: right;
}
.carbon-value {
  font-size: 20px;
  font-weight: 700;
  color: var(--su-primary);
}
.carbon-unit {
  font-size: 11px;
  color: var(--su-text-2);
}
.issue-modal, .detail-modal {
  padding: 20px;
}
.modal-title {
  font-size: 18px;
  font-weight: 600;
  color: var(--su-text-1);
  margin-bottom: 16px;
  text-align: center;
}
.modal-hint {
  margin: -6px 0 14px;
  font-size: 12px;
  line-height: 18px;
  color: var(--su-text-3);
  text-align: center;
}
.modal-actions {
  margin-top: 20px;
  display: flex;
  flex-direction: column;
  gap: 10px;
}
.detail-header {
  text-align: center;
  margin-bottom: 20px;
}
.cert-icon {
  width: 72px;
  height: 72px;
  margin: 0 auto 12px;
  border-radius: 50%;
  background: rgba(224, 163, 60, 0.14);
  display: flex;
  align-items: center;
  justify-content: center;
}
.cert-title {
  font-size: 18px;
  font-weight: 600;
  color: var(--su-text-1);
}
.detail-stats {
  display: flex;
  gap: 16px;
  margin-bottom: 20px;
}
.detail-stat {
  flex: 1;
  background: var(--su-ground);
  padding: 16px;
  border-radius: var(--su-radius-btn);
  text-align: center;
}
.detail-value {
  font-size: 20px;
  font-weight: 700;
  color: var(--su-accent);
}
.detail-label {
  font-size: 12px;
  color: var(--su-text-2);
  margin-top: 4px;
}
.detail-actions {
  margin-top: 20px;
  display: flex;
  flex-direction: column;
  gap: 10px;
}
</style>
