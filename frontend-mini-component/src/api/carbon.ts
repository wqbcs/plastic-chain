/**
 * carbon.ts - 后台碳因子管理 API（CO-4）
 * 后端契约：backend/internal/handler/carbon_handler.go
 *   GET  /admin/carbon-coefficients            列表（含 source 溯源）
 *   POST /admin/carbon-coefficients            新增/更新单条
 *   PUT  /admin/carbon-coefficients/:material  更新（material 路径）
 *   POST /admin/carbon-coefficients/import     批量导入（JSON 数组）
 *   GET  /admin/carbon-coefficients/export     导出下载
 */
import http from '@/api/index'

export interface CarbonCoefficient {
  material: string
  source: string
  value: number
  unit: string
}

export async function listCarbonCoefficients(): Promise<CarbonCoefficient[]> {
  return http.get('/admin/carbon-coefficients')
}

export async function upsertCarbonCoefficient(payload: CarbonCoefficient): Promise<CarbonCoefficient> {
  return http.post('/admin/carbon-coefficients', payload)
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
  importCarbonCoefficients,
  exportCarbonCoefficients,
}
