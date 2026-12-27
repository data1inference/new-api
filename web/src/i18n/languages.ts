/*
Copyright (C) 2023-2026 QuantumNous

This program is free software: you can redistribute it and/or modify
it under the terms of the GNU Affero General Public License as
published by the Free Software Foundation, either version 3 of the
License, or (at your option) any later version.

This program is distributed in the hope that it will be useful,
but WITHOUT ANY WARRANTY; without even the implied warranty of
MERCHANTABILITY or FITNESS FOR A PARTICULAR PURPOSE. See the
GNU Affero General Public License for more details.

You should have received a copy of the GNU Affero General Public License
along with this program. If not, see <https://www.gnu.org/licenses/>.

For commercial licensing, please contact support@quantumnous.com
*/
/**
 * Languages offered to visitors. The other files in `locales/` stay in the
 * repository so that updates from upstream merge cleanly, but are not built in.
 */
export const INTERFACE_LANGUAGE_OPTIONS = [
  { code: 'ru', label: 'Русский' },
  { code: 'en', label: 'English' },
] as const

export type InterfaceLanguageCode =
  (typeof INTERFACE_LANGUAGE_OPTIONS)[number]['code']

/** Shown until a visitor picks a language or signs in with a saved one. */
export const DEFAULT_INTERFACE_LANGUAGE: InterfaceLanguageCode = 'ru'

/**
 * Map a stored, saved or detected locale (`en-US`, `ru_RU`) onto an interface
 * language. Languages that are no longer offered become the default one.
 */
export function normalizeInterfaceLanguage(
  value?: string | null
): InterfaceLanguageCode {
  const base = value?.trim().toLowerCase().split(/[-_]/)[0]
  return (
    INTERFACE_LANGUAGE_OPTIONS.find((language) => language.code === base)
      ?.code ?? DEFAULT_INTERFACE_LANGUAGE
  )
}

/**
 * Convert an interface language code (the values i18next uses, such as `zhCN` /
 * `zhTW`) into a valid BCP-47 locale tag that the `Intl.*` APIs accept.
 *
 * `new Intl.NumberFormat('zhCN')` throws `RangeError: Invalid language tag`, so
 * any locale derived from `i18n.language` / `i18n.resolvedLanguage` MUST be run
 * through this before it reaches an `Intl` constructor. Unknown values fall back
 * to `undefined`, which makes `Intl` use the runtime default locale.
 */
export function toIntlLocale(value?: string | null): string | undefined {
  if (!value) return undefined
  switch (value) {
    case 'zhCN':
      return 'zh-CN'
    case 'zhTW':
      return 'zh-TW'
    default:
      break
  }
  try {
    return Intl.getCanonicalLocales(value)[0]
  } catch {
    return undefined
  }
}
