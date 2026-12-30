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
import { Link } from '@tanstack/react-router'
import { Download, Eye, FileText, Trash2 } from 'lucide-react'
import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'

import { ConfirmDialog } from '@/components/confirm-dialog'
import { Dialog } from '@/components/dialog'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import { TitledCard } from '@/components/ui/titled-card'
import {
  getSelfLegalEntity,
  selfLegalEntityQueryKey,
} from '@/features/profile/legal-entity-api'
import { toIntlLocale } from '@/i18n/languages'
import { handleServerError } from '@/lib/handle-server-error'

import {
  type Invoice,
  INVOICE_PAGE_SIZE,
  createInvoice,
  deleteInvoice,
  getInvoicePdf,
  getInvoices,
  parseKopecks,
} from '../invoice-api'

const invoicesQueryKey = ['invoices', 'self'] as const
const MIN_KOPECKS = 50 * 100
const MAX_KOPECKS = 10_000 * 100

export function InvoiceCard() {
  const { t, i18n } = useTranslation()
  const locale = toIntlLocale(i18n.resolvedLanguage || i18n.language)
  const queryClient = useQueryClient()
  const [amount, setAmount] = useState('')
  const [creating, setCreating] = useState(false)
  const [page, setPage] = useState(1)
  const [preview, setPreview] = useState<{ invoice: Invoice; url: string }>()
  const [toDelete, setToDelete] = useState<Invoice>()
  const [deleting, setDeleting] = useState(false)
  const [openedAt] = useState(() => Date.now())

  const entity = useQuery({
    queryKey: selfLegalEntityQueryKey,
    queryFn: getSelfLegalEntity,
  })
  const invoices = useQuery({
    queryKey: [...invoicesQueryKey, page],
    queryFn: () => getInvoices(page),
  })
  const items = invoices.data?.data?.items ?? []
  const total = invoices.data?.data?.total ?? 0
  const pages = Math.ceil(total / INVOICE_PAGE_SIZE)
  const hasDetails = Boolean(entity.data?.data)

  const kopecks = parseKopecks(amount)
  const validAmount = kopecks >= MIN_KOPECKS && kopecks <= MAX_KOPECKS

  const create = async (event: React.FormEvent) => {
    event.preventDefault()
    if (!validAmount || creating) return
    setCreating(true)
    try {
      const response = await createInvoice(amount.trim())
      if (!response.success) {
        handleServerError(response, t('Failed to create the invoice'))
        return
      }
      setAmount('')
      setPage(1)
      await queryClient.invalidateQueries({ queryKey: invoicesQueryKey })
      toast.success(t('Invoice created'))
    } catch (error) {
      handleServerError(error, t('Failed to create the invoice'))
    } finally {
      setCreating(false)
    }
  }

  const openPdf = async (invoice: Invoice, action: 'preview' | 'download') => {
    try {
      const file = await getInvoicePdf(invoice.id)
      if (!file) {
        toast.error(t('Failed to open the invoice'))
        return
      }
      const url = URL.createObjectURL(file)
      if (action === 'preview') {
        setPreview({ invoice, url })
        return
      }
      const link = document.createElement('a')
      link.href = url
      link.download = `invoice-${invoice.number}.pdf`
      link.click()
      URL.revokeObjectURL(url)
    } catch (error) {
      handleServerError(error, t('Failed to open the invoice'))
    }
  }

  const closePreview = () => {
    if (preview) URL.revokeObjectURL(preview.url)
    setPreview(undefined)
  }

  const confirmDelete = async () => {
    if (!toDelete) return
    setDeleting(true)
    try {
      const response = await deleteInvoice(toDelete.id)
      if (!response.success) {
        handleServerError(response, t('Failed to delete the invoice'))
        return
      }
      setToDelete(undefined)
      await queryClient.invalidateQueries({ queryKey: invoicesQueryKey })
      toast.success(t('Invoice deleted'))
    } catch (error) {
      handleServerError(error, t('Failed to delete the invoice'))
    } finally {
      setDeleting(false)
    }
  }

  const formatDay = (seconds: number) =>
    // Invoice dates are Minsk dates, whatever the browser's time zone.
    new Date(seconds * 1000).toLocaleDateString(locale, {
      timeZone: 'Europe/Minsk',
    })

  return (
    <TitledCard
      title={t('Invoice for bank transfer')}
      description={t('For companies and sole proprietors')}
      icon={<FileText />}
      disableHoverEffect
      contentClassName='space-y-4 p-3 sm:p-5'
    >
      {!entity.isPending && !hasDetails && (
        <p className='text-muted-foreground text-sm'>
          {t('Save the company details in your profile first')}{' '}
          <Link to='/profile' className='text-primary underline'>
            {t('Open profile')}
          </Link>
        </p>
      )}
      {hasDetails && (
        <form onSubmit={create} className='space-y-1.5'>
          <Label htmlFor='invoice-amount'>{t('Amount, BYN')}</Label>
          <div className='flex flex-col gap-2 sm:flex-row'>
            <Input
              id='invoice-amount'
              inputMode='decimal'
              autoComplete='off'
              placeholder='100'
              className='sm:max-w-xs'
              value={amount}
              onChange={(event) => setAmount(event.target.value)}
            />
            <Button type='submit' disabled={!validAmount || creating}>
              {t('Create invoice')}
            </Button>
          </div>
          <p className='text-muted-foreground text-xs'>
            {t(
              'From 50 BYN. Up to 5 invoices and 10,000 BYN in 24 hours. Invoices are issued in Russian.'
            )}
          </p>
        </form>
      )}

      {items.length > 0 && (
        <ul className='divide-y rounded-lg border'>
          {items.map((invoice) => {
            const deleted = invoice.status === 'deleted'
            const paid = invoice.status === 'paid'
            let status = t('Awaiting payment')
            if (paid) {
              status = t('Paid {{amount}} BYN', {
                amount: (invoice.paid_kopecks / 100).toLocaleString(locale, {
                  minimumFractionDigits: 2,
                }),
              })
            } else if (deleted) {
              status = t('Deleted')
            } else if (invoice.valid_until * 1000 < openedAt) {
              status = t('Not paid in time')
            }
            return (
              <li
                key={invoice.id}
                className='flex flex-wrap items-center justify-between gap-2 px-3 py-2'
              >
                <div className={deleted ? 'text-muted-foreground' : undefined}>
                  <div className='flex flex-wrap items-center gap-2 text-sm font-medium'>
                    <span>№ {invoice.number}</span>
                    <span className='tabular-nums'>
                      {(invoice.amount_kopecks / 100).toLocaleString(locale, {
                        minimumFractionDigits: 2,
                      })}{' '}
                      BYN
                    </span>
                    <Badge variant={deleted ? 'outline' : 'secondary'}>
                      {status}
                    </Badge>
                  </div>
                  <div className='text-muted-foreground text-xs'>
                    {t('Issued {{date}}, valid until {{until}}', {
                      date: formatDay(invoice.issued_at),
                      until: formatDay(invoice.valid_until),
                    })}
                  </div>
                </div>
                {!deleted && (
                  <div className='flex gap-1'>
                    <Button
                      variant='ghost'
                      size='icon'
                      aria-label={t('Preview')}
                      title={t('Preview')}
                      onClick={() => openPdf(invoice, 'preview')}
                    >
                      <Eye />
                    </Button>
                    <Button
                      variant='ghost'
                      size='icon'
                      aria-label={t('Download')}
                      title={t('Download')}
                      onClick={() => openPdf(invoice, 'download')}
                    >
                      <Download />
                    </Button>
                    {!paid && (
                      <Button
                        variant='ghost'
                        size='icon'
                        aria-label={t('Delete')}
                        title={t('Delete')}
                        onClick={() => setToDelete(invoice)}
                      >
                        <Trash2 />
                      </Button>
                    )}
                  </div>
                )}
              </li>
            )
          })}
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

      {preview && (
        <Dialog
          open
          onOpenChange={(open) => !open && closePreview()}
          title={`№ ${preview.invoice.number}`}
          contentClassName='sm:max-w-3xl'
          footer={
            <Button onClick={() => openPdf(preview.invoice, 'download')}>
              {t('Download')}
            </Button>
          }
        >
          <object
            data={`${preview.url}#navpanes=0&view=FitH`}
            type='application/pdf'
            aria-label={t('Invoice preview')}
            className='h-[70vh] w-full rounded-md border'
          >
            <p className='p-4 text-sm'>
              {t(
                'Preview is not available in this browser. Download the file.'
              )}
            </p>
          </object>
        </Dialog>
      )}

      <ConfirmDialog
        open={Boolean(toDelete)}
        onOpenChange={(open) => !open && setToDelete(undefined)}
        title={t('Delete invoice № {{number}}?', { number: toDelete?.number })}
        desc={t(
          'It stays in the list marked as deleted, and its number is not used again.'
        )}
        confirmText={t('Delete')}
        destructive
        isLoading={deleting}
        handleConfirm={confirmDelete}
      />
    </TitledCard>
  )
}
