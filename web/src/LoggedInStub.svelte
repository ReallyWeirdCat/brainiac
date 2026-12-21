<script lang="ts">
  import BrandLogo from './lib/BrandLogo.svelte'
  import type { SessionUser } from './lib/api'

  let {
    user,
    onLogout,
    busy,
  }: {
    user: SessionUser
    onLogout: () => void
    busy: boolean
  } = $props()
</script>

<div class="auth-shell">
  <header class="site-nav">
    <div class="wrap nav-row">
      <BrandLogo />
    </div>
  </header>

  <main class="wrap auth-main">
    <section class="auth-card panel stub-card">
      <h1>You're signed in</h1>
      <p class="auth-lead">Signed in as <strong>{user.username}</strong>.</p>
      <p class="auth-hint">This is a placeholder page for now.</p>
      <div class="auth-actions">
        <button class="btn" type="button" onclick={onLogout} disabled={busy}>
          {busy ? 'Signing out…' : 'Sign out'}
        </button>
      </div>
    </section>
  </main>
</div>
