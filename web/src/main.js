import { mount } from 'svelte'
import './app.css'
import { applyTheme, getTheme } from './lib/theme.js'
import App from './App.svelte'

applyTheme(getTheme())

export default mount(App, { target: document.getElementById('app') })
