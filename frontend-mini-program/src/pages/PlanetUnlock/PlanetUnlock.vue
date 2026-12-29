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
          <!-- 还没解锁任何星球时，「当前星球 水星」是错的：水星正是还没解锁的那颗。
               头部要跟着真实状态改口，否则下面「还差 10kg 解锁水星」和上面「当前星球水星」
               摆在一起，等于同一屏自相矛盾。 -->
          <text class="progress-label">{{ hasUnlockedAny ? t('planet.current') : t('planet.next_target') }}</text>
          <view class="progress-right">
            <text class="progress-value">{{ targetPlanetName }}</text>
            <!-- 已解锁几颗是这一页的主线成就，藏在网格里没人会去数 -->
            <text class="progress-count">{{ t('planet.unlocked_count', { done: unlockedCount, total: planets.length }) }}</text>
          </view>
        </view>
        <view class="progress-bar-wrap">
          <van-progress
            :percentage="progressPercent"
            :show-pivot="false"
            stroke-width="8"
            color="var(--su-primary)"
            track-color="var(--su-primary-tint)"
          />
          <!-- 刻度放在进度条下方两端。旧写法把这段文字绝对定位到条的上方右侧，
               结果和水星/金星的名字压在一起（图上两个文字重叠）。
               左端必须和「还差 X kg」同源：两个数字出自同一份 total_carbon_kg，
               一旦分头取值就会出现「左端 0.0 kg、右端 10 kg、提示还差 2.3 kg」。 -->
          <view class="progress-scale">
            <text class="progress-scale__item">{{ t('planet.accumulated', { kg: toFixed(userCarbonKg, 1) }) }}</text>
            <text class="progress-scale__item">{{ toFixed(nextPlanetKg, 0) }} kg</text>
          </view>
        </view>
        <!-- 进度条只说明「大概到哪了」，能行动的信息是「还差多少」 -->
        <text v-if="gapHint" class="progress-hint">{{ gapHint }}</text>
      </view>

      <!-- 加载失败/无数据时明说，别留一片只有渐变背景的空白 -->
      <view v-if="loadError" class="planet-empty">
        <text class="planet-empty__text">{{ loadError }}</text>
      </view>

      <!-- 星球列表 -->
      <view v-else class="planet-grid">
        <view
          v-for="planet in planets"
          :key="planet.id"
          class="planet-card"
          :class="[
            'planet-card--' + orbState(planet),
            { 'planet-unlocked': planet.is_unlocked, 'planet-current': planet.code === currentPlanetCode },
          ]"
          @click="showPlanetDetail(planet)"
        >
          <!-- 球体：颜色跟 code、直径跟阈值、状态跟解锁态。旧版是 8 颗一模一样的
               van-icon star，水星和海王星长得完全相同，这个网格等于没有信息。 -->
          <view class="planet-orb-wrap">
            <view
              class="planet-orb"
              :style="orbStyle(planet)"
            >
              <van-icon v-if="planet.is_unlocked" name="success" size="14" color="#fff" />
            </view>
          </view>
          <view class="planet-info">
            <text class="planet-name">{{ planet.name }}</text>
            <text class="planet-req">{{ toFixed(planet.unlock_carbon_kg, 0) }} kg</text>
          </view>
        </view>
      </view>

      <!-- 解锁奖励：这一条只是「解锁能得到什么」的说明，不是按钮。
           旧版用琥珀描边实心块，看着像能点，点了没反应——比不写更伤。 -->
      <view class="reward-section" v-if="nextPlanet">
        <view class="reward-card">
          <van-icon name="gift" color="var(--su-accent)" size="18" />
          <text class="reward-text">{{ t('planet.reward', { name: nextPlanet.name, points: nextPlanet.reward_points }) }}</text>
        </view>
      </view>

      <!-- P0 出口：这一页没有一个能点的动作，学生看完进度只能返回。
           把「还差多少」变成一句可执行的指令，落到投递页。 -->
      <view v-if="nextPlanet" class="planet-cta">
        <van-button type="primary" round block :loading="loading" @click="goRecycle">
          {{ ctaText }}
        </van-button>
      </view>
    </view>
  </view>
</template>

