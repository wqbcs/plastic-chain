/**
 * organization.ts - SP-3 组织管理（管理后台）
 * 后端契约：backend/internal/handler/organization_handler.go
 */
import http from '@/api/index'

/** 组织认证信息（CO-3 生产者认证字段） */
export interface OrganizationCert {
  certified: boolean
  cert_type?: string
  cert_no?: string
  cert_issued_at?: string | null
  cert_expires_at?: string | null
  cert_logo_url?: string
  factory_tour_url?: string
}

/** 组织实体 */
export interface Organization {
  id: number
  name: string
  type: string
  status: string
  contact?: string
  phone?: string
  address?: string
  cert?: OrganizationCert
  created_at?: string
  updated_at?: string
}

/** 组织列表查询参数 */
export interface OrganizationListOpts {
  keyword?: string
  type?: string
  status?: string
  orderBy?: string
  orderDir?: string
}

/** 组织创建/更新载荷 */
export interface OrganizationPayload {
  name: string
  type: string
  contact?: string
  phone?: string
  address?: string
  cert?: OrganizationCert
}

// 组织列表（服务端分页 + 搜索/类型/状态/排序）
export async function listOrganizations(
  page = 1,
  pageSize = 20,
  opts: OrganizationListOpts = {},
): Promise<{ items: Organization[]; pagination: { page: number; page_size: number; total: number; total_pages: number } }> {
  const params: Record<string, unknown> = { page, page_size: pageSize }
  if (opts.keyword) params.keyword = opts.keyword
  if (opts.type) params.type = opts.type
  if (opts.status) params.status = opts.status
  if (opts.orderBy) params.order_by = opts.orderBy
  if (opts.orderDir) params.order_dir = opts.orderDir
  return http.get('/admin/organizations', { params })
}

// 新建组织
export async function createOrganization(payload: OrganizationPayload): Promise<Organization> {
  return http.post('/admin/organizations', payload)
}

// 编辑组织
// payload 透传后端 organization_handler.Update 接收的全部字段，含 CO-3 生产者认证字段
export async function updateOrganization(id: number, payload: OrganizationPayload): Promise<Organization> {
  return http.put(`/admin/organizations/${id}`, payload)
}

// 删除组织（软删，status -> INACTIVE）
export async function deleteOrganization(id: number): Promise<void> {
  return http.delete(`/admin/organizations/${id}`)
}
