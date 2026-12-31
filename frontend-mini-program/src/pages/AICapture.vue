<template>
  <div class="page-container" :class="{ 'is-receipt': submitted }">
    <van-nav-bar :title="t('ai_capture.title')" :border="false" fixed left-arrow @click-left="goBack" />

    <!-- CO-1 / UX-2：投放前先把「去哪投」说清楚。只读提示，不改下单契约（派单仍由后端按最近点决定） -->
    <div v-if="dropoff" class="dropoff-hint">
      <van-icon name="location-o" size="18" color="#1F4D33" />
      <div class="dh-body">
        <div class="dh-title" v-if="dropoff.title">{{ dropoff.title }}</div>
        <div class="dh-sub" v-if="dropoff.sub">{{ dropoff.sub }}</div>
      </div>
    </div>

    <!-- 统一错误提示：识别/预估/提交失败都在这里给可读文案，不留白屏 -->
    <div v-if="errorMessage" class="error-area" role="alert">
      <van-icon name="warning-o" color="var(--su-danger)" />
      <span class="error-text">{{ errorMessage }}</span>
    </div>

    <!-- AI 走不通时的兜底：用户自己选材质照样能投，不用白跑一趟 -->
    <div v-if="errorMessage && !result && !submitted" class="manual-fallback" @click="enterManualMode">
      <van-icon name="label-o" />
      <div class="mf-body">
        <div class="mf-title">{{ t('ai_capture.manual_pick') }}</div>
        <div class="mf-sub">{{ t('ai_capture.manual_hint') }}</div>
      </div>
      <van-icon name="arrow" class="mf-arrow" />
    </div>

    <!-- 取景入口：扫描框 + 两张操作卡 -->
    <div v-if="!imagePreview && !result" class="scan-stage">
      <div class="scan-card">
        <div class="viewfinder">
          <div class="vf-dots"></div>
          <svg class="vf-rings" viewBox="0 0 328 318" fill="none" aria-hidden="true">
            <circle cx="164" cy="170" r="118" stroke="#1F4D33" stroke-opacity=".07" stroke-width="1" />
            <circle cx="164" cy="170" r="86" stroke="#1F4D33" stroke-opacity=".09" stroke-width="1" stroke-dasharray="2 7" stroke-linecap="round" />
            <circle cx="164" cy="170" r="152" stroke="#1F4D33" stroke-opacity=".05" stroke-width="1" stroke-dasharray="1 9" stroke-linecap="round" />
          </svg>
          <div class="vf-glow"></div>

          <!-- 四角对焦框 -->
          <div class="corner tl">
            <svg viewBox="0 0 36 36" fill="none"><path d="M3 27 L3 13 Q3 3 13 3 L27 3" stroke="#1F4D33" stroke-width="2.4" stroke-linecap="round" stroke-dasharray="6.5 5.5" /></svg>
          </div>
          <div class="corner tr">
            <svg viewBox="0 0 36 36" fill="none"><path d="M3 27 L3 13 Q3 3 13 3 L27 3" stroke="#1F4D33" stroke-width="2.4" stroke-linecap="round" stroke-dasharray="6.5 5.5" /></svg>
          </div>
          <div class="corner bl">
            <svg viewBox="0 0 36 36" fill="none"><path d="M3 27 L3 13 Q3 3 13 3 L27 3" stroke="#1F4D33" stroke-width="2.4" stroke-linecap="round" stroke-dasharray="6.5 5.5" /></svg>
          </div>
          <div class="corner br">
            <svg viewBox="0 0 36 36" fill="none"><path d="M3 27 L3 13 Q3 3 13 3 L27 3" stroke="#1F4D33" stroke-width="2.4" stroke-linecap="round" stroke-dasharray="6.5 5.5" /></svg>
          </div>

          <!-- 被识别的塑料瓶示意 -->
          <div class="bottle-wrap">
            <svg viewBox="0 0 200 330" fill="none" xmlns="http://www.w3.org/2000/svg" aria-hidden="true">
              <defs>
                <linearGradient id="gBody" x1="0" y1="0" x2="1" y2="0">
                  <stop offset="0" stop-color="#FFFFFF" stop-opacity=".98" />
                  <stop offset=".08" stop-color="#F2FAF7" stop-opacity=".96" />
                  <stop offset=".24" stop-color="#D6ECE8" stop-opacity=".95" />
                  <stop offset=".46" stop-color="#EDF8F5" stop-opacity=".96" />
                  <stop offset=".68" stop-color="#C9E4DF" stop-opacity=".94" />
                  <stop offset=".86" stop-color="#A4D0CC" stop-opacity=".93" />
                  <stop offset="1" stop-color="#86BFBA" stop-opacity=".90" />
                </linearGradient>
                <linearGradient id="gShadeR" x1="0" y1="0" x2="1" y2="0">
                  <stop offset="0" stop-color="#173A26" stop-opacity="0" />
                  <stop offset=".55" stop-color="#173A26" stop-opacity=".07" />
                  <stop offset="1" stop-color="#173A26" stop-opacity=".20" />
                </linearGradient>
                <linearGradient id="gBase" x1="0" y1="0" x2="0" y2="1">
                  <stop offset="0" stop-color="#9FCFC8" stop-opacity="0" />
                  <stop offset=".55" stop-color="#8FC5BE" stop-opacity=".55" />
                  <stop offset="1" stop-color="#6FB1AA" stop-opacity=".85" />
                </linearGradient>
                <linearGradient id="gCap" x1="0" y1="0" x2="1" y2="1">
                  <stop offset="0" stop-color="#3E8560" />
                  <stop offset=".32" stop-color="#235B3D" />
                  <stop offset=".72" stop-color="#1B452D" />
                  <stop offset="1" stop-color="#123120" />
                </linearGradient>
                <linearGradient id="gNeck" x1="0" y1="0" x2="1" y2="0">
                  <stop offset="0" stop-color="#FFFFFF" />
                  <stop offset=".45" stop-color="#E3F2EE" />
                  <stop offset="1" stop-color="#A9CFC9" />
                </linearGradient>
                <linearGradient id="gLabel" x1="0" y1="0" x2="1" y2="0">
                  <stop offset="0" stop-color="#FDFBF5" />
                  <stop offset=".5" stop-color="#F5F1E6" />
                  <stop offset="1" stop-color="#E1DAC8" />
                </linearGradient>
                <radialGradient id="gShadow" cx=".5" cy=".5" r=".5">
                  <stop offset="0" stop-color="#173A26" stop-opacity=".34" />
                  <stop offset=".55" stop-color="#173A26" stop-opacity=".13" />
                  <stop offset="1" stop-color="#173A26" stop-opacity="0" />
                </radialGradient>
                <clipPath id="clipBottle">
                  <path d="M68 54 L68 67 C68 79 59 86 49 96 C39 106 34 119 34 137 L34 262 C34 277 40 288 52 294 C61 298.5 70 300 100 300 C130 300 139 298.5 148 294 C160 288 166 277 166 262 L166 137 C166 119 161 106 151 96 C141 86 132 79 132 67 L132 54 Z" />
                </clipPath>
              </defs>
              <ellipse cx="100" cy="315" rx="66" ry="10" fill="url(#gShadow)" />
              <path d="M68 54 L68 67 C68 79 59 86 49 96 C39 106 34 119 34 137 L34 262 C34 277 40 288 52 294 C61 298.5 70 300 100 300 C130 300 139 298.5 148 294 C160 288 166 277 166 262 L166 137 C166 119 161 106 151 96 C141 86 132 79 132 67 L132 54 Z"
                    fill="url(#gBody)" stroke="#173A26" stroke-opacity=".10" stroke-width="1" />
              <g clip-path="url(#clipBottle)">
                <rect x="112" y="50" width="60" height="255" fill="url(#gShadeR)" />
                <rect x="30" y="274" width="140" height="30" fill="url(#gBase)" />
                <g stroke="#173A26" stroke-opacity=".13" stroke-width="1.7" fill="none" stroke-linecap="round">
                  <path d="M36 124 Q100 134 164 124" />
                  <path d="M35 135 Q100 145 165 135" />
                  <path d="M34 246 Q100 256 166 246" />
                  <path d="M34 257 Q100 267 166 257" />
                  <path d="M35 268 Q100 278 165 268" />
                </g>
                <rect x="30" y="170" width="140" height="58" fill="url(#gLabel)" />
                <path d="M30 170 H170" stroke="#173A26" stroke-opacity=".16" stroke-width="1.3" />
                <path d="M30 228 H170" stroke="#173A26" stroke-opacity=".16" stroke-width="1.3" />
                <g transform="translate(47 190)">
                  <path d="M1 17 C1 7.5 7.5 1.5 17 1.2 C17 10.5 10.5 17 1 17 Z" fill="#1F4D33" />
                  <path d="M2.5 15.5 C6 11 10 7.5 15 4.2" stroke="#E7EFE8" stroke-width="1.2" stroke-linecap="round" opacity=".9" />
                </g>
                <text x="70" y="204" font-family="sans-serif" font-size="14" font-weight="800" letter-spacing="1.4" fill="#173A26">PET</text>
                <path d="M128 186.5 L139.5 206 L116.5 206 Z" fill="none" stroke="#1F4D33" stroke-width="1.7" stroke-linejoin="round" />
                <text x="128" y="203.2" text-anchor="middle" font-family="sans-serif" font-size="9" font-weight="700" fill="#1F4D33">1</text>
                <rect x="47" y="84" width="10" height="206" rx="5" fill="#FFFFFF" opacity=".92" />
                <rect x="63" y="106" width="3.6" height="164" rx="1.8" fill="#FFFFFF" opacity=".62" />
              </g>
              <g>
                <rect x="72" y="15" width="56" height="35" rx="7.5" fill="url(#gCap)" />
                <g stroke="#FFFFFF" stroke-opacity=".14" stroke-width="1.2">
                  <path d="M80 21 V44" /><path d="M86 21 V44" /><path d="M92 21 V44" /><path d="M98 21 V44" />
                  <path d="M104 21 V44" /><path d="M110 21 V44" /><path d="M116 21 V44" /><path d="M122 21 V44" />
                </g>
                <rect x="72" y="36.2" width="56" height="1.6" fill="#E0A33C" opacity=".62" />
              </g>
              <rect x="65" y="49" width="70" height="9" rx="4.5" fill="url(#gNeck)" stroke="#173A26" stroke-opacity=".14" stroke-width="1" />
            </svg>
          </div>

          <div class="scan-wash"></div>
          <div class="scanline"></div>

          <div class="status-pill">
            <span class="pulse"></span>
            <span>{{ t('ai_capture.capture_sub') }}</span>
          </div>

          <div class="vf-hint">
            <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.4" stroke-linecap="round" stroke-linejoin="round">
              <path d="M4 9V6a2 2 0 0 1 2-2h3M15 4h3a2 2 0 0 1 2 2v3M20 15v3a2 2 0 0 1-2 2h-3M9 20H6a2 2 0 0 1-2-2v-3" />
            </svg>
            <span>{{ t('ai_capture.scan_hint') }}</span>
          </div>
        </div>
      </div>

      <div class="actions">
        <div class="action primary" @click="handleCapture">
          <svg class="deco" viewBox="0 0 168 88" fill="none" preserveAspectRatio="none" aria-hidden="true">
            <circle cx="152" cy="86" r="58" stroke="#FFFFFF" stroke-opacity=".08" stroke-width="14" />
            <circle cx="152" cy="86" r="34" stroke="#FFFFFF" stroke-opacity=".07" stroke-width="1.5" />
            <circle cx="152" cy="86" r="52" stroke="#E0A33C" stroke-opacity=".22" stroke-width="1.2" />
          </svg>
          <!-- 图标语义要对上动作：`photograph` 是相机（拍照），`photo-o` 是图片（相册）。
               原来两个装反了 —— 扫图标比读文字快，相机图标会把用户引去点「相册图片」。 -->
          <div class="icon-block"><van-icon name="photograph" /></div>
          <div class="txt">
            <span class="t">{{ t('ai_capture.capture') }}</span>
            <!-- 副标题不再复用 `capture_sub`：那个「对准即识别」已经写在取景卡左上角的胶囊上，
                 一屏出现两次只是重复。这里换成真信息（谁在做识别）。 -->
            <span class="s">{{ t('ai_capture.capture_action_sub') }}</span>
          </div>
        </div>

        <van-uploader
          ref="uploaderRef"
          accept="image/*"
          :after-read="handleUploaderRead"
          class="action secondary uploader-action"
        >
          <div class="icon-block"><van-icon name="photo-o" /></div>
          <div class="txt">
            <span class="t">{{ t('ai_capture.album') }}</span>
          </div>
        </van-uploader>
      </div>

      <!-- 真拍照入口：H5/小程序容器支持时由原生文件选择器调起相机 -->
      <input
        ref="cameraInputRef"
        class="camera-input"
        type="file"
        accept="image/jpeg,image/png,image/webp"
        capture="environment"
        @change="onCameraChange"
      />
    </div>

    <!-- 预览区 -->
    <div v-if="imagePreview && !result" class="preview-stage">
      <div class="preview-frame">
        <van-image :src="imagePreview" fit="cover" class="preview-image" />
        <div v-if="recognizing" class="recognizing-mask">
          <!-- Vant 4 的 Loading 没有 text prop（文字走默认插槽），写 :text 会被静默忽略，
               识别中的提示语就永远不出现。 -->
          <van-loading color="#fff" vertical>{{ t('ai_capture.ai_recognizing') }}</van-loading>
        </div>
      </div>
      <div class="res-buttons">
        <div class="btn-ghost" @click="handleRetake">
          <van-icon name="replay" />{{ t('ai_capture.retake') }}
        </div>
        <div class="btn-primary" :class="{ disabled: recognizing }" @click="performRecognition">
          <span class="sheen"></span>
          {{ recognizing ? t('ai_capture.processing') : t('ai_capture.confirm_recognition') }}
        </div>
      </div>
    </div>

    <!-- 识别结果：只渲染后端真实返回的 material_type / confidence -->
    <div v-if="result && !submitted" class="result-card">
      <div class="res-head">
        <div class="res-kicker"><span class="bar"></span>{{ t('ai_capture.result_label') }}</div>
        <div class="res-state">
          <van-icon name="checked" />{{ t('ai_capture.recognized') }}
        </div>
      </div>

      <div class="res-name-row">
        <div class="res-name">{{ materialLabel(result.material_type, t) }}</div>
        <div class="res-tag"><van-icon name="label-o" />{{ t('ai_capture.recyclable_tag') }}</div>
      </div>

      <div class="metrics">
        <div class="metric">
          <div class="m-icon"><van-icon name="balance-list-o" /></div>
          <div class="m-val">{{ weightInput || '—' }}<span class="unit">kg</span></div>
          <div class="m-lab">{{ t('ai_capture.estimated_weight') }}</div>
        </div>
        <div class="metric">
          <div class="m-icon"><van-icon name="gold-coin-o" /></div>
          <div class="m-val amber">
            {{ previewData ? fmtSigned(previewData.estimated_points) : '—' }}<span class="unit">{{ t('ai_capture.unit_points') }}</span>
          </div>
          <div class="m-lab">{{ t('ai_capture.estimated_points') }}</div>
        </div>
        <div class="metric">
          <div class="m-icon"><van-icon name="shield-o" /></div>
          <div class="m-val">
            <span v-if="confidencePercent" class="num">{{ confidencePercent }}%</span>
            <span v-else class="num">—</span>
          </div>
          <div class="m-lab">{{ manualMode ? t('ai_capture.confidence_manual') : t('ai_capture.confidence') }}</div>
        </div>
      </div>

      <!-- 重量由用户如实填写：后端不返回 estimated_weight_kg，占位假数据会让订单重量失真 -->
      <div class="weight-block">
        <div class="weight-label">{{ t('ai_capture.estimated_weight') }}</div>
        <input
          v-model="weightInput"
          class="weight-input"
          type="number"
          inputmode="decimal"
          min="0"
          step="0.01"
          :placeholder="t('ai_capture.weight_placeholder')"
        />
        <div v-if="weightError" class="weight-error">{{ weightError }}</div>
        <div class="weight-hint">{{ t('ai_capture.weight_hint') }}</div>
      </div>

      <div class="btn-outline" :class="{ disabled: previewLoading }" @click="loadPreview">
        <van-icon name="chart-trending-o" />{{ t('ai_capture.estimate_points') }}
      </div>

      <!-- UX-8 预估卡片 -->
      <div v-if="previewData" class="preview-card">
        <div class="preview-card-title">{{ t('ai_capture.preview_details') }}</div>
        <div class="preview-row">
          <span class="preview-label">{{ t('ai_capture.estimated_points') }}</span>
          <span class="preview-value preview-points">{{ fmtSigned(previewData.estimated_points) }}</span>
        </div>
        <div class="preview-row">
          <span class="preview-label">{{ t('ai_capture.estimated_carbon') }}</span>
          <span class="preview-value preview-carbon">{{ toFixed(previewData.estimated_carbon_kg, 2) }} kg CO₂</span>
        </div>
        <div class="preview-row">
          <span class="preview-label">{{ t('ai_capture.formula') }}</span>
          <span class="preview-formula">{{ fmtKg(previewData.estimated_weight_kg) }}kg × {{ toFixed(previewData.factor_value, 2) }} {{ previewData.factor_unit }} = {{ toFixed(previewData.estimated_carbon_kg, 2) }}kg CO₂e</span>
        </div>
        <div v-if="previewData.factor_version" class="preview-row">
          <span class="preview-label">{{ t('ai_capture.factor_version') }}</span>
          <span class="preview-value">{{ previewData.factor_version }}</span>
        </div>
        <div v-if="previewData.formula_text" class="preview-row">
          <span class="preview-label">{{ t('ai_capture.methodology') }}</span>
          <span class="preview-formula">{{ previewData.formula_text }}</span>
        </div>
        <div v-if="previewData.review_rule" class="preview-rule">
          <van-icon name="info-o" color="var(--su-accent)" />
          <span>{{ previewData.review_rule }}</span>
        </div>
        <div v-if="previewData.possible_reject_reasons && previewData.possible_reject_reasons.length" class="preview-reject">
          <div class="reject-title">{{ t('ai_capture.possible_rejections') }}</div>
          <div v-for="(reason, idx) in previewData.possible_reject_reasons" :key="idx" class="reject-item">
            <van-icon name="close" color="var(--su-danger)" />
            <span>{{ reason }}</span>
          </div>
        </div>
        <div class="preview-disclaimer">
          <van-icon name="info-o" size="12" />
          <span>{{ t('ai_capture.disclaimer') }}</span>
        </div>
      </div>

      <div class="res-buttons">
        <div class="btn-primary" :class="{ disabled: isSubmitting }" @click="submitOrder">
          <span class="sheen"></span>
          <van-icon v-if="!isSubmitting" name="checked" />
          {{ isSubmitting ? t('ai_capture.submitting') : t('ai_capture.submit') }}
        </div>
        <div class="btn-ghost" @click="resetCapture">
          <van-icon name="replay" />{{ t('ai_capture.retake') }}
        </div>
      </div>
    </div>

    <!-- R12 FE-4 智能派单结果。这一屏是「投放凭条」：交了什么 / 码是多少 / 去哪交。
         「已指派回收点 + 待分配」这种工单系统的自相矛盾话术已删掉 ——
         说「已指派」又说「待分配」，用户第一读法是「单子出问题了」。 -->
    <div v-if="submitted" class="dispatch-success">
      <div class="dispatch-head">
        <van-icon name="location-o" />
        <!-- 派单分支的标题要回答「去哪交」，不是报状态。
             「已指派回收点」是系统状态词，点名只出现在顶部提示条，凭条本身没回答目的地。 -->
        <span>{{ assignedPointId ? t('ai_capture.dispatch_title_assigned', { name: assignedPointLabel }) : t('ai_capture.receipt_title_pending') }}</span>
      </div>

      <!-- 收据的本体：交的是什么、多少、什么时候。缺了这一行，碳数字就没有落点。 -->
      <div v-if="receiptSummary" class="receipt-line">{{ receiptSummary }}</div>

      <!-- 核验码是这屏唯一要被「出示」的东西，就该是主视觉：大号 + 点一下复制。 -->
      <div
        v-if="resultOrder && resultOrder.verification_code"
        class="code-block"
        role="button"
        tabindex="0"
        @click="copyVerifyCode"
        @keyup.enter="copyVerifyCode"
      >
        <span class="code-label">{{ t('ai_capture.code_label') }}</span>
        <span class="code-value">{{ resultOrder.verification_code }}</span>
        <span class="code-copy">{{ t('ai_capture.code_copy') }}</span>
      </div>

      <!-- 预计减碳跟在这屏：数字只有一个出处（后端 instant_feedback），前端不自己乘系数。
           「预计」两个字必须留着 —— 官方口径是简化因子法，不是完整 LCA。 -->
      <div v-if="expectedCarbonKg" class="dispatch-cell">
        <span class="cell-label">{{ t('ai_capture.expected_carbon') }}</span>
        <span class="cell-value">{{ toFixed(expectedCarbonKg, 2) }} kg CO₂</span>
      </div>
      <div v-if="expectedCarbonKg" class="dispatch-note carbon-note">
        {{ t('ai_capture.disclaimer') }}
      </div>

      <!-- 一个凭条只留一个碳数字。
           `saved_carbon_kg` 是派单链路的运输净节省（基线距离 − 实际距离）× 重量 × 因子，
           和上面这条「再生替代的减排量」是两个指标；并排摆在一屏会被读成「哪个算我的」，
           而且它没带「预计」二字，核验前说成完成时。任务侧数据不在这屏展示。 -->

      <div v-if="!assignedPointId" class="dispatch-note">{{ t('ai_capture.dispatch_note') }}</div>
      <div v-if="reassignNotice" class="dispatch-note is-warn">{{ reassignNotice }}</div>
      <!-- 派到的点位没人能核销，就必须在「已经交完货」这一刻说清楚：
           候选卡上的标记是在选择时提示，而这条是说「你现在这一单会卡在哪里」。 -->
      <div v-if="assignedPointNoVerifier" class="dispatch-note is-warn">
        {{ t('ai_capture.assigned_no_verifier') }}
      </div>

      <!-- 派单已定死、屏上又没有换点操作时，Top-3 是纯信息噪声：
           被指派的那个点还会以「候选第一名」身份再出现一次，已定的事再说一遍。
           将来真做换点，入口应该是警告条里的一个文字链，不是三张常驻展开的卡。 -->
      <template v-if="!assignedPointId">
        <div class="cand-title" v-if="candidates.length">{{ t('ai_capture.nearby_points') }}</div>
        <div v-for="c in candidates" :key="c.point_id" class="cand-card">
          <div class="cand-name">{{ c.name }}</div>
          <div class="cand-meta">
            <span>{{ formatDistanceMeters(c.distance_m) }}</span>
            <span class="cand-remain">{{ t('ai_capture.remaining') }} {{ formatRemainingKg(c.remaining_kg) }}</span>
            <!-- 下单这一刻才是用户真正要决定去哪：如果这个点位没人能核销，
                 必须现在说，而不是等他站在门口才发现积分拿不到。 -->
            <span v-if="c.verifier_ready === false" class="cand-no-verifier">{{ t('ai_capture.no_verifier') }}</span>
          </div>
        </div>
      </template>

      <!-- 下半屏那块空白不该拿流水填，该放「然后呢」：
           投完之后用户最想知道的就是码交上去还会发生什么、碳什么时候算。 -->
      <div class="next-steps">
        <div class="ns-title">{{ t('ai_capture.next_steps_title') }}</div>
        <div class="ns-line">{{ t('ai_capture.next_steps') }}</div>
      </div>
    </div>

    <!-- 两个动作进拇指区，不留在凭条里：空白夹在内容和收尾动作之间读作「呼吸」，
         跟在最后一个元素后面读作「页面没做完」。挪出去之后，卡以「接下来」结尾，
         叙事闭合、票根干净，中间那段空自成为结构而不是页尾。 -->
    <div v-if="submitted" class="success-actions">
      <!-- 下单成功后就地给出去处：此后到核验之间是「真空期」，
           没有入口的话用户只能靠余额猜自己的货走到哪一步了。 -->
      <div class="btn-ghost view-deliveries" @click="goDeliveries">
        <van-icon name="orders-o" />{{ t('ai_capture.view_deliveries') }}
      </div>

      <div class="btn-primary cand-home" @click="goHome">
        <span class="sheen"></span>{{ t('ai_capture.back_home') }}
      </div>
    </div>

    <!-- Low Confidence Warning：手动选择的结果没有置信度可言，不该被当成「模型没看懂」 -->
    <div
      v-if="result && !submitted && !manualMode && result.confidence < LOW_CONFIDENCE_THRESHOLD"
      class="warning-area"
    >
      <div class="warning-head">
        <van-icon name="warning-o" color="var(--su-accent)" />
        <div>
          <div class="warning-title">{{ t('ai_capture.low_confidence') }}</div>
          <div class="warning-sub">{{ t('ai_capture.recommend_retake') }} · {{ getConfidenceText(result.confidence) }}</div>
        </div>
      </div>
      <div class="btn-outline warning-btn" @click="enterManualMode">
        {{ t('ai_capture.switch_manual') }}
      </div>
    </div>

    <!-- 口径声明从这一页撤掉：它是入口页，用户此刻还没看到任何减碳数字。
         口径要跟着数字走 —— 结果页的 .preview-disclaimer 已经用同一个词条说过一遍，
         这里再挂一次只是在按钮和空白之间漂一行小字。 -->

    <!-- 手动选材质：只给确定材质，选完走与识别结果相同的下游。
         用 :show + @update:show 而非 v-model:show —— 组件在单测环境里未注册时
         v-model 参数会直接编译报错（plain element），显式写法两端都稳。 -->
    <van-action-sheet
      :show="showMaterialSheet"
      :actions="materialActions"
      :title="t('ai_capture.material_sheet_title')"
      :cancel-text="t('common.cancel')"
      close-on-click-action
      @update:show="showMaterialSheet = $event"
      @select="onPickMaterial"
    />
  </div>
