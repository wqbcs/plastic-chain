import http from '@/api/index'

// 管理员登录 - POST /api/v1/admin/login
export async function adminLogin(
  username: string,
  password: string,
): Promise<{ admin_id: number; role: string; access_token: string; refresh_token: string }> {
  const data = await http.post('/admin/login', { username, password })
  return data as { admin_id: number; role: string; access_token: string; refresh_token: string }
}

// 刷新令牌 - POST /api/v1/auth/refresh（请求层已内置单飞处理，这里暴露备用）
export async function refreshToken(
  refresh_token: string,
): Promise<{ access_token: string; refresh_token: string }> {
  const data = await http.post('/auth/refresh', { refresh_token })
  return data as { access_token: string; refresh_token: string }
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
