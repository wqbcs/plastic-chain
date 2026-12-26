<!-- LazyLoad.vue - Image lazy loading component -->
<!-- Follows Vue3 Composition API pattern, inspired by vue-lazyload best practices -->
<template>
  <img :src="src" :alt="alt" v-if="loaded" class="lazy-img" />
  <div v-else class="lazy-placeholder">{{ t('common.loading') }}</div>
</template>

<script setup>
import { ref, onMounted } from 'vue'
import { useI18nStore } from '@/locale/i18n'

const { t } = useI18nStore()

const props = defineProps({
  src: {
    type: String,
    required: true
  },
  alt: {
    type: String,
    default: ''
  }
})

const loaded = ref(false)

onMounted(() => {
  const img = new Image()
  img.onload = () => {
    loaded.value = true
  }
  img.onerror = () => {
    // Fallback image logic here
    loaded.value = true
  }
  img.src = props.src
})
</script>

<style scoped>
.lazy-img {
  width: 100%;
  display: block;
}
.lazy-placeholder {
  width: 100%;
  height: 200px;
  background: #f5f5f5;
  display: flex;
  align-items: center;
  justify-content: center;
  color: #999;
}
</style>