</template>

<script setup>
import { ref, computed, onMounted } from 'vue'
import { useRouter, useRoute } from 'vue-router'
import { showLoadingToast, closeToast, showToast } from 'vant'
import api from '@/api'
import { getNearby } from '@/api/map'
import { useI18nStore } from '@/locale/i18n'
import { locateWithReason } from '@/utils/geo'
import {
  pickTopCandidates,
  pickNearestAvailable,
  formatDistanceMeters,
  formatRemainingKg,
} from '@/utils/dispatch'
import { clearanceOf, materialsLabel } from '@/utils/mapMarker'
import { toFixed, fmtKg, fmtSigned } from '@/utils/number'
import { materialLabel } from '@/utils/material'
import { isUserFacingMessage } from '@/utils/apiFailure'
import {
  manualMaterialActions,
  isManualResult,
  confidencePercentOf,
  findAssignedPoint,
  assignedPointLabelOf,
  assignedPointHasNoVerifier,
} from '@/utils/capture'

const router = useRouter()
const route = useRoute()
const { t } = useI18nStore()

/** 上传白名单与大小上限：在进入识别前拦截，避免把非图片/超大文件送进 AI。 */
const ALLOWED_IMAGE_TYPES = ['image/jpeg', 'image/png', 'image/webp']
const MAX_IMAGE_BYTES = 5 * 1024 * 1024
/** 低于该置信度提示重拍；后端不返回 needs_manual_review，由前端按真实 confidence 判定。 */
const LOW_CONFIDENCE_THRESHOLD = 0.6

