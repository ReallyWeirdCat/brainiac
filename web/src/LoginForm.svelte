<script lang="ts">
  import { describeError, login } from './lib/api'
  import type { SessionUser } from './lib/api'
  import TOTPForm from './TOTPForm.svelte'

  let { onAuthenticated }: { onAuthenticated: (user: SessionUser) => void } = $props()

  let username = $state('')
  let password = $state('')
  let error = $state('')
  let submitting = $state(false)
  let totpToken = $state<string | null>(null)

  async function submit(event: SubmitEvent) {
    event.preventDefault()
    if (submitting) {
      return
    }
    error = ''
    submitting = true
    try {
      const result = await login(username.trim(), password)
      if (result.kind === 'totp') {
        totpToken = result.tempToken
        password = ''
      } else {
        onAuthenticated(result.user)
      }
    } catch (err) {
      error = describeError(err)
    } finally {
      submitting = false
    }
  }
</script>

{#if totpToken}
  <TOTPForm
    tempToken={totpToken}
    {onAuthenticated}
    onBack={() => {
      totpToken = null
      error = ''
    }}
  />
{:else}
  <h1>Welcome back</h1>
  <p class="auth-lead">Sign in to continue to Brainiac.</p>

  {#if error}
    <p class="auth-error" role="alert">{error}</p>
  {/if}

  <form onsubmit={submit}>
    <div class="auth-field">
      <label for="login-username">Username</label>
      <input
        id="login-username"
        name="username"
        type="text"
        autocomplete="username"
        required
        bind:value={username}
      />
    </div>
    <div class="auth-field">
      <label for="login-password">Password</label>
      <input
        id="login-password"
        name="password"
        type="password"
        autocomplete="current-password"
        required
        bind:value={password}
      />
    </div>
    <div class="auth-actions">
      <button class="btn" type="submit" disabled={submitting}>
        {submitting ? 'Signing in…' : 'Sign in'}
      </button>
    </div>
  </form>
{/if}