<script setup>
import { ref, computed, onMounted } from 'vue'
import { useRouter } from 'vue-router'
import { showToast } from 'vant'
import { useGamificationStore } from '@/store/gamification'
import { getPlanetState, getNextPlanet, calculatePlanetProgress, getPlanetProgress, planetGapKg } from '@/api/planet'
import { planetOrbStyle, planetOrbState } from '@/utils/planetVisual'
import { useI18nStore } from '@/locale/i18n'

const router = useRouter()
const { t } = useI18nStore()
const gamificationStore = useGamificationStore()

const planets = ref([])
const loading = ref(false)
const loadError = ref('')
// 服务端进度（/planets/progress）。拿不到就退回客户端算法，不阻塞页面渲染。
const serverProgress = ref(null)

const currentPlanet = computed(() => {
  const state = gamificationStore.planetState
  if (!state || !state.planets) return null
  return state.planets.find(p => p.code === state.current_planet) || null
})

const currentPlanetCode = computed(() => {
  return gamificationStore.planetState?.current_planet || ''
})

const nextPlanet = computed(() => {
  return getNextPlanet(Array.isArray(planets.value) ? planets.value : [])
})

const nextPlanetKg = computed(() => {
  return gamificationStore.planetState?.next_planet_kg || 0
})

/** 是否已经解锁了至少一颗星球：决定头部写「当前星球」还是「下一颗星球」。 */
const hasUnlockedAny = computed(() => {
  return (Array.isArray(planets.value) ? planets.value : []).some((p) => p && p.is_unlocked)
})

/** 头部展示的目标星球：优先下一颗要解锁的；全解锁后退回当前星球。 */
const targetPlanetName = computed(() => {
  const next = nextPlanet.value
  if (next && next.name) return next.name
  return (currentPlanet.value && currentPlanet.value.name) || t('planet.default_planet')
})

const userCarbonKg = computed(() => {
  // 三级兜底，顺序即可信度，且必须与「还差 X kg」同源：
  //  1. /planets 信封自带的 total_carbon_kg——它和解锁判定出自同一个入参，最可信；
  //  2. /planets/progress 的 total_carbon_kg——同一份后端算法，只是另一个接口；
  //  3. 游戏化中心的 level_progress_kg——跨模块借用，仅在上两者都取不到时兜底。
  // 旧实现只有第 3 条，而 planetState 当时根本没有 current_carbon_kg 字段，
  // 于是进度条左端永远是 0.0 kg，与「再回收 2.3 kg」同屏打架。
  const fromState = gamificationStore.planetState && gamificationStore.planetState.total_carbon_kg
  if (typeof fromState === 'number') return fromState
  if (serverProgress.value && typeof serverProgress.value.total_carbon_kg === 'number') {
    return serverProgress.value.total_carbon_kg
  }
  return (gamificationStore.center && gamificationStore.center.level_progress_kg) || 0
})

/** 已解锁颗数：优先信封统计，缺了就自己数，绝不显示 NaN/undefined。 */
const unlockedCount = computed(() => {
  const fromState = gamificationStore.planetState && gamificationStore.planetState.total_unlocked
  if (typeof fromState === 'number') return fromState
  return (Array.isArray(planets.value) ? planets.value : []).filter((p) => p && p.is_unlocked).length
})

/** 还差多少 kg 解锁下一颗：进度提示与底部 CTA 共用这一个数，绝不各算一遍。 */
const remainingGapKg = computed(() => {
  const sp = serverProgress.value
  const target = sp && sp.next_planet_kg ? sp.next_planet_kg : nextPlanetKg.value
  const current = sp && Number.isFinite(sp.total_carbon_kg) ? sp.total_carbon_kg : userCarbonKg.value
  if (!target) return 0
  return Math.max(0, planetGapKg(current, target))
})

/** 底部 CTA：把「还差多少」说成一句能直接执行的话。 */
const ctaText = computed(() => {
  const gap = remainingGapKg.value
  if (gap <= 0) return t('planet.cta_keep')
  return t('planet.cta_gap', { kg: toFixed(gap, 1) })
})