const cameraInputRef = ref(null)
const uploaderRef = ref(null)
const imagePreview = ref(null)
const result = ref(null)
const recognizing = ref(false)
const isSubmitting = ref(false)
const errorMessage = ref('')
const previewData = ref(null)
const previewLoading = ref(false)
const weightInput = ref('')
const weightError = ref('')
/** 手动选材质弹层：AI 不可用或用户不认同时的兜底入口。 */
const showMaterialSheet = ref(false)

// R12 FE-4：提交结果态的派单展示状态
const candidates = ref([])
const assignedPointId = ref(0)
const submitted = ref(false)
const resultOrder = ref(null)

/**
 * CO-1 / UX-2：「去哪投」上下文。
 *
 * 从「附近回收点」页点 [去投放] 进来时，query 里带着那个点的 id 与坐标：
 *   - id 会随下单一起提交（recovery_point_id），后端复核「它此刻还收不收这单」，
 *     还收就照办 —— 否则会出现「人在 A 点门口交料、单子挂在 B 点」，
 *     A 点的核验员在队列里根本看不到这一单，料收了、码核不动；
 *   - 坐标同时作为 origin，用于后端在选中点不可用时改派最近可用点。
 * 没带 id（用户直接进 AI 识别流程）时行为与之前一致：只按 origin 派单。
 */
