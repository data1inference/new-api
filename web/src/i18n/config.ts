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
import i18n from 'i18next'
import LanguageDetector from 'i18next-browser-languagedetector'
import { initReactI18next } from 'react-i18next'

import {
  DEFAULT_INTERFACE_LANGUAGE,
  INTERFACE_LANGUAGE_OPTIONS,
  normalizeInterfaceLanguage,
} from './languages'
import en from './locales/en.json'
import ru from './locales/ru.json'

export const resources = { en, ru } as const

const languageDetector = new LanguageDetector()
languageDetector.addDetector({
  name: 'defaultLanguage',
  lookup: () => DEFAULT_INTERFACE_LANGUAGE,
})

i18n
  .use(languageDetector)
  .use(initReactI18next)
  .init({
    resources,
    fallbackLng: 'en',
    supportedLngs: INTERFACE_LANGUAGE_OPTIONS.map((language) => language.code),
    load: 'currentOnly',
    nsSeparator: false, // Allow literal colons in keys (e.g., URLs, labels)
    debug: import.meta.env.DEV,
    interpolation: {
      escapeValue: false, // not needed for react as it escapes by default
    },
    detection: {
      // The browser language is ignored on purpose: many visitors from Belarus
      // use an English or Belarusian browser and still expect Russian.
      order: ['localStorage', 'defaultLanguage'],
      caches: ['localStorage'],
      // Older visits may have stored a language that is no longer offered.
      convertDetectedLanguage: normalizeInterfaceLanguage,
    },
  })

export default i18n
