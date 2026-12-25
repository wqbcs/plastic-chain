import http from '@/api/index'

// 管理员登录 - POST /api/v1/admin/login
// 响应体只回 access_token；refresh_token 由后端写进 HttpOnly Cookie（pc_rt），JS 不可见。
export async function adminLogin(
  username: string,
  password: string,
): Promise<{ admin_id: number; role: string; access_token: string }> {
  const data = await http.post('/admin/login', { username, password })
  return data as { admin_id: number; role: string; access_token: string }
}

// 刷新令牌 - POST /api/v1/auth/refresh（凭 HttpOnly Cookie；请求体保持空，后端只认 Cookie）
export async function refreshToken(
): Promise<{ access_token: string }> {
  const data = await http.post('/auth/refresh', {})
  return data as { access_token: string }
}

// 退出登录 - POST /api/v1/auth/logout
export async function logout(): Promise<void> {
  try {
    await http.post('/auth/logout', {})
  } catch (e) {
    /* 尽力而为 */
  }
  http.clearTokens()
}
