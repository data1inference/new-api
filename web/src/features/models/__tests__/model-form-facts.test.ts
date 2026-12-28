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
import { describe, expect, it } from 'vitest'

import {
  modelFormSchema,
  transformFormDataToModelPayload,
  transformModelToFormDefaults,
} from '../lib/model-form'
import type { Model } from '../types'

const model: Model = {
  id: 7,
  model_name: 'example-model',
  status: 1,
  sync_official: 1,
  name_rule: 0,
  created_time: 1,
  updated_time: 1,
}

describe('model facts in the form', () => {
  it('keeps saved facts through an edit', () => {
    const facts = {
      context_length: 1_048_576,
      max_output_tokens: 131_072,
      parameter_count: 2_800_000_000_000,
      knowledge_cutoff: '2026-04',
      release_date: '2026-07-16',
      input_modalities: ['text', 'image'],
      output_modalities: ['text'],
    }
    const values = modelFormSchema.parse(
      transformModelToFormDefaults({ ...model, facts })
    )
    expect(transformFormDataToModelPayload(values).facts).toEqual(facts)
  })

  it('accepts empty facts and rejects malformed ones', () => {
    const values = transformModelToFormDefaults(model)
    expect(modelFormSchema.safeParse(values).success).toBe(true)
    for (const facts of [
      { context_length: '1M' },
      { release_date: '2026-13' },
      { knowledge_cutoff: 'June 2026' },
    ]) {
      const result = modelFormSchema.safeParse({
        ...values,
        facts: { ...values.facts, ...facts },
      })
      expect(result.success).toBe(false)
    }
  })
})
