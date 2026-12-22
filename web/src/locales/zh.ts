/** Every Simplified Chinese namespace, its own chunk, loaded by `@/lib/i18n` when the language is used. */
import type { Namespace } from '@/lib/i18n-locales'

import common from './zh/common.json'
import auth from './zh/auth.json'
import library from './zh/library.json'
import player from './zh/player.json'
import settings from './zh/settings.json'
import manage from './zh/manage.json'
import admin from './zh/admin.json'
import demo from './zh/demo.json'

export default { common, auth, library, player, settings, manage, admin, demo } satisfies Record<Namespace, object>
