<script lang="ts">
  import { onMount } from 'svelte'
  import AuthPage from './AuthPage.svelte'
  import LoggedInStub from './LoggedInStub.svelte'
  import BrandLogo from './lib/BrandLogo.svelte'
  import { clearTokens, hasStoredTokens, loadSession, logout } from './lib/api'
  import type { SessionUser } from './lib/api'

  type Mode = 'login' | 'register'

  let user = $state<SessionUser | null>(null)
  let mode = $state<Mode>('login')
  let checking = $state(true)
  let loggingOut = $state(false)

  function titleForMode(next: Mode): string {
    return next === 'register' ? 'Create account — Brainiac' : 'Sign in — Brainiac'
  }

  function routeMode(): Mode {
    return window.location.pathname.replace(/\/+$/, '') === '/register' ? 'register' : 'login'
  }

  function setPath(path: string, replace = false) {
    if (window.location.pathname === path) {
      return
    }
    if (replace) {
      window.history.replaceState({}, '', path)
    } else {
      window.history.pushState({}, '', path)
    }
  }

  function navigate(next: Mode) {
    mode = next
    setPath(next === 'register' ? '/register' : '/login')
    document.title = titleForMode(next)
  }

  function handleAuthenticated(nextUser: SessionUser) {
    user = nextUser
    setPath('/', true)
    document.title = 'Brainiac'
  }

  async function initAuth() {
    if (!hasStoredTokens()) {
      mode = routeMode()
      if (window.location.pathname !== '/login' && window.location.pathname !== '/register') {
        setPath(mode === 'register' ? '/register' : '/login', true)
      }
      document.title = titleForMode(mode)
      checking = false
      return
    }

    try {
      user = await loadSession()
      setPath('/', true)
      document.title = 'Brainiac'
    } catch {
      clearTokens()
      user = null
      mode = routeMode()
      setPath(mode === 'register' ? '/register' : '/login', true)
      document.title = titleForMode(mode)
    } finally {
      checking = false
    }
  }

  async function handleLogout() {
    if (loggingOut) {
      return
    }
    loggingOut = true
    try {
      await logout()
    } catch {
      // Local credentials are cleared even when the server session cannot be revoked.
    } finally {
      clearTokens()
      user = null
      loggingOut = false
      mode = 'login'
      setPath('/login', true)
      document.title = titleForMode('login')
    }
  }

  function handlePopState() {
    if (user) {
      setPath('/', true)
      return
    }
    mode = routeMode()
    document.title = titleForMode(mode)
  }

  onMount(() => {
    window.addEventListener('popstate', handlePopState)
    void initAuth()
    return () => window.removeEventListener('popstate', handlePopState)
  })
</script>

{#if checking}
  <div class="auth-loading">
    <BrandLogo />
  </div>
{:else if user}
  <LoggedInStub {user} onLogout={handleLogout} busy={loggingOut} />
{:else}
  <AuthPage {mode} onNavigate={navigate} onAuthenticated={handleAuthenticated} />
{/if}
