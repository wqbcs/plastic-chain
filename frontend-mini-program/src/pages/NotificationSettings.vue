<template>
  <van-nav-bar :title="t('notify.settings_title')" :left-text="t('notify.back')" left-arrow @click-left="onBack" safe-area-inset-top />

  <view class="settings-page">
    <view class="settings-head">
      <div class="settings-title">{{ t('notify.settings_title') }}</div>
      <div class="settings-underline"></div>
    </view>

    <view class="section-head">
      <span class="section-dot"></span>
      <span class="section-label">{{ t('notify.settings_types') }}</span>
    </view>

    <view class="settings-card">
      <view v-for="item in types" :key="item.event_type" class="setting-row">
        <span class="setting-icon">
          <van-icon :name="iconFor(item.event_type)" />
        </span>
        <span class="setting-label">{{ item.label }}</span>
        <!-- Vant 4 的 Switch 打开态配色 prop 是 active-color；`color` 早已不是它的 prop，
             写了等于没设，开关会是默认蓝色，跟全站品牌绿不一致。 -->
        <van-switch
          class="setting-switch"
          :model-value="isOn(item.event_type)"
          active-color="var(--su-primary)"
          size="22"
          @change="(v) => onToggle(item.event_type, v)"
        />
      </view>
    </view>

    <van-empty v-if="loadError" :description="t('notify.settings_load_failed')" />
    <van-empty v-else-if="!loading && !types.length" :description="t('notify.settings_empty')" />

    <view class="note-card">
      <div class="note-item">{{ t('notify.settings_note_sync') }}</div>
      <div class="note-item">{{ t('notify.settings_note_off') }}</div>
    </view>
  </view>
</template>

<script setup>
import { ref, onMounted } from 'vue'
import { useRouter } from 'vue-router'
import { showToast } from 'vant'
import { useNotificationStore } from '@/store/notification'
import { useI18nStore } from '@/locale/i18n'

const router = useRouter()
const store = useNotificationStore()
const { t } = useI18nStore()
const types = ref([])
const loadError = ref(false)
const loading = ref(true)

onMounted(async () => {
  const settings = await store.loadSettings()
  if (!settings || !Array.isArray(settings.types)) {
    // 不伪造默认目录：目录必须来自服务端，否则会展示「永远不会到达的通知」。
    loadError.value = true
    loading.value = false
    return
  }
  types.value = settings.types
  loading.value = false
})

function isOn(type) {
  if (store.subscriptions && type in store.subscriptions) {
    return store.subscriptions[type]
  }
  // 偏好缺键回落目录默认开关；目录也未取到时才按开启兜底。
  return store.settings ? store.settings.default_on !== false : true
}

function iconFor(type) {
  const k = (type || '').toLowerCase()
  if (k.includes('verify')) return 'certificate'
  if (k.includes('streak') || k.includes('badge')) return 'good-job'
  if (k.includes('planet')) return 'gem'
  return 'bell'
}

async function onToggle(type, val) {
  try {
    await store.toggleSubscription(type, val)
  } catch (e) {
    // 保存失败时 store 已回滚本地值，这里只需如实提示。
    showToast(t('notify.settings_save_failed'))
  }
}

function onBack() {
  router.back()
}
</script>

<style scoped>
.settings-page {
  min-height: 100vh;
  background: var(--su-ground);
  padding: 16px 16px 32px;
}

.settings-head {
  padding: 8px 4px 0;
}
.settings-title {
  font-size: 24px;
  font-weight: 700;
  color: var(--su-text-1);
}
.settings-underline {
  width: 44px;
  height: 4px;
  border-radius: 999px;
  background: var(--su-accent);
  margin-top: 10px;
}

.section-head {
  display: flex;
  align-items: center;
  gap: 8px;
  margin: 22px 4px 12px;
}
.section-dot {
  width: 8px;
  height: 8px;
  border-radius: 50%;
  background: var(--su-accent);
}
.section-label {
  font-size: 15px;
  font-weight: 600;
  color: var(--su-text-2);
}

.settings-card {
  background: var(--su-surface);
  border-radius: var(--su-radius-card);
  box-shadow: var(--su-shadow);
  padding: 4px 16px;
}
.setting-row {
  display: flex;
  align-items: center;
  gap: 14px;
  padding: 16px 0;
}
.setting-row + .setting-row {
  border-top: 1px solid var(--su-line);
}
.setting-icon {
  display: inline-flex;
  width: 40px;
  height: 40px;
  border-radius: var(--su-radius-icon);
  background: var(--su-primary-tint);
  color: var(--su-primary);
  align-items: center;
  justify-content: center;
  font-size: 20px;
  flex: none;
}
.setting-label {
  flex: 1;
  font-size: 15px;
  font-weight: 600;
  color: var(--su-text-1);
}

.note-card {
  margin-top: 22px;
  background: var(--su-primary-tint);
  border-radius: var(--su-radius-card);
  padding: 16px 18px;
}
.note-item {
  font-size: 13px;
  line-height: 1.6;
  color: var(--su-text-2);
}
.note-item + .note-item {
  margin-top: 10px;
  padding-top: 10px;
  border-top: 1px solid rgba(31, 77, 51, 0.12);
}
</style>
