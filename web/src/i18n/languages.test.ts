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

import { normalizeInterfaceLanguage } from './languages'

describe('normalizeInterfaceLanguage', () => {
  test.each([
    ['ru', 'ru'],
    ['ru-RU', 'ru'],
    ['en', 'en'],
    ['en_US', 'en'],
    ['zhCN', 'ru'],
    ['zh-Hant-TW', 'ru'],
    ['fr', 'ru'],
    ['', 'ru'],
    [undefined, 'ru'],
  ])('%s becomes %s', (value, expected) => {
    expect(normalizeInterfaceLanguage(value)).toBe(expected)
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
    { stored: 'zhTW', browser: 'en-US', expected: 'ru' },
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
