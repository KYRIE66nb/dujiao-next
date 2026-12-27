import { onMounted, onUnmounted } from 'vue'

/** 弹窗、下拉等浮层挂在 body 下、位于模板外壳之外，靠 body 上的 class 拿到同一套令牌。 */
export const useTemplateTokens = (className: string) => {
  onMounted(() => document.body.classList.add(className))
  onUnmounted(() => document.body.classList.remove(className))
}
