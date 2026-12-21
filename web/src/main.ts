import { mount } from 'svelte'
import './app.css'

async function bootstrap() {
  const target = document.getElementById('app')!

  if (import.meta.env.MODE === 'pages') {
    const { default: Landing } = await import('./Landing.svelte')
    mount(Landing, { target })
    return
  }

  const { default: App } = await import('./App.svelte')
  mount(App, { target })
}

void bootstrap()
