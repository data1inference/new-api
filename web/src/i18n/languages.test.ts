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
import { afterEach, describe, expect, test, vi } from 'vitest'

import { convertDetectedLanguage } from './languages'

describe('convertDetectedLanguage', () => {
  test('maps browser BCP-47 Chinese tags onto interface codes', () => {
    expect(convertDetectedLanguage('zh-TW')).toBe('zhTW')
    expect(convertDetectedLanguage('zh-HK')).toBe('zhTW')
    expect(convertDetectedLanguage('zh-MO')).toBe('zhTW')
    expect(convertDetectedLanguage('zh-Hant-TW')).toBe('zhTW')
    expect(convertDetectedLanguage('zh')).toBe('zhCN')
    expect(convertDetectedLanguage('zh-CN')).toBe('zhCN')
    expect(convertDetectedLanguage('zh-Hans')).toBe('zhCN')
  })

  test('keeps already-normalized interface codes stable (localStorage round-trip)', () => {
    // i18next caches `zhTW`/`zhCN` (the supportedLngs codes) to localStorage,
    // and the detector runs this converter on the cached value at every page
    // load — if `zhTW` does not survive the round-trip, a user who picked
    // Traditional Chinese is flipped to Simplified on the next load and the
    // cache is overwritten, making the flip permanent.
    expect(convertDetectedLanguage('zhTW')).toBe('zhTW')
    expect(convertDetectedLanguage('zhCN')).toBe('zhCN')
  })

  test('passes non-Chinese values through unchanged', () => {
    expect(convertDetectedLanguage('en')).toBe('en')
    expect(convertDetectedLanguage('fr-FR')).toBe('fr-FR')
    expect(convertDetectedLanguage('ja')).toBe('ja')
  })
})

describe('first language of a visitor', () => {
  afterEach(() => {
    localStorage.removeItem('i18nextLng')
    vi.doUnmock('i18next')
    vi.restoreAllMocks()
    vi.resetModules()
  })

  test.each([
    { stored: null, browser: 'en-US', expected: 'ru' },
    { stored: null, browser: 'be-BY', expected: 'ru' },
    { stored: 'en', browser: 'ru-RU', expected: 'en' },
    { stored: 'zhTW', browser: 'ru-RU', expected: 'zhTW' },
  ])(
    'stored $stored with a $browser browser starts in $expected',
    async ({ stored, browser, expected }) => {
      vi.spyOn(navigator, 'languages', 'get').mockReturnValue([browser])
      if (stored) localStorage.setItem('i18nextLng', stored)
      vi.resetModules()
      // The shared instance is already initialized by the test setup.
      vi.doMock('i18next', async (importOriginal) => {
        const { default: shared } =
          await importOriginal<typeof import('i18next')>()
        return { default: shared.createInstance() }
      })
      const { default: i18n } = await import('./config')
      expect(i18n.resolvedLanguage).toBe(expected)
    }
  )
})