const presetPoint = ref(readPresetPoint(route && route.query))
const nearestPoint = ref(null)
/** 本次 nearby 的原始结果：给入口提示条按 id 回查「材质 / 清运」用。 */
const nearbyPoints = ref([])
const origin = ref(presetPoint.value ? { lat: presetPoint.value.lat, lng: presetPoint.value.lng } : null)
const reassignNotice = ref('')

/** query 坐标：0 / NaN / 空串一律视为「没有」，绝不拿 (0,0) 当真实位置。 */
function coordOf(value) {
  const n = Number(value)
  return Number.isFinite(n) && n !== 0 ? n : null
}

/** 地图页「去投放」带过来的点位；坐标不全就整体作废（半条坐标比没有更危险）。 */
function readPresetPoint(query) {
  const q = query || {}
  const lat = coordOf(q.lat)
  const lng = coordOf(q.lng)
  if (lat === null || lng === null) return null
  return {
    id: Number(q.point) || 0,
    name: typeof q.name === 'string' ? q.name : '',
    lat,
    lng,
  }
}

/** 定位 + 最近可用点：拿不到定位就只列点位（距离为 null），不编距离。 */
async function resolveOrigin() {
  if (!origin.value) {
    const located = await locateWithReason()
    if (located && located.point) {
      origin.value = { lat: located.point.lat, lng: located.point.lng }
    }
  }
  const here = origin.value
  try {
    const res = await getNearby(here ? here.lat : null, here ? here.lng : null, 5)
    nearbyPoints.value = (res && res.points) || []
    nearestPoint.value = pickNearestAvailable(nearbyPoints.value)
  } catch (e) {
    // 点位列表取不到不该挡住拍照识别：入口提示直接不显示。
    nearbyPoints.value = []
    nearestPoint.value = null
  }
}

onMounted(resolveOrigin)

/**
 * 入口提示条里的「点位补充事实」：收什么材质、几天没清运。
 *
 * 地图页带过来的 query 里只有 id/名字/坐标，凑不出这两项；所以拿 nearby
 * 结果按 id 回查一次。查不到就什么都不显示——不为了填满一行去编。
 */
function detailOf(point) {
  if (!point) return ''
  return [materialsLabel(point) ? t('mapNearby.accepts', { value: materialsLabel(point) }) : '', clearanceText(point)]
    .filter(Boolean)
    .join(' · ')
}

function clearanceText(p) {
  const info = clearanceOf(p)
  if (!info) return ''
  if (info.days === 0) return t('mapNearby.cleared_today')
  return info.stale
    ? t('mapNearby.cleared_stale', { value: info.days })
    : t('mapNearby.cleared_ago', { value: info.days })
}

/** 入口提示条文案：优先「你带来的那个点」，否则「你附近最近的那个点」。 */
const dropoff = computed(() => {
  // 派单分支最先判：点位已经写进凭条标题（「去X投放」），这条提示再点名就是重复。
  // 它该退化成纯后勤信息——距离、收什么料、几天没清运，不再带「离你最近：」的推荐语气。
  // 关键：描述的对象必须是被指派的那个点，不能拿「最近点」冒充；
  // 查不到它的物流字段就整条不显示，也不编。
  if (submitted.value && assignedPointId.value) {
    const id = Number(assignedPointId.value)
    const ap = nearbyPoints.value.find((x) => Number(x && x.id) === id)
    // 从地图「去投放」进来时，用户自己选的那个点就是名字来源
    const presetHit = presetPoint.value && Number(presetPoint.value.id) === id ? presetPoint.value : null
    const sub = [distOf(ap), detailOf(ap || (presetHit ? matchPreset() : null))]
      .filter(Boolean)
      .join(' · ')
    return sub ? { title: '', sub } : null
  }
  if (presetPoint.value) {
    return {
      title: t('ai_capture.dropoff_preset', {
        name: presetPoint.value.name || '#' + presetPoint.value.id,
      }),
      // 带上「收什么材质 / 几天没清运」：用户已经走到这个点门口了，
      // 「它今天可能堆满了」这件事此刻说才有用。
      sub: [detailOf(matchPreset()), t('ai_capture.dropoff_preset_note')].filter(Boolean).join(' · '),
    }
  }
  const p = nearestPoint.value
  if (!p) return null
  // 提交完成后这条提示从「附近有个点」变成「去这个点」：它是未派单分支的答案，
  // 和卡里那串核验码连成一条动线（外部审美：同一组件、两种文案、按分支切换）。
  if (submitted.value && !assignedPointId.value) {
    return {
      title: t('ai_capture.dropoff_nearest_action', { name: p.name }),
      sub: [distOf(p), detailOf(p)].filter(Boolean).join(' · '),
    }
  }
  return {
    title: t('ai_capture.dropoff_nearest', { name: p.name }),
    // 第二行只留「东西交到哪」的证据：距离、收什么料、多久清运。
    // 「提交后按定位派单」说的是提交之后的事，提交成功页的派单卡已经在讲，
    // 摆在拍照前只是把这行撑长、读不完（外部审美两轮都点到这条）。
    sub: [distOf(p), detailOf(p)].filter(Boolean).join(' · '),
  }
})

// 函数声明（会提升）：dropoff 是 computed，首次求值可能早于 const 初始化那一行。
function distOf(p) {
  return p && typeof p.distance_m === 'number' ? formatDistanceMeters(p.distance_m) : ''
}

/** 按 id 把地图带来的预设点对回 nearby 结果，用于取材质/清运这类入口 query 里没有的字段。 */
function matchPreset() {
  const id = presetPoint.value && presetPoint.value.id
  if (!id) return null
  return nearbyPoints.value.find((p) => Number(p && p.id) === Number(id)) || null
}

/**
 * 置信度只对真实识别结果有意义。手动选材质时没有置信度，显示「—」而不是 0%：
 * 0% 的语义是「AI 认为这不像塑料」，和「AI 没参与」完全是两件事。
 */
const confidencePercent = computed(() => confidencePercentOf(result.value && result.value.confidence))

/** 当前结果来自手动选择（无置信度）。 */
const manualMode = computed(() => isManualResult(result.value))

/** 手动选材质的候选（PET 塑料瓶 / HDPE 塑料桶 …），文案走 feed.material 词条。 */
const materialActions = computed(() => manualMaterialActions(t))

/** 派单结果里那个点位本身（先按 id 去候选快照里找；找不到就是没有名细）。 */
const assignedPoint = computed(() => findAssignedPoint(candidates.value, assignedPointId.value))

/** 成功页「已指派回收点」的取值：名字优先，退化成「点位 #N」，绝不印裸 #1。
 *  用户是从地图「去投放」进来的话，点名的权威来源是他选的那个点（presetPoint），
 *  此时候选快照可能压根没回（没定位就没有 candidates），不能因此把名字弄丢。 */
const assignedPointLabel = computed(() => {
  const id = Number(assignedPointId.value) || 0
  const preset = presetPoint.value
  if (id && preset && Number(preset.id) === id && preset.name) return preset.name
  return assignedPointLabelOf(candidates.value, id, t)
})

/**
 * 收据本体：交了什么、多少、什么时候。
 * 数据现成——提交流程里 previewData 已经带着材质与重量（后端 preview 算出来的），
 * 「刚刚投递」不需要时间戳，因为这行只在刚提交完成这一刻出现。
 */
const receiptSummary = computed(() => {
  const d = previewData.value
  const material = result.value && result.value.material_type
  if (!material) return ''
  const weight = d && typeof d.estimated_weight_kg === 'number' ? d.estimated_weight_kg : null
  return t('ai_capture.receipt_summary', {
    material: materialLabel(material, t, material),
    // 单位跟着数字走：只写「0.50」在收据上没有意义，必须让人一眼看出是 0.50kg。
    weight: weight === null ? '' : fmtKg(weight) + 'kg',
  })
})

/**
 * 预计减碳：只认后端 instant_feedback 的 carbon_reduction_kg。
 * 前端绝不自己拿重量乘因子 —— 口径必须只有一个出处，否则预估值会和核验值打架。
 */
const expectedCarbonKg = computed(() => {
  const fb = resultOrder.value && resultOrder.value.instant_feedback
  const kg = fb && fb.carbon_reduction_kg
  return typeof kg === 'number' && kg > 0 ? kg : 0
})

