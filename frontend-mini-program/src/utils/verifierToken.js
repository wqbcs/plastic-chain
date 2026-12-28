/**
 * verifierToken.js - M 端（回收员/核验员）令牌的读取口。
 *
 * 为什么需要独立模块：C 端与 M 端是两套互不相干的登录态。
 * `api/index.ts` 只管 C 端 token（内存），对 `/m/*` 一无所知；
 * 而 `api/verifier.ts` 必须给每个 M 端请求加 Bearer。
 * 如果 api 层直接 import store，会和 `store/verifier.js -> api/verifier.ts`
 * 形成循环依赖，所以中间放一层零依赖的读取口。
 *
 * 关键设计：令牌**只从持久化缓存读**，不在模块里另存一份内存副本。
 * 模块级变量会被打包/热更新切成多份实例，各实例看到的值互不相通 ——
 * 表现为「store 里明明登录了，api 读到的却是空令牌」，请求静默变 401。
 * 缓存是全局唯一事实源，冷启动、多入口、重新加载读到的都是同一个值。
 */
import { getCache } from '@/utils/cache'

/** 与 store/verifier.js 共用的缓存键（缓存层会再加统一前缀）。 */
export const VERIFIER_SESSION_KEY = 'verifier_session'

/**
 * 当前 M 端令牌；未登录、缓存损坏或字段类型不对时返回空串。
 * 返回空串即表示「本次请求不带鉴权」，由后端 401 触发重新登录流程。
 */
export function getVerifierToken() {
  const session = getCache(VERIFIER_SESSION_KEY, null)
  const token = session && session.token
  return typeof token === 'string' ? token : ''
}
