import { defineConfig } from 'wxt';
import identity from './packaged-ids.json';
const chromiumKey = identity.publicKey;
export default defineConfig({
  modules: ['@wxt-dev/module-react'],
  manifest: ({ browser }) => ({
    name: 'BrokenDownloader',
    description: 'Envía enlaces a BrokenDownloader con una acción explícita y comprueba el puente local.',
    permissions: ['nativeMessaging', 'storage', 'contextMenus', 'activeTab', 'alarms', 'scripting', 'downloads', 'webRequest'],
    host_permissions: ['http://*/*', 'https://*/*'],
    ...(browser === 'firefox' ? {
      browser_specific_settings: { gecko: { id: 'extension@brokendownloader.local', strict_min_version: '128.0', data_collection_permissions: { required: ['none'] } } },
    } : { key: chromiumKey }),
  }),
});