/** 复制核验码：这串数字要到现场给人看，能一键复制就不用让用户手抄六位数。 */
async function copyVerifyCode() {
  const code = resultOrder.value && resultOrder.value.verification_code
  if (!code) return
  try {
    if (navigator.clipboard && navigator.clipboard.writeText) {
      await navigator.clipboard.writeText(String(code))
    }
    showToast(t('ai_capture.code_copied'))
  } catch (e) {
    // 剪贴板被拒（非安全上下文 / 无权限）：不当成失败，码已经在屏幕上，用户仍可手抄。
    showToast(t('ai_capture.code_copy_hint'))
  }
}

/** 派到的点位当前没有可登录的核验员：这一单到店后没人能当场核销。 */
const assignedPointNoVerifier = computed(() => assignedPointHasNoVerifier(candidates.value, assignedPointId.value))

// 获取置信度文本
function getConfidenceText(confidence) {
  if (confidence < LOW_CONFIDENCE_THRESHOLD) return t('ai_capture.confidence_too_low')
  if (confidence < 0.8) return t('ai_capture.confidence_medium')
  return t('ai_capture.confidence_high')
}

/** 真实拍照：调起原生文件选择器（capture=environment 时优先相机）。 */
function handleCapture() {
  if (!cameraInputRef.value || typeof cameraInputRef.value.click !== 'function') {
    errorMessage.value = t('ai_capture.camera_unsupported')
    return
  }
  cameraInputRef.value.click()
}

function onCameraChange(event) {
  const file = event && event.target && event.target.files ? event.target.files[0] : null
  // 清空 value，允许用户再次选择同一张照片
  if (event && event.target) event.target.value = ''
  if (file) handleSelectedFile(file)
}

/** Vant Uploader after-read：file.file 是原始 File，file.content 是 data URL。 */
function handleUploaderRead(payload) {
  if (!payload) return
  const file = payload.file || payload
  const dataUrl = typeof payload.content === 'string' ? payload.content : null
  handleSelectedFile(file, dataUrl)
}

function validateImageFile(file) {
  if (!file || typeof file !== 'object' || !file.size) {
    return t('ai_capture.image_unreadable')
  }
  if (!ALLOWED_IMAGE_TYPES.includes(file.type)) {
    return t('ai_capture.image_type_unsupported')
  }
  if (file.size > MAX_IMAGE_BYTES) {
    return t('ai_capture.image_too_large')
  }
  return ''
}

function readAsDataUrl(file) {
  return new Promise((resolve, reject) => {
    const reader = new FileReader()
    reader.onload = (e) => resolve(String((e && e.target && e.target.result) || ''))
    reader.onerror = () => reject(new Error('read image failed'))
    reader.readAsDataURL(file)
  })
}

async function handleSelectedFile(file, preloadedDataUrl) {
  errorMessage.value = ''
  weightError.value = ''
  result.value = null
  previewData.value = null
  submitted.value = false
  resultOrder.value = null
  candidates.value = []

  const invalid = validateImageFile(file)
  if (invalid) {
    imagePreview.value = null
    errorMessage.value = invalid
    showToast(invalid)
    return
  }

  try {
    imagePreview.value = preloadedDataUrl || (await readAsDataUrl(file))
  } catch (e) {
    imagePreview.value = null
    errorMessage.value = t('ai_capture.image_read_failed')
  }
}

/** 只取 data URL 里的 base64 段；后端 Recognize 只认裸 base64。 */
function extractBase64(dataUrl) {
  if (typeof dataUrl !== 'string') return ''
  const marker = ';base64,'
  const idx = dataUrl.indexOf(marker)
  if (idx < 0) return ''
  return dataUrl.slice(idx + marker.length)
}

function describeRecognitionError(error) {
  const status = Number((error && error.response && error.response.status) || 0)
  const serverMessage =
    error && error.response && error.response.data && typeof error.response.data.message === 'string'
      ? error.response.data.message
      : ''

  if (status === 0) return t('ai_capture.network_check_retry')
  if (status === 401 || status === 403) return t('ai_capture.session_expired')
  if (status === 400) return isUserFacingMessage(serverMessage) ? serverMessage : t('ai_capture.image_invalid')
  if (status >= 500) return t('ai_capture.ai_service_unavailable')
  return isUserFacingMessage(serverMessage) ? serverMessage : t('ai_capture.recognition_failed')
}

function describeSubmitError(error) {
  const status = Number((error && error.response && error.response.status) || 0)
  const data = error && error.response && error.response.data ? error.response.data : null
  const code = data ? Number(data.code) : 0
  const serverMessage = data && typeof data.message === 'string' ? data.message : ''

  // 4013：后端「无可用回收点」业务码（errcode.NoAvailableRecoveryPoint）。
  if (code === 4013) return t('ai_capture.no_recovery_point')
  if (status === 0) return t('ai_capture.network_retry')
  if (status === 401 || status === 403) return t('ai_capture.session_expired')
  if (status >= 500) return t('ai_capture.submit_failed_retry')
  return isUserFacingMessage(serverMessage) ? serverMessage : t('ai_capture.submit_failed')
}

function parseWeight() {
  const kg = Number(weightInput.value)
  return Number.isFinite(kg) && kg > 0 ? kg : 0
}

// 执行 AI 识别：JSON { image_base64 }，响应按 API 层解包后的真实层级读取
async function performRecognition() {
  if (!imagePreview.value || recognizing.value) return

  const base64 = extractBase64(imagePreview.value)
  if (!base64) {
    errorMessage.value = t('ai_capture.image_format_invalid')
    return
  }

  recognizing.value = true
  errorMessage.value = ''
  weightError.value = ''
  if (typeof showLoadingToast === 'function') {
    showLoadingToast({ message: t('ai_capture.ai_recognizing'), forbidClick: true })
  }

  try {
    const data = await api.recognizeImage({ image_base64: base64 })
    const materialType = data && data.material_type
    if (!materialType) throw new Error('empty recognition result')

    const confidence = Number(data.confidence)
    result.value = {
      material_type: materialType,
      confidence: Number.isFinite(confidence) ? confidence : 0,
    }
    weightInput.value = ''
    previewData.value = null

    if (result.value.confidence < LOW_CONFIDENCE_THRESHOLD) {
      showToast(t('ai_capture.low_confidence_toast'))
    }
  } catch (error) {
    errorMessage.value = describeRecognitionError(error)
    showToast(errorMessage.value)
  } finally {
    if (typeof closeToast === 'function') closeToast()
    recognizing.value = false
  }
}

// 预估接口：后端要求 input_kg + material_type，重量必须来自用户输入
async function loadPreview() {
  if (!result.value) return
  const kg = parseWeight()
  if (!kg) {
    weightError.value = t('ai_capture.weight_required')
    return
  }
  weightError.value = ''
  errorMessage.value = ''
  previewLoading.value = true
  try {
    previewData.value = await api.previewRecyclingOrder({
      input_kg: kg,
      material_type: result.value.material_type,
    })
  } catch (error) {
    errorMessage.value = describeSubmitError(error)
  } finally {
    previewLoading.value = false
  }
}

// 重新拍摄
function handleRetake() {
  imagePreview.value = null
  result.value = null
  previewData.value = null
  weightInput.value = ''
  weightError.value = ''
  errorMessage.value = ''
}

// 重置页面
function resetCapture() {
  handleRetake()
  submitted.value = false
  resultOrder.value = null
  candidates.value = []
  assignedPointId.value = 0
  reassignNotice.value = ''
}

// R12 FE-4：提交前获取定位（弱网/无权限时安全跳过，仅带真实坐标触发派单）
/**
 * 提交时的 origin：只认「已经真实拿到的位置」，绝不当场再等一次定位。
 *
 * 顺序：地图带过来的点位坐标 → 进页时定位到的坐标（微信优先，退浏览器）。
 * 两者都没有就不传 origin：后端据此不派单，前端如实显示「待分配」，
 * 而不是随便给一个坐标把订单派到用户根本不在的地方。
 */
function getSubmitOrigin() {
  return origin.value
}

// 提交订单：material_type + est_weight_kg（+ 可选 origin、用户已选点位 id）
async function submitOrder() {
  if (!result.value) return
  const kg = parseWeight()
  if (!kg) {
    weightError.value = t('ai_capture.weight_required')
    return
  }

  isSubmitting.value = true
  errorMessage.value = ''
  reassignNotice.value = ''
  try {
    const payload = {
      material_type: result.value.material_type,
      est_weight_kg: kg,
    }
    const loc = getSubmitOrigin()
    if (loc) {
      payload.origin_lat = loc.lat
      payload.origin_lng = loc.lng
    }
    // 用户在地图上已经选定的点位：带上 id，让后端优先尊重这个选择。
    // 服务端会复核它是否还收得动（停用 / 满容量 / 不收这种料时会改派）。
    const chosenPointId = presetPoint.value && presetPoint.value.id ? Number(presetPoint.value.id) : 0
    if (chosenPointId > 0) payload.recovery_point_id = chosenPointId

    const orderResponse = await api.submitRecyclingOrder(payload)

    const dispatch = (orderResponse && orderResponse.dispatch) || {}
    candidates.value = pickTopCandidates(dispatch.candidates || [], 3)
    // 没有派单（无定位）时如实显示“待分配”，不再用本地假点位兜底
    assignedPointId.value = Number(dispatch.assigned_point_id) || 0
    resultOrder.value = orderResponse
    submitted.value = true

    // 用户是带着某个点进来的，但派单可能改派（该点已满/停用）。改派必须说清楚，
    // 否则用户会在自己以为的那个点前面反复刷新验证码。
    const expected = presetPoint.value && presetPoint.value.id ? presetPoint.value.id : 0
    if (expected && assignedPointId.value && assignedPointId.value !== expected) {
      const alt = candidates.value.find((c) => Number(c.point_id) === assignedPointId.value)
      reassignNotice.value = t('ai_capture.dropoff_reassigned', {
        name: alt && alt.name ? alt.name : '#' + assignedPointId.value,
      })
    }
  } catch (error) {
    errorMessage.value = describeSubmitError(error)
    showToast(errorMessage.value)
  } finally {
    isSubmitting.value = false
  }
}

