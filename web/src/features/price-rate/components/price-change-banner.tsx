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
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { CalendarClock } from 'lucide-react'
import { useState } from 'react'
import { useTranslation } from 'react-i18next'

import { Dialog } from '@/components/dialog'
import { Button } from '@/components/ui/button'
import { toIntlLocale } from '@/i18n/languages'
import { useAuthStore } from '@/stores/auth-store'

import { dismissPriceChangeNotice, getPriceChangeNotice } from '../api'
import { formatMinskDate, formatPrice, formatSignedPercent } from '../format'
import { PriceChangeTable } from './price-change-table'

/** Tells a signed-in customer about announced and new prices until closed. */
export function PriceChangeBanner() {
  const { t, i18n } = useTranslation()
  const userId = useAuthStore((state) => state.auth.user?.id)
  const queryClient = useQueryClient()
  const [detailsOpen, setDetailsOpen] = useState(false)
  const queryKey = ['price-change-notice', userId]
  const { data: notice } = useQuery({
    queryKey,
    queryFn: getPriceChangeNotice,
    staleTime: 10 * 60 * 1000,
    refetchInterval: 60 * 60 * 1000,
    // A missing banner must not bother the customer with an error on each page.
    meta: { errorToast: false },
  })
  const dismiss = useMutation({
    mutationFn: dismissPriceChangeNotice,
    onSuccess: () => queryClient.setQueryData(queryKey, null),
  })
  if (!notice) return null

  const locale = toIntlLocale(i18n.resolvedLanguage || i18n.language)
  const date = formatMinskDate(notice.effective_at, locale)
  const upcoming = notice.phase === 'upcoming'
  const title = upcoming
    ? t('Prices change on {{date}}', { date })
    : t('New prices are in effect since {{date}}', { date })
  // Russian dates already end with a full stop ("2027 г.").
  const sentence = title.endsWith('.') ? title : `${title}.`
  const reason = t(
    'The National Bank rate of the US dollar has changed by {{percent}}. Your balance does not change.',
    { percent: formatSignedPercent(notice.change_percent, locale) }
  )

  return (
    <section
      aria-label={t('Price change')}
      className='bg-warning/10 border-warning/40 flex shrink-0 flex-col gap-2 border-b px-4 py-2.5 text-sm sm:flex-row sm:items-center sm:gap-4'
    >
      <div className='flex min-w-0 flex-1 items-start gap-2.5'>
        <CalendarClock
          aria-hidden='true'
          className='text-warning mt-0.5 size-4 shrink-0'
        />
        <p className='min-w-0'>
          <span className='font-medium'>{sentence}</span> {reason}
        </p>
      </div>
      <div className='flex shrink-0 gap-2'>
        <Button
          size='sm'
          variant='outline'
          onClick={() => setDetailsOpen(true)}
        >
          {t('Old and new prices')}
        </Button>
        <Button
          size='sm'
          disabled={dismiss.isPending}
          onClick={() => dismiss.mutate(notice.id)}
        >
          {t('Got it')}
        </Button>
      </div>
      <Dialog
        open={detailsOpen}
        onOpenChange={setDetailsOpen}
        title={title}
        description={t('Prices in {{currency}} per 1,000,000 tokens', {
          currency: notice.currency,
        })}
        footer={
          <Button onClick={() => setDetailsOpen(false)}>{t('Close')}</Button>
        }
      >
        <div className='flex flex-col gap-4 text-sm'>
          <PriceChangeTable models={notice.models} />
          <p className='text-muted-foreground'>
            {t(
              'Exchange rate: {{oldRate}} → {{newRate}} BYN per US dollar. All other prices of these models (cached tokens, long requests) change by the same percentage.',
              {
                oldRate: formatPrice(notice.old_rate, locale),
                newRate: formatPrice(notice.new_rate, locale),
              }
            )}
          </p>
          {upcoming ? (
            <p className='text-muted-foreground'>
              {t(
                'Requests made before this date are charged at the current prices. If you do not agree with the new prices, you may terminate the contract before they take effect.'
              )}
            </p>
          ) : null}
        </div>
      </Dialog>
    </section>
  )
}
