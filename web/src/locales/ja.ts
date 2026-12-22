/** Every Japanese namespace, its own chunk, loaded by `@/lib/i18n` when the language is used. */
import type { Namespace } from '@/lib/i18n-locales'

import common from './ja/common.json'
import auth from './ja/auth.json'
import library from './ja/library.json'
import player from './ja/player.json'
import settings from './ja/settings.json'
import manage from './ja/manage.json'
import admin from './ja/admin.json'
import demo from './ja/demo.json'

export default { common, auth, library, player, settings, manage, admin, demo } satisfies Record<Namespace, object>
