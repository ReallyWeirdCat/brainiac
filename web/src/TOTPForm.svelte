<script lang="ts">
  import { confirmTOTP, describeError } from './lib/api'
  import type { SessionUser } from './lib/api'

  let {
    tempToken,
    onAuthenticated,
    onBack,
  }: {
    tempToken: string
    onAuthenticated: (user: SessionUser) => void
    onBack?: () => void
  } = $props()

  let code = $state('')
  let error = $state('')
  let submitting = $state(false)

  async function submit(event: SubmitEvent) {
    event.preventDefault()
    if (submitting) {
      return
    }
    error = ''
    submitting = true
    try {
      const user = await confirmTOTP(tempToken, code.trim())
      onAuthenticated(user)
    } catch (err) {
      error = describeError(err)
    } finally {
      submitting = false
    }
  }
</script>

<h1>Two-factor authentication</h1>
<p class="auth-lead">Enter the 6-digit code from your authenticator app.</p>

{#if error}
  <p class="auth-error" role="alert">{error}</p>
{/if}

<form onsubmit={submit}>
  <div class="auth-field">
    <label for="totp-code">Authentication code</label>
    <input
      id="totp-code"
      name="totp-code"
      type="text"
      inputmode="numeric"
      pattern={"[0-9]{6}"}
      maxlength="6"
      autocomplete="one-time-code"
      required
      bind:value={code}
    />
  </div>
  <div class="auth-actions">
    <button class="btn" type="submit" disabled={submitting}>
      {submitting ? 'Verifying…' : 'Verify'}
    </button>
  </div>
</form>

{#if onBack}
  <p class="auth-secondary">
    <button type="button" onclick={onBack}>Use a different account</button>
  </p>
{/if}
