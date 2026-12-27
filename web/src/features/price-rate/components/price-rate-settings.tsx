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
import { zodResolver } from '@hookform/resolvers/zod'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { useForm, type Resolver } from 'react-hook-form'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'
import { z } from 'zod'

import { ErrorState } from '@/components/error-state'
import { LoadingState } from '@/components/loading-state'
import { Alert, AlertDescription, AlertTitle } from '@/components/ui/alert'
import { Button } from '@/components/ui/button'
import {
  Form,
  FormControl,
  FormDescription,
  FormField,
  FormItem,
  FormLabel,
  FormMessage,
} from '@/components/ui/form'
import { Input } from '@/components/ui/input'
import { Switch } from '@/components/ui/switch'
import {
  SettingsForm,
  SettingsSwitchContent,
  SettingsSwitchItem,
} from '@/features/system-settings/components/settings-form-layout'
import { SettingsPageFormActions } from '@/features/system-settings/components/settings-page-context'
import { SettingsSection } from '@/features/system-settings/components/settings-section'
import { toIntlLocale } from '@/i18n/languages'
import { formatTimestampToDate } from '@/lib/format'

import { checkPriceRate, getPriceRate, updatePriceRate } from '../api'
import { formatPrice, formatSignedPercent } from '../format'
import type { PriceRateOverview, PriceRateSetting } from '../types'
import { PriceChangeCard } from './price-change-card'

const PRICE_RATE_QUERY_KEY = ['price-rate']

const schema = z.object({
  enabled: z.boolean(),
  base_rate: z.coerce.number().min(0).max(1000),
  threshold_percent: z.coerce.number().min(0.5).max(10),
  notice_working_days: z.coerce.number().int().min(5).max(30),
  emails_per_hour: z.coerce.number().int().min(1).max(350),
  extra_days_off: z
    .string()
    .regex(/^\s*(\d{4}-\d{2}-\d{2}\s*(,\s*\d{4}-\d{2}-\d{2}\s*)*)?$/),
})

const NUMBER_FIELDS = [
  {
    name: 'base_rate',
    label: 'Rate in current prices, BYN per US dollar',
    description:
      'The rate your model prices are calculated with now. It is updated automatically with the prices.',
    step: '0.0001',
  },
  {
    name: 'threshold_percent',
    label: 'Rate change that updates prices, %',
    description: 'Applies to both a rise and a fall of the rate.',
    step: '0.1',
  },
  {
    name: 'notice_working_days',
    label: 'Notice period, working days',
    description:
      'Full working days between the last email and the new prices. The public offer promises at least 5.',
    step: '1',
  },
  {
    name: 'emails_per_hour',
    label: 'Notice emails per hour',
    description:
      'The mail host allows 400 emails an hour for all mailboxes together.',
    step: '1',
  },
] as const

export function PriceRateSettings() {
  const { t } = useTranslation()
  const query = useQuery({
    queryKey: PRICE_RATE_QUERY_KEY,
    queryFn: getPriceRate,
    refetchInterval: 30_000,
  })
  if (query.data) return <PriceRateForm overview={query.data} />
  if (query.isError) {
    return (
      <ErrorState
        title={t('Failed to load the exchange rate settings')}
        onRetry={() => query.refetch()}
      />
    )
  }
  return <LoadingState />
}

