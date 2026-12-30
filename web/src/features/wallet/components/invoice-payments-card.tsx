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
import { useQuery, useQueryClient } from '@tanstack/react-query'
import { Landmark } from 'lucide-react'
import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'

import { Dialog } from '@/components/dialog'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import { TitledCard } from '@/components/ui/titled-card'
import {
  SecureVerificationDialog,
  useSecureVerification,
} from '@/features/auth/secure-verification'
import { toIntlLocale } from '@/i18n/languages'
import { handleServerError } from '@/lib/handle-server-error'
import { AuthOperationError } from '@/lib/secure-verification'

import {
  type AdminInvoice,
  ADMIN_INVOICE_PAGE_SIZE,
  confirmInvoicePayment,
  getAllInvoices,
  parseKopecks,
} from '../invoice-api'

const MAX_KOPECKS = 10_000 * 100

/** Where the main administrator records bank payments for invoices. */
export function InvoicePaymentsCard(props: { onPaid: () => void }) {
  const { t, i18n } = useTranslation()
  const locale = toIntlLocale(i18n.resolvedLanguage || i18n.language)
  const queryClient = useQueryClient()
  const verification = useSecureVerification()
  const [search, setSearch] = useState('')
  const [page, setPage] = useState(1)
  const [invoice, setInvoice] = useState<AdminInvoice>()
  const [amount, setAmount] = useState('')
  const [order, setOrder] = useState('')
  const [date, setDate] = useState('')
  const [confirming, setConfirming] = useState(false)

  const invoices = useQuery({
    queryKey: ['invoices', 'all', page, search.trim()],
    queryFn: () => getAllInvoices(page, search.trim()),
  })
  const items = invoices.data?.data?.items ?? []
  const pages = Math.ceil(
    (invoices.data?.data?.total ?? 0) / ADMIN_INVOICE_PAGE_SIZE
  )

  const kopecks = parseKopecks(amount)
  const ready =
    kopecks > 0 && kopecks <= MAX_KOPECKS && order.trim() !== '' && date !== ''
  const money = (value: number) =>
    (value / 100).toLocaleString(locale, { minimumFractionDigits: 2 })

  const open = (next: AdminInvoice) => {
    setInvoice(next)
    setAmount((next.amount_kopecks / 100).toFixed(2))
    setOrder('')
    setDate('')
  }

  const confirm = async (event: React.FormEvent) => {
    event.preventDefault()
    if (!invoice || !ready || confirming) return
    const target = invoice
    const payment = {
      amount: amount.trim(),
      payment_order: order.trim(),
      payment_date: date,
    }
    setConfirming(true)
    // One dialog at a time: the form closes before the verification opens.
    setInvoice(undefined)
    try {
      const proof = await verification.requestVerification({
        scope: 'invoice.payment.confirm',
        context: {
          invoice_id: target.id,
          amount_kopecks: kopecks,
          payment_order: payment.payment_order,
          payment_date: payment.payment_date,
        },
        title: t('Verify to confirm the payment'),
        description: t(
          'Use Passkey or 2FA. {{amount}} BYN will be added to the balance for invoice № {{number}}.',
          { amount: money(kopecks), number: target.number }
        ),
      })
      if (!proof) return
      const response = await confirmInvoicePayment(
        target.id,
        payment,
        proof.proof_token
      )
      if (!response.success) {
        handleServerError(response, t('Failed to confirm the payment'))
        return
      }
      toast.success(t('Payment confirmed'))
      props.onPaid()
      await queryClient.invalidateQueries({ queryKey: ['invoices'] })
    } catch (error) {
      handleServerError(
        AuthOperationError.from(error),
        t('Failed to confirm the payment')
      )
    } finally {
      setConfirming(false)
    }
  }

  return (
    <TitledCard
      title={t('Invoice payments')}
      description={t('All customers. Only the main administrator sees this.')}
      icon={<Landmark />}
      disableHoverEffect
      contentClassName='space-y-4 p-3 sm:p-5'
    >
      <Input
        aria-label={t('Invoice number')}
        placeholder={t('Invoice number')}
        className='sm:max-w-xs'
        value={search}
        onChange={(event) => {
          setSearch(event.target.value)
          setPage(1)
        }}
      />
      {items.length === 0 ? (
        <p className='text-muted-foreground text-sm'>{t('No invoices')}</p>
      ) : (
        <ul className='divide-y rounded-lg border'>
          {items.map((item) => (
            <li
              key={item.id}
              className='flex flex-wrap items-center justify-between gap-2 px-3 py-2'
            >
              <div>
                <div className='flex flex-wrap items-center gap-2 text-sm font-medium'>
                  <span>№ {item.number}</span>
                  <span className='tabular-nums'>
                    {money(item.amount_kopecks)} BYN
                  </span>
                  {item.status === 'deleted' && (
                    <Badge variant='outline'>{t('Deleted')}</Badge>
                  )}
                </div>
                <div className='text-muted-foreground text-xs'>
                  {item.buyer_name} · {item.buyer_tax_id} ·{' '}
                  {new Date(item.issued_at * 1000).toLocaleDateString(locale, {
                    timeZone: 'Europe/Minsk',
                  })}
                </div>
              </div>
              {item.status === 'paid' ? (
                <Badge variant='secondary'>
                  {t('Paid {{amount}} BYN', {
                    amount: money(item.paid_kopecks),
                  })}
                  {', № '}
                  {item.payment_order}
                </Badge>
              ) : (
                <Button
                  variant='outline'
                  size='sm'
                  disabled={confirming}
                  onClick={() => open(item)}
                >
                  {t('Confirm payment')}
                </Button>
              )}
            </li>
          ))}
        </ul>
      )}
      {pages > 1 && (
        <div className='flex items-center justify-end gap-2 text-sm'>
          <Button
            variant='outline'
            size='sm'
            disabled={page <= 1}
            onClick={() => setPage(page - 1)}
          >
            {t('Previous page')}
          </Button>
          <span className='tabular-nums'>
            {page} / {pages}
          </span>
          <Button
            variant='outline'
            size='sm'
            disabled={page >= pages}
            onClick={() => setPage(page + 1)}
          >
            {t('Next page')}
          </Button>
        </div>
      )}

      {invoice && (
        <Dialog
          open
          onOpenChange={(next) => !next && setInvoice(undefined)}
          title={t('Payment for invoice № {{number}}', {
            number: invoice.number,
          })}
          description={`${invoice.buyer_name}, ${invoice.buyer_tax_id}`}
          contentClassName='sm:max-w-md'
        >
          <form onSubmit={confirm} className='space-y-3 px-1'>
            <div className='space-y-1.5'>
              <Label htmlFor='payment-amount'>
                {t('Amount received, BYN')}
              </Label>
              <Input
                id='payment-amount'
                inputMode='decimal'
                autoComplete='off'
                value={amount}
                onChange={(event) => setAmount(event.target.value)}
              />
              {kopecks > 0 && kopecks !== invoice.amount_kopecks && (
                <p role='alert' className='text-destructive text-xs'>
                  {t(
                    'This differs from the invoice amount of {{amount}} BYN.',
                    {
                      amount: money(invoice.amount_kopecks),
                    }
                  )}
                </p>
              )}
            </div>
            <div className='space-y-1.5'>
              <Label htmlFor='payment-order'>{t('Payment order number')}</Label>
              <Input
                id='payment-order'
                autoComplete='off'
                maxLength={50}
                value={order}
                onChange={(event) => setOrder(event.target.value)}
              />
            </div>
            <div className='space-y-1.5'>
              <Label htmlFor='payment-date'>{t('Payment date')}</Label>
              <Input
                id='payment-date'
                type='date'
                value={date}
                onChange={(event) => setDate(event.target.value)}
              />
            </div>
            <Button type='submit' disabled={!ready}>
              {t('Confirm payment')}
            </Button>
          </form>
        </Dialog>
      )}
      <SecureVerificationDialog {...verification.dialogProps} />
    </TitledCard>
  )
}
