<template>
  <view class="planet-page">
    <van-nav-bar
      :title="t('planet.title')"
      :left-text="t('common.back')"
      left-arrow
      @click-left="goBack"
      :border="false"
      fixed
    />

    <view class="planet-content">
      <!-- 当前进度 -->
      <view class="progress-section">
        <view class="progress-header">
          <text class="progress-label">{{ t('planet.current') }}</text>
          <text class="progress-value">{{ currentPlanet?.name || t('planet.default_planet') }}</text>
        </view>
        <view class="progress-bar-wrap">
          <van-progress
            :percentage="progressPercent"
            :show-pivot="false"
            stroke-width="8"
            color="var(--su-primary)"
            track-color="var(--su-primary-tint)"
          />
          <text class="progress-text">
            {{ toFixed(userCarbonKg, 1) }} / {{ toFixed(nextPlanetKg, 0) }} kg
          </text>
        </view>
      </view>

      <!-- 星球列表 -->
      <view class="planet-grid">
        <view
          v-for="planet in planets"
          :key="planet.id"
          class="planet-card"
          :class="{ 'planet-unlocked': planet.is_unlocked, 'planet-current': planet.code === currentPlanetCode }"
          @click="showPlanetDetail(planet)"
        >
          <view class="planet-icon">
            <van-icon
              :name="planet.is_unlocked ? 'checked' : 'star'"
              :color="planet.is_unlocked ? '#ffd700' : '#ccc'"
              size="24"
            />
            <text v-if="planet.is_unlocked" class="unlock-badge">✓</text>
          </view>
          <view class="planet-info">
            <text class="planet-name">{{ planet.name }}</text>
            <text class="planet-req">{{ toFixed(planet.unlock_carbon_kg, 0) }} kg</text>
          </view>
        </view>
      </view>

      <!-- 解锁奖励 -->
      <view class="reward-section" v-if="nextPlanet">
        <view class="reward-card">
          <van-icon name="gift" color="var(--su-accent)" size="20" />
          <text class="reward-text">{{ t('planet.reward', { name: nextPlanet.name, points: nextPlanet.reward_points }) }}</text>
        </view>
      </view>
    </view>
  </view>
</template>

<script setup>
import { ref, computed, onMounted } from 'vue'
import { useRouter } from 'vue-router'
import { showToast } from 'vant'
import { useGamificationStore } from '@/store/gamification'
import { getPlanetState, getNextPlanet, calculatePlanetProgress } from '@/api/planet'
import { useI18nStore } from '@/locale/i18n'

const router = useRouter()
const { t } = useI18nStore()
const gamificationStore = useGamificationStore()

const planets = ref([])
const loading = ref(false)

const currentPlanet = computed(() => {
  const state = gamificationStore.planetState
  if (!state || !state.planets) return null
  return state.planets.find(p => p.code === state.current_planet) || null
})

const currentPlanetCode = computed(() => {
  return gamificationStore.planetState?.current_planet || ''
})

const nextPlanet = computed(() => {
  return getNextPlanet(planets.value)
})

const nextPlanetKg = computed(() => {
  return gamificationStore.planetState?.next_planet_kg || 0
})

const userCarbonKg = computed(() => {
  return gamificationStore.center?.level_progress_kg || 0
})

const progressPercent = computed(() => {
  return calculatePlanetProgress(userCarbonKg.value, nextPlanetKg.value)
})

function goBack() {
  if (typeof wx !== 'undefined' && wx.navigateBack) {
    wx.navigateBack()
  } else {
    router.back()
  }
}

function showPlanetDetail(planet) {
  showToast({ message: `${planet.name}：${planet.description}`, duration: 2000 })
}

function toFixed(v, n = 0) {
  const num = Number(v)
  if (isNaN(num)) return '0'
  return num.toFixed(n)
}

async function loadPlanets() {
  loading.value = true
  try {
    const state = await getPlanetState()
    planets.value = state.planets
    gamificationStore.setPlanetState(state)
  } catch (e) {
    console.error('Failed to load planets:', e)
  } finally {
    loading.value = false
  }
}

onMounted(loadPlanets)
</script>

<style scoped>
.planet-page {
  background: linear-gradient(180deg, #1a237e 0%, #0d47a1 50%, #01579b 100%);
  min-height: 100vh;
  padding-top: 56px;
}

.planet-content {
  padding: 16px;
}

.progress-section {
  background: rgba(255, 255, 255, 0.1);
  border-radius: 16px;
  padding: 16px;
  margin-bottom: 16px;
}

.progress-header {
  display: flex;
  justify-content: space-between;
  align-items: center;
  margin-bottom: 12px;
}

.progress-label {
  color: rgba(255, 255, 255, 0.8);
  font-size: 14px;
}

.progress-value {
  color: #fff;
  font-size: 16px;
  font-weight: 600;
}

.progress-bar-wrap {
  position: relative;
}

.progress-text {
  position: absolute;
  right: 0;
  top: -20px;
  color: rgba(255, 255, 255, 0.7);
  font-size: 12px;
}

.planet-grid {
  display: grid;
  grid-template-columns: repeat(4, 1fr);
  gap: 12px;
  margin-bottom: 16px;
}

.planet-card {
  background: rgba(255, 255, 255, 0.1);
  border-radius: 12px;
  padding: 12px 8px;
  text-align: center;
  position: relative;
}

.planet-card.planet-unlocked {
  background: rgba(255, 215, 0, 0.2);
  border: 1px solid rgba(255, 215, 0, 0.5);
}

.planet-card.planet-current {
  border: 2px solid var(--su-primary);
  box-shadow: 0 0 10px rgba(76, 175, 80, 0.5);
}

.planet-icon {
  position: relative;
  margin-bottom: 8px;
}

.unlock-badge {
  position: absolute;
  top: -4px;
  right: -4px;
  font-size: 10px;
  color: #fff;
}

.planet-name {
  color: #fff;
  font-size: 12px;
  display: block;
  margin-bottom: 4px;
}

.planet-req {
  color: rgba(255, 255, 255, 0.6);
  font-size: 10px;
}

.reward-section {
  margin-top: 16px;
}

.reward-card {
  background: rgba(255, 152, 0, 0.2);
  border: 1px solid rgba(255, 152, 0, 0.5);
  border-radius: 12px;
  padding: 12px;
  display: flex;
  align-items: center;
  gap: 8px;
}

.reward-text {
  color: var(--su-accent);
  font-size: 13px;
  flex: 1;
}
</style>