function PriceRateForm(props: { overview: PriceRateOverview }) {
  const { t, i18n } = useTranslation()
  const locale = toIntlLocale(i18n.resolvedLanguage || i18n.language)
  const queryClient = useQueryClient()
  const { setting, state, problems, change } = props.overview
  const form = useForm<PriceRateSetting>({
    resolver: zodResolver(schema) as unknown as Resolver<PriceRateSetting>,
    values: setting,
    resetOptions: { keepDirtyValues: true },
  })
  const refresh = () =>
    queryClient.invalidateQueries({ queryKey: PRICE_RATE_QUERY_KEY })
  const save = useMutation({
    mutationFn: updatePriceRate,
    onSuccess: (_, values) => {
      form.reset(values)
      toast.success(t('Settings saved'))
    },
    onSettled: refresh,
  })
  const check = useMutation({
    mutationFn: checkPriceRate,
    onSuccess: () => toast.success(t('The rate check has started')),
    onSettled: refresh,
  })
  const onSubmit = form.handleSubmit((values) => save.mutate(values))
  const problemTexts = [
    problems.currency &&
      t(
        'Set the display mode to a custom currency with the rate 1 in Currency & Display.'
      ),
    problems.base_rate && t('Enter the rate your current prices are built on.'),
    problems.models?.length &&
      t(
        'These models have no token price expression that can be recalculated: {{models}}',
        { models: problems.models.join(', ') }
      ),
  ].filter((text) => typeof text === 'string')
  const drift =
    state.rate > 0 && setting.base_rate > 0
      ? (state.rate / setting.base_rate - 1) * 100
      : null

  return (
    <SettingsSection title={t('Exchange Rate')}>
      {problemTexts.length > 0 ? (
        <Alert variant='destructive'>
          <AlertTitle>{t('Automatic updates cannot work yet')}</AlertTitle>
          <AlertDescription>
            <ul className='list-disc ps-4'>
              {problemTexts.map((text) => (
                <li key={text}>{text}</li>
              ))}
            </ul>
          </AlertDescription>
        </Alert>
      ) : null}

      <div className='flex flex-col gap-3 rounded-lg border p-4 sm:flex-row sm:items-center sm:justify-between'>
        <div className='flex flex-col gap-1 text-sm'>
          <span className='font-medium'>
            {state.rate > 0
              ? t('National Bank rate: {{rate}} BYN on {{date}}', {
                  rate: formatPrice(state.rate, locale),
                  date: state.rate_date,
                })
              : t('The National Bank rate has not been checked yet')}
          </span>
          {drift === null ? null : (
            <span className='text-muted-foreground'>
              {t(
                'Difference from current prices: {{percent}}. Last check: {{time}}',
                {
                  percent: formatSignedPercent(drift, locale),
                  time: formatTimestampToDate(state.checked_at),
                }
              )}
            </span>
          )}
          {state.last_error ? (
            <span className='text-destructive'>{state.last_error}</span>
          ) : null}
        </div>
        <Button
          type='button'
          variant='outline'
          disabled={!setting.enabled || check.isPending}
          onClick={() => check.mutate()}
        >
          {t('Check now')}
        </Button>
      </div>

      {change ? <PriceChangeCard change={change} onChanged={refresh} /> : null}

      <Form {...form}>
        <SettingsForm onSubmit={onSubmit} autoComplete='off'>
          <SettingsPageFormActions
            onSave={onSubmit}
            isSaving={save.isPending}
            isSaveDisabled={!form.formState.isDirty}
          />
          <FormField
            control={form.control}
            name='enabled'
            render={({ field }) => (
              <SettingsSwitchItem>
                <SettingsSwitchContent>
                  <FormLabel>
                    {t('Update prices with the exchange rate')}
                  </FormLabel>
                  <FormDescription>
                    {t(
                      'Reads the National Bank rate every day after 9:00 Minsk time, notifies customers and changes prices after the notice period.'
                    )}
                  </FormDescription>
                </SettingsSwitchContent>
                <FormControl>
                  <Switch
                    checked={field.value}
                    onCheckedChange={field.onChange}
                    disabled={save.isPending}
                  />
                </FormControl>
              </SettingsSwitchItem>
            )}
          />
          <div className='grid gap-6 sm:grid-cols-2'>
            {NUMBER_FIELDS.map((item) => (
              <FormField
                key={item.name}
                control={form.control}
                name={item.name}
                render={({ field }) => (
                  <FormItem>
                    <FormLabel>{t(item.label)}</FormLabel>
                    <FormControl>
                      <Input type='number' step={item.step} {...field} />
                    </FormControl>
                    <FormDescription>{t(item.description)}</FormDescription>
                    <FormMessage />
                  </FormItem>
                )}
              />
            ))}
          </div>
          <FormField
            control={form.control}
            name='extra_days_off'
            render={({ field }) => (
              <FormItem>
                <FormLabel>{t('Additional days off')}</FormLabel>
                <FormControl>
                  <Input placeholder='2027-05-10' {...field} />
                </FormControl>
                <FormDescription>
                  {t(
                    'Transferred days off from the yearly government resolution, separated by commas. Weekends and public holidays are already counted.'
                  )}
                </FormDescription>
                <FormMessage />
              </FormItem>
            )}
          />
        </SettingsForm>
      </Form>
    </SettingsSection>
  )
}
