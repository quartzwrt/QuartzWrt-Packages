import { createApp } from 'vue';
import App from './App.vue';
import './styles/app.css';

/**
 * LuCI shell entry point. The shell injects the bundle and calls this with the
 * LuCI content element plus a host adapter (data/poll/t/notify). The bundle
 * never touches LuCI modules directly.
 */
export function mount(el, host) {
  return createApp(App, { host }).mount(el);
}
