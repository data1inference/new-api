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
import { useMutation, useQueryClient } from '@tanstack/react-query'
import { useState } from 'react'
import { useTranslation } from 'react-i18next'

import { ConfirmDialog } from '@/components/confirm-dialog'
import { Alert, AlertDescription } from '@/components/ui/alert'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { toIntlLocale } from '@/i18n/languages'

import { decidePriceChange } from '../api'
import { formatMinskDate, formatPrice } from '../format'
import type { PriceChange } from '../types'
import { PriceChangeTable } from './price-change-table'

const STATUS_LABELS: Record<PriceChange['status'], string> = {
  notifying: 'Sending notices',
  scheduled: 'Waiting for the date',
  applying: 'Changing prices',
  applied: 'Prices changed',
  cancelled: 'Cancelled',
}

/** The latest price change, with the owner's decisions about it. */
export function PriceChangeCard(props: {
  change: PriceChange
  onChanged: () => void
}) {
  const { t, i18n } = useTranslation()
  const locale = toIntlLocale(i18n.resolvedLanguage || i18n.language)
  const [decision, setDecision] = useState<'cancel' | 'approve' | null>(null)
  const { change } = props
  const queryClient = useQueryClient()
  const decide = useMutation({
    mutationFn: (value: 'cancel' | 'approve') =>
      decidePriceChange(change.id, value),
    onSettled: () => {
      setDecision(null)
      props.onChanged()
      void queryClient.invalidateQueries({ queryKey: ['price-change-notice'] })
    },
  })
  const canCancel =
    change.status === 'notifying' || change.status === 'scheduled'

  return (
    <div className='flex flex-col gap-4 rounded-lg border p-4 text-sm'>
      <div className='flex flex-wrap items-center gap-2'>
        <h4 className='font-medium'>
          {t('Price change on {{date}}', {
            date: formatMinskDate(change.effective_at, locale),
          })}
        </h4>
        <Badge variant='secondary'>{t(STATUS_LABELS[change.status])}</Badge>
      </div>
      <p className='text-muted-foreground'>
        {t('Rate: {{oldRate}} → {{newRate}} BYN', {
          oldRate: formatPrice(change.old_rate, locale),
          newRate: formatPrice(change.new_rate, locale),
        })}
        {'. '}
        {t(
          'Emails: {{sent}} sent, {{pending}} waiting, {{failed}} failed, {{noEmail}} without an address. Banner closed by {{dismissed}}.',
          {
            sent: change.notices.sent,
            pending: change.notices.pending,
            failed: change.notices.failed,
            noEmail: change.notices.no_email,
            dismissed: change.notices.dismissed,
          }
        )}
      </p>
      {change.needs_approval ? (
        <Alert variant='destructive'>
          <AlertDescription>
            {t(
              'Some customers did not get the email in time. New prices will not take effect until you approve them.'
            )}
          </AlertDescription>
        </Alert>
      ) : null}
      <PriceChangeTable models={change.models} />
      {canCancel ? (
        <div className='flex flex-wrap gap-2'>
          <Button
            type='button'
            variant='destructive'
            onClick={() => setDecision('cancel')}
          >
            {t('Cancel the price change')}
          </Button>
          {change.needs_approval ? (
            <Button
              type='button'
              variant='outline'
              onClick={() => setDecision('approve')}
            >
              {t('Approve anyway')}
            </Button>
          ) : null}
        </div>
      ) : null}
      <ConfirmDialog
        open={decision !== null}
        onOpenChange={(open) => !open && setDecision(null)}
        title={
          decision === 'approve'
            ? t('Approve new prices without all emails?')
            : t('Cancel the price change?')
        }
        desc={
          decision === 'approve'
            ? t(
                'New prices take effect on the announced date for all customers, including those who did not get the email.'
              )
            : t(
                'Current prices stay. Customers get a cancellation email, and automatic updates are turned off.'
              )
        }
        cancelBtnText={t('Back')}
        confirmText={
          decision === 'approve'
            ? t('Approve anyway')
            : t('Cancel the price change')
        }
        destructive={decision === 'cancel'}
        isLoading={decide.isPending}
        handleConfirm={() => decision && decide.mutate(decision)}
      />
    </div>
  )
}
