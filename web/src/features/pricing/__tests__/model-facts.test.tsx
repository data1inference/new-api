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
import { render, screen } from '@testing-library/react'
import i18n from 'i18next'
import { afterEach, describe, expect, it } from 'vitest'

import ru from '@/i18n/locales/ru.json'

import { ModelFacts } from '../components/model-facts'
import type { PricingModel } from '../types'

const model: PricingModel = {
  id: 1,
  model_name: 'example-model',
  quota_type: 0,
  model_ratio: 1,
  completion_ratio: 1,
  enable_groups: ['default'],
}
const initialLanguage = i18n.language

afterEach(async () => {
  await i18n.changeLanguage(initialLanguage)
})

describe('model facts', () => {
  it('shows nothing when no fact is known', () => {
    const { container } = render(<ModelFacts model={model} />)
    expect(container).toBeEmptyDOMElement()
  })

  it('shows full numbers, months and lists in Russian and hides unknown facts', async () => {
    i18n.addResourceBundle('ru', 'translation', ru.translation, true, true)
    await i18n.changeLanguage('ru')
    render(
      <ModelFacts
        model={{
          ...model,
          context_length: 1_048_576,
          max_output_tokens: 131_072,
          parameter_count: 2_800_000_000_000,
          release_date: '2026-07-16',
          input_modalities: ['text', 'image', 'video'],
          output_modalities: ['text'],
        }}
      />
    )
    const facts = screen
      .getAllByRole('term')
      .map((term) => [
        term.textContent,
        term.nextElementSibling?.textContent?.replaceAll(/\s/g, ' '),
      ])
    expect(facts).toEqual([
      ['Контекст', '1 048 576 токенов'],
      ['Макс. ответ', '131 072 токена'],
      ['Параметры', '2,8 трлн'],
      ['Ввод', 'Текст, изображения, видео'],
      ['Вывод', 'Текст'],
      ['Выпущена', 'Июль 2026'],
    ])
  })
})
