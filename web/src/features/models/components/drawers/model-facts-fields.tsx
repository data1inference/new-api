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
import type { UseFormReturn } from 'react-hook-form'
import { useTranslation } from 'react-i18next'
import type { z } from 'zod'

import { SideDrawerSection } from '@/components/drawer-layout'
import { Checkbox } from '@/components/ui/checkbox'
import {
  FormControl,
  FormField,
  FormItem,
  FormLabel,
  FormMessage,
} from '@/components/ui/form'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'

import type { ModelFormValues, modelFormSchema } from '../../lib/model-form'

export function ModelFactsFields(props: {
  form: UseFormReturn<z.input<typeof modelFormSchema>, unknown, ModelFormValues>
}) {
  const { t } = useTranslation()
  const inputs = [
    { name: 'context_length', label: t('Context, tokens'), example: '1048576' },
    {
      name: 'max_output_tokens',
      label: t('Max output, tokens'),
      example: '131072',
    },
    {
      name: 'parameter_count',
      label: t('Parameters'),
      example: '2800000000000',
    },
    {
      name: 'knowledge_cutoff',
      label: t('Knowledge cutoff'),
      example: '2026-06',
    },
    { name: 'release_date', label: t('Released'), example: '2026-10-26' },
  ] as const
  const groups = [
    { name: 'input_modalities', label: t('Input') },
    { name: 'output_modalities', label: t('Output') },
  ] as const
  const modalities = [
    { value: 'text', label: t('Text') },
    { value: 'image', label: t('Images') },
    { value: 'audio', label: t('Audio') },
    { value: 'video', label: t('Video') },
    { value: 'file', label: t('Files') },
  ]

  return (
    <SideDrawerSection>
      <div>
        <h3 className='text-sm font-semibold'>{t('Model facts')}</h3>
        <p className='text-muted-foreground mt-1 text-sm'>
          {t('Shown on the model page. Leave a field empty to hide it.')}
        </p>
      </div>
      <div className='grid gap-4 sm:grid-cols-2'>
        {inputs.map((input) => (
          <FormField
            key={input.name}
            control={props.form.control}
            name={`facts.${input.name}`}
            render={({ field }) => (
              <FormItem>
                <FormLabel>{input.label}</FormLabel>
                <FormControl>
                  <Input placeholder={input.example} {...field} />
                </FormControl>
                <FormMessage />
              </FormItem>
            )}
          />
        ))}
      </div>
      {groups.map((group) => (
        <FormField
          key={group.name}
          control={props.form.control}
          name={`facts.${group.name}`}
          render={({ field }) => {
            const selected = field.value ?? []
            return (
              <fieldset className='space-y-2'>
                <legend className='text-sm font-medium'>{group.label}</legend>
                <div className='flex flex-wrap gap-4'>
                  {modalities.map((modality) => (
                    <Label key={modality.value} className='font-normal'>
                      <Checkbox
                        checked={selected.includes(modality.value)}
                        onCheckedChange={(checked) =>
                          field.onChange(
                            modalities
                              .map((item) => item.value)
                              .filter((value) =>
                                value === modality.value
                                  ? checked
                                  : selected.includes(value)
                              )
                          )
                        }
                      />
                      {modality.label}
                    </Label>
                  ))}
                </div>
              </fieldset>
            )
          }}
        />
      ))}
    </SideDrawerSection>
  )
}
