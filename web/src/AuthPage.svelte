<script lang="ts">
  import BrandLogo from './lib/BrandLogo.svelte'
  import LoginForm from './LoginForm.svelte'
  import RegisterForm from './RegisterForm.svelte'
  import type { SessionUser } from './lib/api'

  type Mode = 'login' | 'register'

  let {
    mode,
    onNavigate,
    onAuthenticated,
  }: {
    mode: Mode
    onNavigate: (mode: Mode) => void
    onAuthenticated: (user: SessionUser) => void
  } = $props()
</script>

<div class="auth-shell">
  <header class="site-nav">
    <div class="wrap nav-row">
      <a href="/" aria-label="Brainiac home">
        <BrandLogo />
      </a>
    </div>
  </header>

  <main class="wrap auth-main">
    <section class="auth-card panel">
      <div class="auth-tabs" role="tablist" aria-label="Account access">
        <button
          type="button"
          role="tab"
          class="auth-tab"
          class:active={mode === 'login'}
          aria-selected={mode === 'login'}
          onclick={() => onNavigate('login')}
        >
          Sign in
        </button>
        <button
          type="button"
          role="tab"
          class="auth-tab"
          class:active={mode === 'register'}
          aria-selected={mode === 'register'}
          onclick={() => onNavigate('register')}
        >
          Create account
        </button>
      </div>

      <div hidden={mode !== 'login'}>
        <LoginForm {onAuthenticated} />
      </div>
      <div hidden={mode !== 'register'}>
        <RegisterForm {onAuthenticated} {onNavigate} />
      </div>
    </section>
  </main>
</div>