// 投递成功后去「投递记录」看这笔订单的状态与核销码
function goDeliveries() {
  router.push('/my-deliveries')
}

// 返回上一页
function goBack() {
  if (router.options.history.state && router.options.history.state.back) {
    router.back()
  } else {
    router.push('/home')
  }
}

// 返回首页并重置识别态
function goHome() {
  resetCapture()
  router.push('/home')
}

/**
 * 打开「手动选材质」弹层。
 *
 * 原来这里是 `retryWithManual()`：清空结果 + 弹一句「已开启人工模式」。
 * 但实际上并不存在人工模式 — 用户被清回拍照起点，再拍一次仍然走 AI，
 * 文案承诺了一条产品并没有的路。现在它真的开一扇门：不强求模型判断材质，
 * 用户自己选，核验员到店复核重量与材质。
 */
function enterManualMode() {
  errorMessage.value = ''
  showMaterialSheet.value = true
}

/**
 * 选定材质后走与识别结果完全相同的下游（重量 → 预估 → 提交）。
 * confidence 置 null 表示「不是 AI 给的」，页面据此显示「手动选择」，
 * 不伪造一个置信度让用户以为是模型认出来的。
 */
function onPickMaterial(action) {
  if (!action || !action.code) return
  result.value = { material_type: action.code, confidence: null }
  showMaterialSheet.value = false
  imagePreview.value = imagePreview.value || null
  weightInput.value = ''
  weightError.value = ''
  errorMessage.value = ''
  previewData.value = null
}
</script>

<style scoped>
.page-container {
  min-height: calc(100vh - 48px);
  background: var(--su-ground);
  padding: 46px 16px 24px;
}
/* 取景入口整屏铺开，两张操作卡锚到底部：这个动作该落在拇指区，
   而不是浮在半屏中间、下面留 500px 空白（看着像没排完）。
   中间那段空白因此变成取景区的自然延伸 —— 是「故意的空」，不是「没做完」。
   真机上那块位置就是摄像头预览。 */
.scan-stage {
  display: flex;
  flex-direction: column;
  min-height: calc(100vh - 48px - 46px - 24px - 72px);
  padding-bottom: 52px;
}
.scan-stage .actions { margin-top: auto; }
.camera-input { display: none; }

/* ---------- 错误提示 ---------- */
.error-area {
  display: flex;
  align-items: flex-start;
  gap: 8px;
  margin: 4px 0 12px;
  padding: 12px 14px;
  background: rgba(198, 40, 40, 0.08);
  border: 1px solid rgba(198, 40, 40, 0.22);
  border-radius: 14px;
  color: var(--su-danger);
}
.error-text { flex: 1; font-size: 13px; line-height: 1.5; }