function orbStyle(planet) {
  const s = planetOrbStyle(planet)
  return {
    width: s.size + 'px',
    height: s.size + 'px',
    background: `radial-gradient(circle at 32% 28%, ${s.core} 0%, ${s.core} 32%, ${s.edge} 100%)`,
  }
}

function orbState(planet) {
  return planetOrbState(planet, nextPlanet.value && nextPlanet.value.code)
}

function goRecycle() {
  router.push('/ai')
}

const progressPercent = computed(() => {
  // 服务端进度优先：它和「是否真的解锁」是同一份判定。
  if (serverProgress.value && serverProgress.value.all_unlocked) return 100
  if (serverProgress.value && Number.isFinite(serverProgress.value.progress)) {
    return Math.min(100, Math.max(0, Math.round(serverProgress.value.progress)))
  }
  return calculatePlanetProgress(userCarbonKg.value, nextPlanetKg.value)
})

/**
 * 「还差 X kg 解锁 Y」。
 *
 * 三个来源的优先级（从可信到次之）：服务端 progress → /planets 的下一颗门槛 → 不显示。
 * 全部解锁时说明白，而不是让进度条停在 100% 让人猜是不是卡住了。
 */
const gapHint = computed(() => {
  const sp = serverProgress.value
  if (sp && sp.all_unlocked) return t('planet.all_unlocked')
  const name = nextPlanet.value && nextPlanet.value.name
  if (!name) return ''
  const gap = remainingGapKg.value
  if (gap <= 0) return ''
  // 星球名字已经在头部「下一颗星球 · 水星」出现过，文案里再点一遍就是同一屏说两遍，
  // 所以这里只说差多少、给动作（再回收多少）。
  return t('planet.gap_action', { kg: toFixed(gap, 1) })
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
  loadError.value = ''
  try {
    const state = await getPlanetState()
    // 后端没返回 planets（空信封 / 字段变更）时不能把 undefined 塞进 ref：
    // computed 里 getNextPlanet(planets.value) 会当场 .find of undefined，
    // 整页白屏，而且控制台只有一句看不出因果的 TypeError。
    const list = state && Array.isArray(state.planets) ? state.planets : []
    planets.value = list
    gamificationStore.setPlanetState(state)
    if (list.length === 0) loadError.value = t('planet.empty')
  } catch (e) {
    // 以前只 console.error，页面上什么都不说，看着像页面坏了。
    console.error('Failed to load planets:', e)
    planets.value = []
    loadError.value = t('planet.load_failed')
  } finally {
    loading.value = false
  }
}

onMounted(loadPlanets)

// 进度单独拉：它失败不该把整页打成「加载失败」——主体（星球列表）已经渲染出来了，
// 只是少了「还差 X kg」这一句，进度条自动退回客户端算法。
onMounted(async () => {
  try {
    serverProgress.value = await getPlanetProgress()
  } catch (e) {
    serverProgress.value = null
  }
})
</script>

<style scoped>
.planet-page {
  background: linear-gradient(180deg, #1a237e 0%, #0d47a1 50%, #01579b 100%);
  min-height: 100vh;
  padding-top: 56px;
}

.planet-content {
  padding: 16px;
  /* 内容撑不满一屏时，让底部主按钮贴底而不是浮在半空；
     内容变长时按钮自然随流下移，不需要 sticky/fixed 那套定位接管。 */
  display: flex;
  flex-direction: column;
  min-height: calc(100vh - 56px);
  box-sizing: border-box;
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

/* 右侧两行：星球名 + 已解锁颗数 */
.progress-right {
  display: flex;
  flex-direction: column;
  align-items: flex-end;
  gap: 2px;
}

.progress-count {
  color: rgba(255, 255, 255, 0.66);
  font-size: 11px;
}

.progress-bar-wrap {
  position: relative;
}

.progress-scale {
  display: flex;
  justify-content: space-between;
  margin-top: 6px;
}

.progress-scale__item {
  color: rgba(255, 255, 255, 0.7);
  font-size: 12px;
}

/* 「还差 X kg 解锁 Y」：深蓝底上要够亮，且不能压在进度条上 */
.progress-hint {
  display: block;
  margin-top: 10px;
  color: rgba(255, 255, 255, 0.92);
  font-size: 13px;
  line-height: 1.4;
}

.planet-grid {
  display: grid;
  grid-template-columns: repeat(4, 1fr);
  gap: 12px;
  margin-bottom: 16px;
}

.planet-empty {
  background: rgba(255, 255, 255, 0.08);
  border: 1px solid rgba(255, 255, 255, 0.16);
  border-radius: 12px;
  padding: 20px 16px;
  margin-bottom: 16px;
  text-align: center;
}

.planet-empty__text {
  color: rgba(255, 255, 255, 0.82);
  font-size: 13px;
  line-height: 1.6;
}

.planet-card {
  background: rgba(255, 255, 255, 0.1);
  border-radius: 12px;
  padding: 12px 6px 10px;
  text-align: center;
  position: relative;
  border: 1px solid transparent;
}

.planet-card.planet-unlocked {
  background: rgba(255, 215, 0, 0.16);
  border-color: rgba(255, 215, 0, 0.42);
}

.planet-card.planet-current {
  border: 2px solid var(--su-primary);
  box-shadow: 0 0 10px rgba(76, 175, 80, 0.45);
}

/* 球体：底色由内联 style 给（code 决定色相、阈值决定直径），
   这里只管光影与三种状态。 */
.planet-orb-wrap {
  display: flex;
  align-items: center;
  justify-content: center;
  min-height: 58px;
  margin-bottom: 6px;
}

.planet-orb {
  border-radius: 50%;
  display: flex;
  align-items: center;
  justify-content: center;
  /* 1px 亮描边让深蓝球（海王星）不融进深蓝卡底——深底上的深球是这套色板唯一
     会「糊边」的组合，靠这条线把球和卡分开。 */
  box-shadow: inset -3px -4px 8px rgba(0, 0, 0, 0.28), 0 2px 6px rgba(0, 0, 0, 0.25),
    0 0 0 1px rgba(255, 255, 255, 0.2);
  transition: transform 0.2s ease;
}

/* 未解锁：压暗但保留色相。opacity 0.34 + grayscale 0.55 会把 8 颗球统一成
   一片灰蓝雾——那只是把「同一枚灰星」换成「同一团雾」，星球之间照样分不出。
   目标是「一眼看出是哪颗，又一眼看出还没到手」。 */
.planet-card--locked .planet-orb {
  opacity: 0.62;
  filter: grayscale(0.22) brightness(0.92);
}

/* 下一颗：外环呼吸，唯一一个「正在接近」的视觉信号 */
.planet-card--next .planet-orb {
  box-shadow: inset -3px -4px 8px rgba(0, 0, 0, 0.22), 0 0 0 3px rgba(255, 255, 255, 0.5),
    0 0 14px rgba(120, 200, 255, 0.5);
  animation: planet-breathe 2.4s ease-in-out infinite;
}

@keyframes planet-breathe {
  0%,
  100% {
    transform: scale(1);
  }
  50% {
    transform: scale(1.06);
  }
}

/* 已解锁：实心 + 勾 */
.planet-card--unlocked .planet-orb {
  opacity: 1;
  filter: none;
}

.planet-name {
  color: #fff;
  font-size: 12px;
  display: block;
  margin-bottom: 3px;
}

.planet-req {
  color: rgba(255, 255, 255, 0.62);
  font-size: 11px;
}

.reward-section {
  margin-top: 4px;
}

/* 说明条，不是按钮：去掉实心描边那种「可点」的错觉，改成左侧色标的浅底行 */
.reward-card {
  background: rgba(255, 255, 255, 0.08);
  border-left: 3px solid var(--su-accent);
  border-radius: 8px;
  padding: 10px 12px;
  display: flex;
  align-items: center;
  gap: 8px;
}

.reward-text {
  color: rgba(255, 255, 255, 0.9);
  font-size: 12px;
  line-height: 1.5;
  flex: 1;
}

/* 底部预留 104px：全局无障碍浮球固定在右下（高 56 + 底距 24），
   整宽主按钮不避让会被压住右半个字。
   margin-top:auto 让按钮在内容不足一屏时贴底，而不是挂在半屏处。 */
.planet-cta {
  margin-top: auto;
  padding-top: 16px;
  padding-bottom: 104px;
}
</style>
