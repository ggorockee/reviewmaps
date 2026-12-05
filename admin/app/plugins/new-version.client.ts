/*
 * 배포 뒤에도 열어 둔 탭이 옛 화면(옛 CSS·코드)을 계속 쓰지 않게 한다 (2026-12-06).
 *
 * Nuxt 기본 동작은 1시간마다 새 버전을 확인하고, 찾으면 "다음 화면 이동 때" 새로고침한다.
 * 로그인 화면처럼 이동 없이 머무는 탭은 옛 화면이 그대로 남는다.
 * 실제로 다크 모드 수정(#341) 뒤에도 배포 전에 열어 둔 탭에서 글자가 안 보이는 옛 화면이 계속 보였다.
 *
 * 여기서는 탭으로 돌아올 때 바로 확인하고, 새 버전이면
 * - 로그인 화면(입력한 내용이 없을 때): 바로 새로고침
 * - 그 밖의 화면: 작성 중인 내용을 잃지 않도록 "새로고침" 버튼이 있는 알림만 띄운다.
 */
const MIN_CHECK_GAP_MS = 60_000

export default defineNuxtPlugin((nuxtApp) => {
  const config = useRuntimeConfig()
  const router = useRouter()
  const latestUrl = `${config.app.baseURL.replace(/\/$/, '')}${config.app.buildAssetsDir}builds/latest.json`
  let notified = false
  let lastCheck = 0

  const reload = () => reloadNuxtApp({ force: true })

  async function check() {
    if (notified || Date.now() - lastCheck < MIN_CHECK_GAP_MS) return
    lastCheck = Date.now()
    try {
      const res = await fetch(`${latestUrl}?${Date.now()}`, { cache: 'no-store' })
      if (!res.ok) return
      const meta = await res.json() as { id?: string, timestamp?: number }
      if (meta.id && meta.id !== config.app.buildId) {
        await nuxtApp.hooks.callHook('app:manifest:update', { id: meta.id, timestamp: meta.timestamp ?? Date.now() })
      }
    } catch {
      // 네트워크 오류는 다음 확인 때 다시 본다
    }
  }

  // Nuxt 기본 확인(1시간)과 위 확인 모두 이 훅으로 들어온다
  nuxtApp.hook('app:manifest:update', () => {
    if (notified) return
    notified = true
    const typed = Array.from(document.querySelectorAll('input, textarea')).some(el => (el as HTMLInputElement).value)
    if (router.currentRoute.value.path === '/login' && !typed) {
      reload()
      return
    }
    useToast().add({
      title: '새 버전이 배포되었습니다',
      description: '새로고침하면 최신 화면을 씁니다. 작성 중인 내용이 있으면 저장한 뒤 누르세요.',
      color: 'info',
      icon: 'i-lucide-refresh-cw',
      duration: 0,
      actions: [{ label: '새로고침', color: 'primary', onClick: reload }]
    })
  })

  document.addEventListener('visibilitychange', () => {
    if (document.visibilityState === 'visible') check()
  })
  window.addEventListener('focus', check)
})
