<!-- DebouncedInput.vue - 防抖输入组件 -->
<!-- 参考：vue-use 的 useDebounce 最佳实践 -->

<template>
  <input
    v-debounce:input="debounceMs"
    :value="modelValue"
    :placeholder="placeholder"
    :type="type"
    :disabled="disabled"
    class="debounced-input"
    @input="handleInput"
    @change="handleChange"
  />
</template>

<script setup>
import { ref, watch } from 'vue'

const props = defineProps({
  modelValue: {
    type: String,
    default: ''
  },
  placeholder: {
    type: String,
    default: ''
  },
  type: {
    type: String,
    default: 'text'
  },
  disabled: {
    type: Boolean,
    default: false
  },
  debounceMs: {
    type: Number,
    default: 300
  }
})

const emit = defineEmits(['update:modelValue', 'change', 'search'])

const debounceTimer = ref(null)

function handleInput(e) {
  const value = e.target.value

  // 立即更新 v-model
  emit('update:modelValue', value)

  // 防抖触发搜索
  if (debounceTimer.value) {
    clearTimeout(debounceTimer.value)
  }
  debounceTimer.value = setTimeout(() => {
    emit('search', value)
    emit('change', value)
  }, props.debounceMs)
}

function handleChange(e) {
  emit('change', e.target.value)
}

// 组件销毁时清理定时器
defineOptions({ name: 'DebouncedInput' })
</script>

<style scoped>
.debounced-input {
  width: 100%;
  padding: 12px 16px;
  border: 1px solid #e0e0e0;
  border-radius: 8px;
  font-size: 14px;
  transition: border-color 0.2s;
  box-sizing: border-box;
}

.debounced-input:focus {
  outline: none;
  border-color: #4caf50;
  box-shadow: 0 0 0 2px rgba(76, 175, 80, 0.1);
}

.debounced-input:disabled {
  background: #f5f5f5;
  color: #999;
  cursor: not-allowed;
}

.debounced-input::placeholder {
  color: #bbb;
}
</style>
