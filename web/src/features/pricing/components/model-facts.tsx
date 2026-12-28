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
import { useTranslation } from 'react-i18next'

import { toIntlLocale } from '@/i18n/languages'

import type { Modality, PricingModel } from '../types'

const MODALITY_LABEL_KEYS: Record<Modality, string> = {
  text: 'Text',
  image: 'Images',
  audio: 'Audio',
  video: 'Video',
  file: 'Files',
}

/** "2026-10" or "2026-10-26" as a month and a year in the interface language. */
function formatMonth(value: string, locale?: string): string {
  const [year, month] = value.split('-').map(Number)
  if (!year || !month) return value
  const text = new Intl.DateTimeFormat(locale, {
    year: 'numeric',
    month: 'long',
    timeZone: 'UTC',
  })
    .format(new Date(Date.UTC(year, month - 1, 1)))
    .replace(/\s*г\.$/, '')
  return text.charAt(0).toLocaleUpperCase(locale) + text.slice(1)
}

/** What a customer should know about the model; unknown facts are left out. */
export function ModelFacts(props: { model: PricingModel }) {
  const { t, i18n } = useTranslation()
  const locale = toIntlLocale(i18n.resolvedLanguage ?? i18n.language)
  const model = props.model

  const tokens = (count?: number) =>
    count
      ? t('{{value}} tokens', {
          count,
          value: new Intl.NumberFormat(locale).format(count),
        })
      : ''
  const modalities = (items?: Modality[]) =>
    (items ?? [])
      .map((item, index) => {
        const label = t(MODALITY_LABEL_KEYS[item] ?? item)
        return index === 0 ? label : label.toLocaleLowerCase(locale)
      })
      .join(', ')

  const facts = [
    { label: t('Context'), value: tokens(model.context_length) },
    { label: t('Max output'), value: tokens(model.max_output_tokens) },
    {
      label: t('Parameters'),
      value: model.parameter_count
        ? new Intl.NumberFormat(locale, {
            notation: 'compact',
            maximumFractionDigits: 1,
          }).format(model.parameter_count)
        : '',
    },
    {
      label: t('Knowledge cutoff'),
      value: model.knowledge_cutoff
        ? formatMonth(model.knowledge_cutoff, locale)
        : '',
    },
    { label: t('Input'), value: modalities(model.input_modalities) },
    { label: t('Output'), value: modalities(model.output_modalities) },
    {
      label: t('Released'),
      value: model.release_date ? formatMonth(model.release_date, locale) : '',
    },
  ].filter((fact) => fact.value)

  if (facts.length === 0) return null

  return (
    <dl className='grid grid-cols-2 overflow-hidden rounded-lg border @2xl/details:grid-cols-3'>
      {facts.map((fact) => (
        <div
          key={fact.label}
          className='-mr-px -mb-px min-w-0 border-r border-b px-3 py-2.5'
        >
          <dt className='text-muted-foreground text-xs'>{fact.label}</dt>
          <dd className='text-foreground mt-0.5 text-sm font-semibold break-words'>
            {fact.value}
          </dd>
        </div>
      ))}
    </dl>
  )
}
