import { defineConfig, minimal2023Preset, type Preset } from '@vite-pwa/assets-generator/config'

const adaptive = process.env.RAINY_ICON_SET === 'adaptive'

const anyIcons: Preset = {
  ...minimal2023Preset,
  transparent: { ...minimal2023Preset.transparent, sizes: [64, 192, 512], favicons: [[48, 'favicon.ico']], padding: 0.04 },
  maskable: { ...minimal2023Preset.maskable, sizes: [] },
  apple: { ...minimal2023Preset.apple, sizes: [] },
}

const adaptiveIcons: Preset = {
  ...minimal2023Preset,
  transparent: { ...minimal2023Preset.transparent, sizes: [], favicons: [] },
  maskable: { ...minimal2023Preset.maskable, sizes: [512], padding: 0 },
  apple: { ...minimal2023Preset.apple, sizes: [180], padding: 0 },
}

export default defineConfig({
  headLinkOptions: { preset: '2023' },
  preset: adaptive ? adaptiveIcons : anyIcons,
  images: [adaptive ? 'public/icon-source-maskable.png' : 'public/icon-source.png'],
})
