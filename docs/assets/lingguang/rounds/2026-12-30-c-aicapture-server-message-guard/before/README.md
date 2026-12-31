# before

本轮为源码静态守卫对齐，无页面视觉改动，未实拍截图。

- 改动前源码事实：`pages/AICapture.vue` 的 `describeRecognitionError` / `describeSubmitError` 共三处把后端信封 `data.message` 原样直返（`serverMessage || t(fallback)`），未过 CJK 守卫。
- 后端可达 400 绑定/参数文案为英文（`missing image` / `invalid weight or material` / `invalid request body` / `missing input_kg or material_type`），会在用户可见错误区/toast 上屏。
- 全站兄弟页已用 `isUserFacingMessage` 守卫，本页是离群点。
- 对照源码：见 `../reference/lingguang-review.txt`「投喂的源码事实」。
