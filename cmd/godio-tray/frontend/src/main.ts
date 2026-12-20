import { mount } from 'svelte'
import './style.css'
import App from './App.svelte'
import { boot } from './lib/godio.svelte'

await boot()
mount(App, { target: document.getElementById('app')! })
