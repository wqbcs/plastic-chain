# before

本轮为源码静态对齐，无页面视觉改动，未实拍截图。

- 改动前源码事实：`composables/useTraceLogic.js` 的 `BADGE_LEVEL_MAP` 仅含 BRONZE/SILVER/GOLD；
  单测断言 `getBadgeLevelName('DIAMOND') === 'DIAMOND'`（缺键原样返回英文码）。
- 线上两份键表已含 DIAMOND：`pages/Trace.vue` 本地映射、`utils/badgeRules.js` `TIER_I18N_KEY`。
- 对照源码：见 `../reference/lingguang-review.txt`「投喂的源码事实」。