/* AI 不可用时的兜底入口：比错误提示低一档，但要看得出是可点的下一步 */
.manual-fallback {
  display: flex;
  align-items: center;
  gap: 10px;
  margin: -6px 0 14px;
  padding: 12px 14px;
  background: var(--su-surface, #fff);
  border: 1px solid var(--su-line, #e6e2d8);
  border-radius: 14px;
  color: var(--su-primary);
}
.mf-body { flex: 1; min-width: 0; }
.mf-title { font-size: 14px; font-weight: 600; }
.mf-sub { font-size: 12px; line-height: 1.45; color: var(--su-text-3); margin-top: 2px; }
.mf-arrow { color: var(--su-text-3); }

/* ---------- 扫描卡片 ---------- */
.scan-card {
  background: linear-gradient(180deg, #FFFFFF 0%, #FDFCF9 100%);
  border-radius: var(--su-radius-card);
  padding: 12px;
  box-shadow:
    0 18px 36px -10px rgba(31, 77, 51, 0.13),
    0 4px 12px rgba(31, 77, 51, 0.05),
    0 0 0 1px rgba(230, 226, 216, 0.75);
}
.viewfinder {
  position: relative;
  height: 318px;
  border-radius: 16px;
  overflow: hidden;
  background: radial-gradient(70% 58% at 50% 46%, #F7FBF4 0%, #ECF4EA 42%, #E1EDE3 78%, #DCE9DF 100%);
}
.vf-dots {
  position: absolute;
  inset: 0;
  background-image: radial-gradient(rgba(31, 77, 51, 0.13) 1px, transparent 1.2px);
  background-size: 16px 16px;
  background-position: 4px 4px;
  -webkit-mask-image: radial-gradient(72% 64% at 50% 50%, rgba(0, 0, 0, 0.9) 0%, rgba(0, 0, 0, 0.35) 58%, rgba(0, 0, 0, 0) 86%);
  mask-image: radial-gradient(72% 64% at 50% 50%, rgba(0, 0, 0, 0.9) 0%, rgba(0, 0, 0, 0.35) 58%, rgba(0, 0, 0, 0) 86%);
}
.vf-rings { position: absolute; inset: 0; width: 100%; height: 100%; }
.vf-glow {
  position: absolute;
  left: 50%; top: 53%;
  width: 236px; height: 236px;
  transform: translate(-50%, -50%);
  background: radial-gradient(closest-side, rgba(255, 255, 255, 0.92) 0%, rgba(255, 255, 255, 0.55) 46%, rgba(255, 255, 255, 0) 100%);
  border-radius: 50%;
}
.corner { position: absolute; width: 36px; height: 36px; overflow: visible; }
.corner svg { width: 36px; height: 36px; display: block; overflow: visible; }
.corner.tl { left: 14px; top: 14px; }
.corner.tr { right: 14px; top: 14px; transform: scaleX(-1); }
.corner.bl { left: 14px; bottom: 14px; transform: scaleY(-1); }
.corner.br { right: 14px; bottom: 14px; transform: scale(-1, -1); }
.corner::after {
  content: "";
  position: absolute;
  width: 5px; height: 5px;
  border-radius: 50%;
  background: var(--su-accent);
  box-shadow: 0 0 0 3px rgba(224, 163, 60, 0.22);
}
.corner.tl::after { left: -2px; top: -2px; }
.corner.tr::after { right: -2px; top: -2px; }
.corner.bl::after { left: -2px; bottom: -2px; }
.corner.br::after { right: -2px; bottom: -2px; }

.bottle-wrap {
  position: absolute;
  left: 50%; bottom: 34px;
  width: 152px; height: 254px;
  transform: translateX(-50%) rotate(-5deg);
  transform-origin: 50% 92%;
}
.bottle-wrap svg { width: 100%; height: 100%; display: block; overflow: visible; }

.scan-wash {
  position: absolute;
  left: 0; right: 0; top: 96px; height: 106px;
  background: linear-gradient(180deg, rgba(47, 162, 104, 0) 0%, rgba(47, 162, 104, 0.05) 50%, rgba(47, 162, 104, 0.16) 100%);
  -webkit-mask-image: linear-gradient(90deg, transparent 0%, #000 14%, #000 86%, transparent 100%);
  mask-image: linear-gradient(90deg, transparent 0%, #000 14%, #000 86%, transparent 100%);
}
.scanline {
  position: absolute;
  left: 18px; right: 20px; top: 202px; height: 2px; border-radius: 2px;
  background: linear-gradient(90deg, rgba(47, 162, 104, 0) 0%, rgba(47, 162, 104, 0.55) 14%, #2FA268 52%, #7CCB9C 78%, #E0A33C 100%);
  box-shadow: 0 0 12px 2px rgba(47, 162, 104, 0.55), 0 0 26px 6px rgba(47, 162, 104, 0.22);
}
.scanline::after {
  content: "";
  position: absolute;
  right: -3px; top: -3px;
  width: 8px; height: 8px; border-radius: 50%;
  background: var(--su-accent);
  box-shadow: 0 0 0 3px rgba(224, 163, 60, 0.28), 0 0 12px rgba(224, 163, 60, 0.9);
}

.status-pill {
  position: absolute;
  left: 16px; top: 16px;
  display: flex; align-items: center; gap: 7px;
  height: 28px; padding: 0 11px 0 10px; border-radius: 999px;
  background: rgba(255, 255, 255, 0.84);
  box-shadow: 0 4px 12px rgba(31, 77, 51, 0.1), 0 0 0 1px rgba(255, 255, 255, 0.9) inset, 0 0 0 1px rgba(31, 77, 51, 0.06);
  font-size: 11.5px; font-weight: 600; color: var(--su-primary); letter-spacing: 0.3px;
}
.pulse {
  position: relative;
  width: 7px; height: 7px; border-radius: 50%;
  background: var(--su-accent);
  box-shadow: 0 0 0 3px rgba(224, 163, 60, 0.24);
}
.vf-hint {
  position: absolute;
  left: 0; right: 0; bottom: 13px;
  display: flex; align-items: center; justify-content: center; gap: 5px;
  font-size: 11px; color: #4F6E5A; letter-spacing: 0.4px; font-weight: 500;
}
.vf-hint svg { width: 12px; height: 12px; display: block; opacity: 0.85; }

/* ---------- 两张操作卡 ---------- */
.actions { margin-top: 14px; display: grid; grid-template-columns: 1fr 1fr; gap: 12px; }
.action {
  position: relative;
  height: 88px;
  border-radius: var(--su-radius-card);
  display: flex; align-items: center; gap: 11px;
  padding: 0 13px 0 14px;
  overflow: hidden;
}
.action .txt { display: flex; flex-direction: column; gap: 3px; min-width: 0; }
.action .t { font-size: 16px; font-weight: 700; letter-spacing: 0.6px; line-height: 1.2; white-space: nowrap; }
.action .s { font-size: 11px; letter-spacing: 0.3px; line-height: 1.2; white-space: nowrap; }
.icon-block {
  flex: 0 0 auto;
  width: 42px; height: 42px; border-radius: 13px;
  display: flex; align-items: center; justify-content: center;
  background: linear-gradient(145deg, #F2F8F1 0%, #E3EFE5 52%, #CDE2D2 100%);
  box-shadow: 0 1px 0 rgba(255, 255, 255, 0.9) inset, 0 4px 10px rgba(31, 77, 51, 0.1);
  color: var(--su-primary);
  font-size: 22px;
}
.action.primary {
  background: linear-gradient(152deg, #2A6645 0%, #1F4D33 40%, #173A26 100%);
  box-shadow: 0 14px 26px -8px rgba(23, 58, 38, 0.55), 0 4px 10px rgba(23, 58, 38, 0.18), 0 1px 0 rgba(255, 255, 255, 0.18) inset;
  color: #fff;
}
.action.primary .icon-block {
  background: linear-gradient(145deg, #F6FAF2 0%, #E4F0E1 48%, #C9E0CE 100%);
  box-shadow: 0 1px 0 rgba(255, 255, 255, 0.95) inset, 0 6px 12px rgba(9, 30, 17, 0.28);
  color: var(--su-primary);
}
.action.primary .t { color: #FFFFFF; }
.action.primary .s { color: rgba(255, 255, 255, 0.62); }
.action.primary .deco { position: absolute; inset: 0; pointer-events: none; }
.action.secondary {
  background: linear-gradient(180deg, #FFFFFF 0%, #FDFCF9 100%);
  box-shadow: 0 14px 26px -12px rgba(31, 77, 51, 0.2), 0 3px 8px rgba(31, 77, 51, 0.05), 0 0 0 1px rgba(230, 226, 216, 0.9);
  color: var(--su-text-1);
}
.action.secondary .t { color: var(--su-text-1); }
.action.secondary .s { color: var(--su-text-2); }
.uploader-action { cursor: pointer; }
.uploader-action :deep(.van-uploader__wrapper) { display: contents; }
/* Vant 的 slot 外面还套了一层 input-wrapper，只放开 wrapper 的话
   图标块和文字会落进这层非 flex 容器里纵向堆叠（副标题两行时看不出来，
   收成单行后立刻露馅）。两层都放开，子项才真正成为 .action 的 flex 子项。 */
.uploader-action :deep(.van-uploader__input-wrapper) { display: contents; }

/* ---------- 预览 ---------- */
.preview-frame {
  position: relative;
  height: 320px;
  border-radius: var(--su-radius-card);
  overflow: hidden;
  box-shadow: var(--su-shadow);
}
.preview-image { width: 100%; height: 100%; }
.recognizing-mask {
  position: absolute; inset: 0;
  display: flex; align-items: center; justify-content: center;
  background: rgba(23, 58, 38, 0.55);
  color: #fff;
}

/* ---------- 识别结果卡 ---------- */
.result-card {
  margin-top: 14px;
  background: linear-gradient(180deg, #FFFFFF 0%, #FEFDFB 100%);
  border-radius: var(--su-radius-card);
  padding: 17px 16px 16px;
  box-shadow:
    0 22px 40px -14px rgba(31, 77, 51, 0.2),
    0 6px 14px rgba(31, 77, 51, 0.05),
    0 0 0 1px rgba(230, 226, 216, 0.85);
}
.res-head { display: flex; align-items: center; justify-content: space-between; }
.res-kicker { display: flex; align-items: center; gap: 7px; font-size: 13px; font-weight: 600; color: var(--su-text-2); letter-spacing: 1.2px; }
.res-kicker .bar { width: 3px; height: 12px; border-radius: 2px; background: linear-gradient(180deg, var(--su-accent), #EFC26E); }
.res-state {
  display: flex; align-items: center; gap: 4px;
  height: 22px; padding: 0 8px 0 6px; border-radius: 999px;
  background: var(--su-primary-tint); color: var(--su-primary);
  font-size: 10.5px; font-weight: 600; letter-spacing: 0.4px;
}
.res-name-row { margin-top: 10px; display: flex; align-items: center; gap: 9px; flex-wrap: wrap; }
.res-name { font-size: 23px; font-weight: 800; letter-spacing: 0.6px; color: var(--su-text-1); line-height: 1.15; }
.res-tag {
  display: inline-flex; align-items: center; gap: 4px;
  height: 22px; padding: 0 9px 0 7px; border-radius: 999px;
  background: rgba(224, 163, 60, 0.13); color: #9A6A1B;
  font-size: 11px; font-weight: 600; letter-spacing: 0.3px;
  box-shadow: 0 0 0 1px rgba(224, 163, 60, 0.25) inset;
}

.metrics {
  margin-top: 14px;
  display: grid; grid-template-columns: 1fr 1fr 1fr;
  background: #F7F6F0;
  border-radius: 16px;
  box-shadow: 0 0 0 1px rgba(230, 226, 216, 0.8) inset;
  padding: 12px 2px 11px;
}
.metric { position: relative; display: flex; flex-direction: column; align-items: center; padding: 0 4px; }
.metric + .metric::before {
  content: "";
  position: absolute;
  left: 0; top: 12px; bottom: 6px; width: 1px;
  background: linear-gradient(180deg, rgba(230, 226, 216, 0), #E3DFD4 22%, #E3DFD4 78%, rgba(230, 226, 216, 0));
}
.m-icon {
  width: 30px; height: 30px; border-radius: 10px;
  display: flex; align-items: center; justify-content: center;
  color: var(--su-primary);
  background: linear-gradient(145deg, #F4FAF3 0%, #E4F0E6 55%, #D1E5D6 100%);
  box-shadow: 0 0 0 1px rgba(255, 255, 255, 0.9) inset, 0 4px 8px rgba(31, 77, 51, 0.1);
  font-size: 16px;
}
.m-val {
  margin-top: 8px;
  font-size: 18px; font-weight: 800; line-height: 1;
  color: var(--su-text-1); letter-spacing: -0.1px;
  display: flex; align-items: baseline; gap: 2px;
  font-variant-numeric: tabular-nums;
}
.m-val .unit { font-size: 11px; font-weight: 600; color: var(--su-text-2); margin-left: 1px; }
.m-val.amber { color: #B27A22; }
.m-lab { margin-top: 6px; font-size: 11px; color: var(--su-text-2); letter-spacing: 0.3px; font-weight: 500; }

/* ---------- 重量填写 ---------- */
.weight-block { margin: 16px 0 4px; }
.weight-label { font-size: 13px; color: var(--su-text-2); margin-bottom: 6px; }
.weight-input {
  width: 100%;
  box-sizing: border-box;
  height: 44px;
  padding: 0 14px;
  border: 1px solid var(--su-line);
  border-radius: var(--su-radius-btn);
  background: #FDFCF9;
  font-size: 15px;
  outline: none;
}
.weight-input:focus { border-color: var(--su-primary); }
.weight-error { margin-top: 6px; font-size: 12px; color: var(--su-danger); }
.weight-hint { margin-top: 6px; font-size: 12px; color: var(--su-text-3); line-height: 1.5; }

.btn-outline {
  margin-top: 12px;
  height: 44px;
  display: flex; align-items: center; justify-content: center; gap: 7px;
  border-radius: var(--su-radius-btn);
  border: 1px solid var(--su-primary-tint);
  background: var(--su-primary-tint);
  color: var(--su-primary);
  font-size: 14.5px; font-weight: 600;
  cursor: pointer;
}
.btn-outline.disabled { opacity: 0.55; pointer-events: none; }

/* ---------- 按钮组 ---------- */
.res-buttons { margin-top: 15px; display: flex; align-items: center; gap: 10px; }
.btn-primary {
  flex: 1 1 auto;
  height: 50px;
  border-radius: var(--su-radius-btn);
  display: flex; align-items: center; justify-content: center; gap: 7px;
  background: linear-gradient(155deg, #2B6847 0%, #1F4D33 42%, #173A26 100%);
  color: #fff;
  font-size: 16px; font-weight: 700; letter-spacing: 2px;
  box-shadow: 0 12px 22px -8px rgba(23, 58, 38, 0.55), 0 3px 8px rgba(23, 58, 38, 0.16), 0 1px 0 rgba(255, 255, 255, 0.2) inset;
  position: relative; overflow: hidden;
  cursor: pointer;
}
.btn-primary .sheen {
  position: absolute; left: 0; right: 0; top: 0; height: 50%;
  background: linear-gradient(180deg, rgba(255, 255, 255, 0.1), rgba(255, 255, 255, 0));
  pointer-events: none;
}
.btn-primary.disabled { opacity: 0.6; pointer-events: none; }
.btn-ghost {
  flex: 0 0 auto;
  height: 50px; padding: 0 6px 0 8px;
  display: flex; align-items: center; justify-content: center; gap: 5px;
  color: var(--su-primary);
  font-size: 14.5px; font-weight: 600; letter-spacing: 0.6px;
  white-space: nowrap;
  cursor: pointer;
}

/* ---------- 预估卡片 ---------- */
.preview-card {
  margin: 14px 0 0;
  padding: 16px;
  background: var(--su-primary-tint);
  border-radius: 16px;
  border: 1px solid var(--su-primary-tint);
}
.preview-card-title { font-size: 14px; font-weight: 600; color: var(--su-primary); margin-bottom: 12px; }
.preview-row {
  display: flex; justify-content: space-between; align-items: center;
  padding: 8px 0;
  border-bottom: 1px solid var(--su-line);
  gap: 12px;
}
.preview-row:last-of-type { border-bottom: none; }
.preview-label { font-size: 13px; color: var(--su-text-2); flex: 0 0 auto; }
.preview-value { font-size: 14px; font-weight: 600; color: var(--su-text-1); }
.preview-points { color: var(--su-primary); font-size: 18px; }
.preview-carbon { color: #2196f3; }
.preview-formula { font-size: 12px; color: var(--su-text-2); margin-top: 4px; word-break: break-all; text-align: right; }
.preview-rule {
  display: flex; align-items: center; gap: 6px;
  margin-top: 10px; padding: 8px 12px;
  background: #fff3e0; border-radius: 8px;
  font-size: 12px; color: #e65100;
}
.preview-reject { margin-top: 10px; }
.reject-title { font-size: 12px; color: var(--su-danger); font-weight: 600; margin-bottom: 6px; }
.reject-item { display: flex; align-items: center; gap: 6px; font-size: 12px; color: var(--su-text-2); padding: 4px 0; }
.preview-disclaimer {
  display: flex; align-items: center; gap: 4px;
  margin-top: 12px; padding-top: 10px;
  border-top: 1px dashed var(--su-primary-tint);
  font-size: 11px; color: var(--su-text-3);
}

/* ---------- 派单成功 ---------- */
/* 底部 72px 是给右下角无障碍球让位：球 fixed 在视口底 24、直径 56，
   这屏内容比入口页长、滚到底时球会压住「接下来」那一段。
   让位手段选容器 margin（不改全局控件本身），与入口页 `.scan-stage` 的 padding-bottom 同思路。 */
.dispatch-success {
  margin: 14px 0 0;
  background: linear-gradient(180deg, #FFFFFF 0%, #FEFDFB 100%);
  border-radius: var(--su-radius-card);
  padding: 17px 16px 16px;
  box-shadow:
    0 22px 40px -14px rgba(31, 77, 51, 0.2),
    0 6px 14px rgba(31, 77, 51, 0.05),
    0 0 0 1px rgba(230, 226, 216, 0.85);
}
.dispatch-head {
  display: flex; align-items: center; gap: 7px;
  font-size: 15px; font-weight: 700; color: var(--su-primary);
  margin-bottom: 12px;
}
.dispatch-cell {
  display: flex; justify-content: space-between; align-items: center;
  padding: 10px 2px;
  border-bottom: 1px solid var(--su-line);
}
.dispatch-cell:last-of-type { border-bottom: none; }
.cell-label { font-size: 13px; color: var(--su-text-2); }
.cell-value { font-size: 14px; font-weight: 600; color: var(--su-text-1); }

/* 收据本体：这一行是「我交了什么」的答案，也是碳数字的落点 */
.receipt-line {
  margin: -4px 0 14px;
  font-size: 13px;
  color: var(--su-text-2);
  letter-spacing: 0.2px;
}

/* 核验码 = 这屏的主角：到现场要被工作人员看，可读性就是可用性。
   六位数给到 34px 等宽字距，点一下整块都能复制。 */
.code-block {
  margin: 2px 0 14px;
  padding: 14px 16px;
  border-radius: 14px;
  background: linear-gradient(160deg, #F4FAF3 0%, #E9F3E9 100%);
  border: 1px solid rgba(31, 77, 51, 0.14);
  display: flex;
  flex-direction: column;
  gap: 6px;
  cursor: pointer;
}
.code-label { font-size: 12px; color: var(--su-text-2); letter-spacing: 0.3px; }
.code-value {
  font-size: 34px;
  font-weight: 800;
  letter-spacing: 6px;
  line-height: 1.1;
  color: var(--su-primary);
  font-variant-numeric: tabular-nums;
  font-family: ui-monospace, SFMono-Regular, Menlo, monospace;
}
.code-copy { font-size: 11.5px; color: #5F7064; }

/* 「然后呢」三步：填的是下半屏那块空白，回答的是「我的碳什么时候算」 */
.next-steps {
  margin: 16px 0 4px;
  padding: 12px 14px;
  border-radius: 12px;
  background: rgba(31, 77, 51, 0.045);
}
.ns-title { font-size: 12px; font-weight: 700; color: var(--su-primary); margin-bottom: 6px; }
.ns-line { font-size: 12px; color: var(--su-text-2); line-height: 1.6; }
.dispatch-note {
  margin: 12px 0 0;
  padding: 10px 12px;
  background: rgba(224, 163, 60, 0.1);
  border-radius: 10px;
  font-size: 12px; color: #8D6E63; line-height: 1.5;
}
/* 改派提示：比普通说明更"需要看一眼"，用左侧竖线+文字重量区分，不靠红色吓人 */
.dispatch-note.is-warn {
  background: rgba(31, 77, 51, 0.07);
  color: var(--su-primary);
  border-left: 3px solid var(--su-primary);
  font-weight: 500;
}
/* CO-1 / UX-2 入口提示条：一行点位、一行口径说明，不占首屏主视觉 */
.dropoff-hint {
  display: flex;
  align-items: flex-start;
  gap: 8px;
  margin: 12px 16px 0;
  padding: 10px 12px;
  border: 1px solid var(--su-primary-tint);
  border-radius: 12px;
  background: var(--su-primary-tint);
}
.dh-body { flex: 1; min-width: 0; }
.dh-title {
  font-size: 13px;
  font-weight: 600;
  color: var(--su-text-1);
  line-height: 1.4;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.dh-sub { margin-top: 2px; font-size: 11px; color: var(--su-text-2); line-height: 1.4; }
.cand-title { font-size: 14px; color: var(--su-primary); font-weight: 600; margin: 16px 2px 8px; }
.cand-card {
  padding: 12px;
  border: 1px solid var(--su-primary-tint);
  border-radius: 12px;
  margin: 8px 0;
  background: var(--su-primary-tint);
}
.cand-name { font-size: 15px; font-weight: 600; color: var(--su-text-1); }
.cand-meta { display: flex; justify-content: space-between; margin-top: 6px; font-size: 13px; color: var(--su-text-2); }
.cand-remain { color: var(--su-primary); }
/* 「能投料但不能当场核销」是告警级事实：做成小徽标而不是红字错误，
   因为它不影响投递本身，只影响结算时点。 */
.cand-no-verifier {
  padding: 1px 8px;
  border-radius: 999px;
  background: rgba(224, 163, 60, 0.14);
  color: var(--su-accent);
  font-size: 11px;
}
.cand-home { margin-top: 18px; }

/* 收尾动作进拇指区（锚在视口底部，不随内容浮动）。
   底部 96px 同时做两件事：避开 Home Indicator 安全区，并与右下角无障碍球
   （fixed 在视口底 24、直径 56，球顶在 80）保持不重叠——按钮落在球之上。
   渐变遮罩让滚动内容在按钮上方淡出，而不是被生硬切断。 */
.success-actions {
  position: fixed;
  left: 0; right: 0; bottom: 0;
  padding: 14px 16px calc(96px + env(safe-area-inset-bottom, 0px));
  background: linear-gradient(180deg, rgba(246, 244, 239, 0) 0%, var(--su-ground) 42%);
  z-index: 3;
}
/* 底栏是浮层，凭条态要给内容留出它占的高度，否则最后一段被盖住 */
.page-container.is-receipt { padding-bottom: 232px; }

/* ---------- 低置信警告 ---------- */
.warning-area {
  margin-top: 14px;
  padding: 16px;
  background: rgba(224, 163, 60, 0.1);
  border: 1px solid rgba(224, 163, 60, 0.3);
  border-radius: var(--su-radius-card);
}
.warning-head { display: flex; align-items: flex-start; gap: 10px; }
.warning-title { font-size: 14px; font-weight: 700; color: #8D6E63; }
.warning-sub { margin-top: 2px; font-size: 12px; color: var(--su-text-2); line-height: 1.5; }
.warning-btn { margin-top: 14px; }

/* ---------- 底部说明 ---------- */
/* 口径声明不是警示，别借用 .dispatch-note 的琥珀块：无底、更小、跟着数字后面走 */
.carbon-note {
  margin-top: 8px;
  padding: 0 2px;
  background: none;
  border-radius: 0;
  font-size: 11px;
  color: #7E8B81;
  letter-spacing: 0.3px;
  line-height: 1.5;
}
</style>
