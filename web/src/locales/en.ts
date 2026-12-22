/** Every English namespace, part of the main bundle as the fallback. */
import type { Namespace } from '@/lib/i18n-locales'

import common from './en/common.json'
import auth from './en/auth.json'
import library from './en/library.json'
import player from './en/player.json'
import settings from './en/settings.json'
import manage from './en/manage.json'
import admin from './en/admin.json'
import demo from './en/demo.json'

export default { common, auth, library, player, settings, manage, admin, demo } satisfies Record<Namespace, object>
