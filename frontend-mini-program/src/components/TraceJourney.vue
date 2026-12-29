<template>
  <!-- 空态即「旅程预告」。这一屏的定位是「看见这袋料的完整旅程」，
       查询前若不给一个像素讲旅程，它就只是个搜索框。
       三个节点与查询后的时间线共用「投递 → 回收点 → 再生」的语义，
       轨道画虚线：还没发生的事不画成已经走完。 -->
  <view class="trace-journey">
    <text class="trace-journey__title">{{ t('trace.journey_title') }}</text>

    <view class="trace-journey__track">
      <!-- 虚线只靠「从左往右读」兜底方向感太弱，两段轨道各放一个 chevron：
           流转是单向的，箭头说清它往哪儿走。 -->
      <span class="trace-journey__arrow trace-journey__arrow--1" aria-hidden="true">›</span>
      <span class="trace-journey__arrow trace-journey__arrow--2" aria-hidden="true">›</span>
      <view class="trace-journey__node">
        <span class="trace-journey__dot"><van-icon name="bag-o" size="19" /></span>
        <text class="trace-journey__label">{{ t('trace.journey_dropoff') }}</text>
      </view>
      <view class="trace-journey__node">
        <span class="trace-journey__dot"><van-icon name="location-o" size="19" /></span>
        <text class="trace-journey__label">{{ t('trace.journey_point') }}</text>
      </view>
      <view class="trace-journey__node">
        <span class="trace-journey__dot"><van-icon name="replay" size="19" /></span>
        <text class="trace-journey__label">{{ t('trace.journey_produce') }}</text>
      </view>
    </view>

    <view class="trace-journey__facts">
      <view class="trace-journey__fact">
        <van-icon name="friends-o" size="13" color="var(--su-primary)" />
        <text>{{ t('trace.journey_who') }}</text>
      </view>
      <view class="trace-journey__fact">
        <van-icon name="exchange" size="13" color="var(--su-primary)" />
        <text>{{ t('trace.journey_flow') }}</text>
      </view>
      <view class="trace-journey__fact">
        <van-icon name="gift-o" size="13" color="var(--su-primary)" />
        <text>{{ t('trace.journey_result') }}</text>
      </view>
    </view>

    <text class="trace-journey__where">{{ t('trace.journey_where') }}</text>

    <!-- 学生刚投完料最想要的是「查我自己那袋」，而单号在投递记录里：
         这一条链必须给出来，否则他知道有溯源码也找不到它。 -->
    <button class="trace-journey__link" @click="$emit('mine')">
      {{ t('trace.journey_mine') }}
      <span aria-hidden="true">›</span>
    </button>
  </view>
</template>

<script setup>
import { useI18nStore } from '@/locale/i18n'

defineEmits(['mine'])

const { t } = useI18nStore()
</script>

<style scoped>
.trace-journey {
  margin: 4px 12px 0;
  padding: 20px 16px 16px;
  border-radius: var(--su-radius-card);
  background: var(--su-surface);
  box-shadow: var(--su-shadow);
}

.trace-journey__title {
  display: block;
  font-size: 15px;
  font-weight: 600;
  color: var(--su-text-1);
  text-align: center;
}

/* 轨道用 CSS 画：一条虚线横贯三节点，节点压在线上。
   比手画 SVG path 更稳——图标交给 Vant 官方线性图形，语义不会画错。 */
.trace-journey__track {
  position: relative;
  display: flex;
  justify-content: space-between;
  margin: 18px 6px 0;
}

.trace-journey__track::before {
  content: '';
  position: absolute;
  left: 22px;
  right: 22px;
  top: 22px;
  height: 0;
  border-top: 2px dashed rgba(31, 77, 51, 0.28);
}

/* 方向箭头压在两段虚线上，比虚线本身略重一档，读起来是「往这边走」 */
.trace-journey__arrow {
  position: absolute;
  top: 13px;
  font-size: 15px;
  font-weight: 700;
  line-height: 1;
  color: rgba(31, 77, 51, 0.42);
  pointer-events: none;
}

.trace-journey__arrow--1 {
  left: 30%;
}

.trace-journey__arrow--2 {
  left: 63%;
}

.trace-journey__node {
  position: relative;
  display: flex;
  flex-direction: column;
  align-items: center;
  gap: 7px;
  flex: 0 0 auto;
}

.trace-journey__dot {
  display: flex;
  align-items: center;
  justify-content: center;
  width: 44px;
  height: 44px;
  border-radius: 50%;
  background: var(--su-surface);
  border: 1.5px dashed rgba(31, 77, 51, 0.3);
  color: var(--su-primary);
}

.trace-journey__label {
  font-size: 12px;
  color: var(--su-text-2);
  white-space: nowrap;
}

.trace-journey__facts {
  margin-top: 18px;
  padding: 10px 12px;
  border-radius: 10px;
  background: var(--su-primary-tint);
}

.trace-journey__fact {
  display: flex;
  align-items: center;
  gap: 8px;
  padding: 3px 0;
  font-size: 12px;
  color: var(--su-text-2);
  line-height: 1.45;
}

.trace-journey__where {
  display: block;
  margin-top: 12px;
  font-size: 11px;
  color: var(--su-text-3);
  text-align: center;
  line-height: 1.5;
  white-space: normal;
  overflow-wrap: anywhere;
}

.trace-journey__link {
  display: block;
  width: 100%;
  margin-top: 10px;
  padding: 8px 0;
  background: transparent;
  border: none;
  border-top: 1px solid var(--su-line);
  font-size: 13px;
  font-weight: 500;
  color: var(--su-primary);
  text-align: center;
}
</style>
