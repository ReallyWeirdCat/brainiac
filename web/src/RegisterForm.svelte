<script lang="ts">
  import { describeError, login, registrationBegin, registrationFinish } from './lib/api'
  import type { SessionUser } from './lib/api'
  import TOTPForm from './TOTPForm.svelte'

  type Step = 'form' | 'code' | 'totp' | 'done'
  type Mode = 'login' | 'register'

  let {
    onAuthenticated,
    onNavigate,
  }: {
    onAuthenticated: (user: SessionUser) => void
    onNavigate: (mode: Mode) => void
  } = $props()

  let step = $state<Step>('form')
  let username = $state('')
  let email = $state('')
  let password = $state('')
  let confirmPassword = $state('')
  let code = $state('')
  let error = $state('')
  let submitting = $state(false)
  let tempToken = $state<string | null>(null)

  function validateForm(): string | null {
    if (!/^[a-zA-Z0-9_]{3,18}$/.test(username.trim())) {
      return 'Username must be 3–18 characters using letters, digits, or underscores.'
    }
    if (!/^[^\s@]+@[^\s@]+\.[^\s@]+$/.test(email.trim())) {
      return 'Enter a valid email address.'
    }
    if (password.length < 8 || password.length > 72) {
      return 'Password must be 8–72 characters long.'
    }
    if (!/^[\x20-\x7E]+$/.test(password)) {
      return 'Password may contain only printable ASCII characters.'
    }
    if (
      !/[0-9]/.test(password) ||
      !/[a-z]/.test(password) ||
      !/[A-Z]/.test(password) ||
      !/[^a-zA-Z0-9]/.test(password)
    ) {
      return 'Password must include uppercase, lowercase, a digit, and a symbol.'
    }
    if (password !== confirmPassword) {
      return 'Passwords do not match.'
    }
    return null
  }

  async function submitForm(event: SubmitEvent) {
    event.preventDefault()
    if (submitting) {
      return
    }
    error = ''
    const validationError = validateForm()
    if (validationError) {
      error = validationError
      return
    }

    submitting = true
    try {
      await registrationBegin(username.trim(), email.trim(), password)
      step = 'code'
      code = ''
    } catch (err) {
      error = describeError(err)
    } finally {
      submitting = false
    }
  }

  async function submitCode(event: SubmitEvent) {
    event.preventDefault()
    if (submitting) {
      return
    }
    error = ''
    submitting = true
    try {
      await registrationFinish(username.trim(), code.trim())
    } catch (err) {
      error = describeError(err)
      submitting = false
      return
    }

    try {
      const result = await login(username.trim(), password)
      if (result.kind === 'totp') {
        tempToken = result.tempToken
        step = 'totp'
      } else {
        onAuthenticated(result.user)
      }
    } catch (err) {
      error = `Your account was created, but automatic sign-in failed: ${describeError(err)}`
      step = 'done'
    } finally {
      submitting = false
    }
  }

  function backToForm() {
    step = 'form'
    code = ''
    error = ''
  }
</script>

{#if step === 'totp' && tempToken}
  <TOTPForm
    {tempToken}
    {onAuthenticated}
    onBack={() => {
      tempToken = null
      onNavigate('login')
    }}
  />
{:else if step === 'code'}
  <h1>Check your email</h1>
  <p class="auth-lead">Enter the 6-digit code we sent to <strong>{email.trim()}</strong>.</p>

  {#if error}
    <p class="auth-error" role="alert">{error}</p>
  {/if}

  <form onsubmit={submitCode}>
    <div class="auth-field">
      <label for="register-code">Confirmation code</label>
      <input
        id="register-code"
        name="confirmation-code"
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
        {submitting ? 'Verifying…' : 'Verify email'}
      </button>
    </div>
  </form>
  <p class="auth-secondary">
    <button type="button" onclick={backToForm}>Use different details</button>
  </p>
{:else if step === 'done'}
  <h1>Account created</h1>
  <p class="auth-lead">Your account is ready. Sign in to continue.</p>

  {#if error}
    <p class="auth-error" role="alert">{error}</p>
  {/if}

  <div class="auth-actions">
    <button class="btn" type="button" onclick={() => onNavigate('login')}>Sign in</button>
  </div>
{:else}
  <h1>Create your account</h1>
  <p class="auth-lead">Join Brainiac and start learning.</p>

  {#if error}
    <p class="auth-error" role="alert">{error}</p>
  {/if}

  <form onsubmit={submitForm}>
    <div class="auth-field">
      <label for="register-username">Username</label>
      <input
        id="register-username"
        name="username"
        type="text"
        autocomplete="username"
        minlength="3"
        maxlength="18"
        required
        bind:value={username}
      />
    </div>
    <div class="auth-field">
      <label for="register-email">Email</label>
      <input
        id="register-email"
        name="email"
        type="email"
        autocomplete="email"
        required
        bind:value={email}
      />
    </div>
    <div class="auth-field">
      <label for="register-password">Password</label>
      <input
        id="register-password"
        name="password"
        type="password"
        autocomplete="new-password"
        required
        bind:value={password}
      />
      <p class="auth-hint">
        Use 8–72 printable ASCII characters with upper- and lowercase letters, a digit, and a
        symbol.
      </p>
    </div>
    <div class="auth-field">
      <label for="register-confirm-password">Confirm password</label>
      <input
        id="register-confirm-password"
        name="confirm-password"
        type="password"
        autocomplete="new-password"
        required
        bind:value={confirmPassword}
      />
    </div>
    <div class="auth-actions">
      <button class="btn" type="submit" disabled={submitting}>
        {submitting ? 'Sending code…' : 'Create account'}
      </button>
    </div>
  </form>
  <p class="auth-secondary">
    Already have an account?
    <button type="button" onclick={() => onNavigate('login')}>Sign in</button>
  </p>
{/if}
