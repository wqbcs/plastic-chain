/**
 * carbon.ts - 后台碳因子管理 API（CO-4 / CO-8）
 * 后端契约：backend/internal/handler/carbon_handler.go
 *   GET  /admin/carbon-coefficients            列表（含 source 溯源；空库时内置回退行一并返回）
 *   POST /admin/carbon-coefficients            新增/更新单条（material_type 取自请求体）
 *   PUT  /admin/carbon-coefficients/:material  更新（material 取自路径，请求体其余字段覆盖）
 *   POST /admin/carbon-coefficients/import     批量导入（JSON 数组）
 *   GET  /admin/carbon-coefficients/export     导出下载
 *
 * 字段与 internal/model/models.go CarbonCoefficient 对齐；id/effective_* 等
 * 只读或可空字段标注为可选，避免把后端内部列当成前端必填。
 */
import http from '@/api/index'

export interface CarbonCoefficient {
  /** 主键；内置回退行未落库时为空/0（视图据此标「未落库」） */
  id?: number
  /** 材质编码词汇表，如 PET / HDPE / PP / LDPE */
  material_type: string
  /** 回收减排因子 kgCO₂e/kg */
  recycle_reduction_factor: number
  /** 运输排放因子 */
  transport_emission_factor: number
  /** 加工能耗因子 */
  processing_energy_factor: number
  /** 电网排放因子 */
  grid_electricity_emission: number
  /** 因子单位（展示用） */
  factor_unit?: string
  /** 是否参与公开方法学披露 */
  is_active: boolean
  /** 来源：BUILTIN / TIANGONG / IPCC / CUSTOM */
  source: string
  /** 来源可读名称（CO-5 溯源） */
  source_name?: string
  /** 标准版本，如 TIDAS v2.1 / IPCC 2006 */
  standard_version?: string
  /** 来源链接 */
  source_url?: string
  /** 核算边界，如 CRADLE_TO_GATE */
  boundary?: string
  /** 不确定性说明 */
  uncertainty_note?: string
  effective_from?: string
  effective_to?: string | null
}

/** 列表信封：GET 解包后内层 data 为 { coefficients: [...] } */
export interface CarbonCoefficientList {
  coefficients: CarbonCoefficient[]
}

export async function listCarbonCoefficients(): Promise<CarbonCoefficientList> {
  return http.get('/admin/carbon-coefficients')
}

/** POST 新增或全字段覆盖一条（material_type 取自请求体） */
export async function upsertCarbonCoefficient(
  payload: CarbonCoefficient,
): Promise<{ coefficient: CarbonCoefficient }> {
  return http.post('/admin/carbon-coefficients', payload)
}

/** PUT 按材质更新：material 走路径，请求体携带其余字段（CO-8 按材质更新入口） */
export async function updateCarbonCoefficient(
  material: string,
  payload: CarbonCoefficient,
): Promise<{ coefficient: CarbonCoefficient }> {
  return http.put(`/admin/carbon-coefficients/${encodeURIComponent(material)}`, payload)
}

export async function importCarbonCoefficients(rows: CarbonCoefficient[]): Promise<void> {
  return http.post('/admin/carbon-coefficients/import', rows)
}

export async function exportCarbonCoefficients(): Promise<Blob> {
  return http.get('/admin/carbon-coefficients/export')
}

export default {
  listCarbonCoefficients,
  upsertCarbonCoefficient,
  updateCarbonCoefficient,
  importCarbonCoefficients,
  exportCarbonCoefficients,
}
