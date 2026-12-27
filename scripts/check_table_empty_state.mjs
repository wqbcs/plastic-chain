#!/usr/bin/env node
// =============================================================================
// 塑链 · 后台表格空态门禁
// -----------------------------------------------------------------------------
// 这个门禁治的是「表格替接口说话」这一类静默故障：
//
//   旧写法：<el-table :data="rows" v-loading="loading" empty-text="暂无订单">
//           async function load() { try { ... } catch (e) { /* 拦截器已提示 */ } }
//   后果：  接口 500 之后 rows 仍是 []，表格写「暂无订单」。toast 三秒就消失，
//           之后任何时候打开这页，看到的都是一个假结论：业务上没有订单。
//
//   新写法：<el-table :data="rows" v-loading="loading">
//             <template #empty><TableEmpty :error="loadError" empty-text="暂无订单" @retry="load" /></template>
//   语义：  失败时写「没有取到数据 + 重试」，成功且确实没记录才写「暂无订单」。
//
// 本门禁三条规则（--strict 下全为硬失败）：
//   R1  views/ 下禁止出现 empty-text="..."（那是「不分失败与空」的旧口径）
//   R2  带 v-loading 的 <el-table> 所在文件必须引入并使用了 TableEmpty
//   R3  TableEmpty 的使用点必须绑定 :error（否则插槽退化成普通空态，等于没接）
//
// 用法：
//   node scripts/check_table_empty_state.mjs             正常校验
//   node scripts/check_table_empty_state.mjs --self-test 负向自检（塞假样本，必须报红）
// =============================================================================
import { readFileSync, readdirSync, mkdtempSync, writeFileSync, rmSync } from 'node:fs'
import { tmpdir } from 'node:os'
import path from 'node:path'
import { fileURLToPath } from 'node:url'

const HERE = path.dirname(fileURLToPath(import.meta.url))
const ROOT = path.resolve(HERE, '..')
const DEFAULT_VIEWS = path.join(ROOT, 'frontend-mini-component', 'src', 'views')

const RULES = [
  {
    id: 'R1',
    // 只盯 <el-table> 自己身上的 empty-text；<TableEmpty empty-text="…"> 是插槽里的正常用法，不算违规
    test: (src) => /<el-table[^>]*empty-text\s*=\s*"/.test(src),
    msg: '仍在用 empty-text="..."：请改用 <template #empty><TableEmpty …/></template>（失败与空必须分开）',
  },
  {
    id: 'R2',
    test: (src) => /<el-table[^>]*v-loading/.test(src) && !/<TableEmpty\b/.test(src),
    msg: '有带 v-loading 的 <el-table> 但没用 TableEmpty：接口失败时表格会说「没有数据」',
  },
  {
    id: 'R3',
    test: (src) => /<TableEmpty\b/.test(src) && !/<TableEmpty[^>]*:error=/.test(src),
    msg: 'TableEmpty 没绑 :error：插槽会退化成普通空态，等于没接',
  },
]

function scan(dir) {
  const findings = []
  let files = []
  try {
    files = readdirSync(dir).filter((f) => f.endsWith('.vue'))
  } catch {
    console.error(`✗ 读不到目录 ${dir}`)
    process.exit(1)
  }
  for (const f of files) {
    const src = readFileSync(path.join(dir, f), 'utf8')
    for (const rule of RULES) {
      if (rule.test(src)) findings.push({ file: f, rule: rule.id, msg: rule.msg })
    }
  }
  return { files: files.length, findings }
}

function selfTest() {
  const dir = mkdtempSync(path.join(tmpdir(), 'sl-table-empty-'))
  const ok = readFileSync(path.join(DEFAULT_VIEWS, 'OrderListView.vue'), 'utf8')
  const bad1 = ok.replace('<template #empty>', '<template #empty-x>').replace('<TableEmpty', '<span').concat('\n')
  const bad2 = `<el-table :data="rows" v-loading="loading" empty-text="暂无X">\n</el-table>\n`
  const bad3 = `<el-table :data="rows" v-loading="loading">\n<template #empty><TableEmpty empty-text="暂无X" @retry="load" /></template>\n</el-table>\n`
  writeFileSync(path.join(dir, 'Good.vue'), ok)
  writeFileSync(path.join(dir, 'BadEmptyText.vue'), bad2)
  writeFileSync(path.join(dir, 'BadNoSlot.vue'), bad1)
  writeFileSync(path.join(dir, 'BadNoError.vue'), bad3)

  const { findings } = scan(dir)
  const hit = (file, rule) => findings.some((x) => x.file === file && x.rule === rule)
  const cases = [
    ['Good.vue 不该报红', !findings.some((x) => x.file === 'Good.vue')],
    ['BadEmptyText.vue 必须命中 R1', hit('BadEmptyText.vue', 'R1')],
    ['BadNoSlot.vue 必须命中 R2', hit('BadNoSlot.vue', 'R2')],
    ['BadNoError.vue 必须命中 R3', hit('BadNoError.vue', 'R3')],
  ]
  rmSync(dir, { recursive: true, force: true })

  let fail = 0
  for (const [name, pass] of cases) {
    if (pass) console.log(`  ✓ ${name}`)
    else {
      console.error(`  ✗ ${name}`)
      fail++
    }
  }
  if (fail) {
    console.error(`\n✗ 自检失败 ${fail} 项 —— 门禁判定口径坏了，结论不可信`)
    process.exit(1)
  }
  console.log(`✓ 自检通过（${cases.length}/${cases.length}）`)
}

if (process.argv.includes('--self-test')) {
  selfTest()
} else {
  const dir = process.argv.find((a) => a.startsWith('--views='))?.slice('--views='.length) || DEFAULT_VIEWS
  const { files, findings } = scan(dir)
  if (findings.length) {
    console.error(`✗ ${findings.length} 处表格空态仍有「替接口说话」风险（共扫 ${files} 个视图）：`)
    for (const f of findings) console.error(`    [${f.rule}] ${f.file}: ${f.msg}`)
    process.exit(1)
  }
  console.log(`✓ frontend-mini-component：${files} 个视图的表格空态都已区分「失败」与「没有数据」`)
}
