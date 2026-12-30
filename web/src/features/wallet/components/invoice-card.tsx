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
import {
  keepPreviousData,
  useQuery,
  useQueryClient,
} from '@tanstack/react-query'
import { Link } from '@tanstack/react-router'
import type { ColumnDef, SortingState } from '@tanstack/react-table'
import { Download, Eye, FileText, Trash2 } from 'lucide-react'
import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'

import { ConfirmDialog } from '@/components/confirm-dialog'
import {
  DataTableColumnHeader,
  DataTableView,
  useDataTable,
} from '@/components/data-table'
import { Dialog } from '@/components/dialog'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Tabs, TabsList, TabsTrigger } from '@/components/ui/tabs'
import { TitledCard } from '@/components/ui/titled-card'
import { ActsTable } from '@/features/acts/acts-table'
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
  const [tab, setTab] = useState<'invoices' | 'acts'>('invoices')
  const [amount, setAmount] = useState('')
  const [creating, setCreating] = useState(false)
  const [page, setPage] = useState(1)
  const [preview, setPreview] = useState<{ invoice: Invoice; url: string }>()
  const [toDelete, setToDelete] = useState<Invoice>()
  const [deleting, setDeleting] = useState(false)
  const [openedAt] = useState(() => Date.now())
  const [sorting, setSorting] = useState<SortingState>([
    { id: 'issued', desc: true },
  ])
  const sort = sorting[0]?.id ?? 'issued'
  const descending = sorting[0]?.desc ?? true

  const entity = useQuery({
    queryKey: selfLegalEntityQueryKey,
    // The profile page shares this cache entry, so it has the same shape.
    queryFn: async () => {
      const response = await getSelfLegalEntity()
      if (!response.success) throw new Error(response.message)
      return response.data ?? null
    },
  })
  const invoices = useQuery({
    queryKey: [...invoicesQueryKey, page, sort, descending],
    queryFn: () => getInvoices(page, sort, descending),
    placeholderData: keepPreviousData,
  })
  const items = invoices.data?.data?.items ?? []
  const total = invoices.data?.data?.total ?? 0
  const pages = Math.ceil(total / INVOICE_PAGE_SIZE)
  const hasDetails = Boolean(entity.data)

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

  const formatDay = (date: Date) =>
    // Invoice dates are Minsk dates, whatever the browser's time zone.
    date.toLocaleDateString(locale, { timeZone: 'Europe/Minsk' })
  const money = (kopecks: number) =>
    `${(kopecks / 100).toLocaleString(locale, { minimumFractionDigits: 2 })} BYN`

  const columns: ColumnDef<Invoice>[] = [
    {
      id: 'number',
      accessorKey: 'number',
      enableHiding: false,
      header: ({ column }) => (
        <DataTableColumnHeader column={column} title={t('Invoice number')} />
      ),
    },
    {
      id: 'amount',
      accessorKey: 'amount_kopecks',
      enableHiding: false,
      header: ({ column }) => (
        <DataTableColumnHeader column={column} title={t('Amount')} />
      ),
      cell: ({ row }) => money(row.original.amount_kopecks),
    },
    {
      id: 'issued',
      accessorKey: 'issued_at',
      enableHiding: false,
      header: ({ column }) => (
        <DataTableColumnHeader column={column} title={t('Issue date')} />
      ),
      cell: ({ row }) => formatDay(new Date(row.original.issued_at * 1000)),
    },
    {
      id: 'valid_until',
      enableSorting: false,
      header: t('Valid until'),
      cell: ({ row }) => formatDay(new Date(row.original.valid_until * 1000)),
    },
    {
      id: 'status',
      enableSorting: false,
      header: t('Status'),
      cell: ({ row }) => {
        const invoice = row.original
        let status = t('Awaiting payment')
        if (invoice.status === 'paid') {
          status = t('Invoice paid')
        } else if (invoice.status === 'deleted') {
          status = t('Deleted')
        } else if (invoice.valid_until * 1000 < openedAt) {
          status = t('Not paid in time')
        }
        return (
          <Badge
            variant={invoice.status === 'deleted' ? 'outline' : 'secondary'}
          >
            {status}
          </Badge>
        )
      },
    },
    {
      id: 'paid_amount',
      enableSorting: false,
      header: t('Paid amount'),
      cell: ({ row }) =>
        row.original.status === 'paid' ? money(row.original.paid_kopecks) : '—',
    },
    {
      id: 'paid_date',
      enableSorting: false,
      header: t('Paid date'),
      // The date of the bank payment, a calendar day without a time.
      cell: ({ row }) =>
        row.original.payment_date
          ? formatDay(new Date(`${row.original.payment_date}T12:00:00+03:00`))
          : '—',
    },
    {
      id: 'actions',
      enableSorting: false,
      header: t('Actions'),
      cell: ({ row }) => {
        const invoice = row.original
        if (invoice.status === 'deleted') return null
        return (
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
            {invoice.status !== 'paid' && (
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
        )
      },
    },
  ]

  const { table } = useDataTable({
    data: items,
    columns,
    getRowId: (invoice) => String(invoice.id),
    totalCount: total,
    pagination: { pageIndex: page - 1, pageSize: INVOICE_PAGE_SIZE },
    manualPagination: true,
    manualSorting: true,
    sorting,
    onSortingChange: (next) => {
      setSorting(next)
      setPage(1)
    },
    columnVisibilityStorageKey: false,
    columnSizingStorageKey: false,
  })

  return (
    <TitledCard
      title={t('Documents for companies')}
      description={t('For companies and sole proprietors')}
      icon={<FileText />}
      disableHoverEffect
      contentClassName='space-y-3 p-3 sm:p-5'
      action={
        tab === 'invoices' &&
        hasDetails && (
          <form onSubmit={create} className='flex gap-2'>
            <Input
              aria-label={t('Amount, BYN')}
              inputMode='decimal'
              autoComplete='off'
              placeholder={t('Amount, BYN')}
              className='w-full sm:w-40'
              value={amount}
              onChange={(event) => setAmount(event.target.value)}
            />
            <Button type='submit' disabled={!validAmount || creating}>
              {t('Create invoice')}
            </Button>
          </form>
        )
      }
    >
      <Tabs
        value={tab}
        onValueChange={(value) => setTab(value as 'invoices' | 'acts')}
      >
        <TabsList>
          <TabsTrigger value='invoices'>{t('Invoices tab')}</TabsTrigger>
          <TabsTrigger value='acts'>{t('Acts')}</TabsTrigger>
        </TabsList>
      </Tabs>

      {tab === 'acts' && <ActsTable />}

      {tab === 'invoices' && (
        <>
          {!entity.isPending && !hasDetails && (
            <p className='text-muted-foreground text-sm'>
              {t('Save the company details in your profile first')}{' '}
              <Link to='/profile' className='text-primary underline'>
                {t('Open profile')}
              </Link>
            </p>
          )}
          {hasDetails && (
            <p className='text-muted-foreground text-xs'>
              {t(
                'From 50 BYN. Up to 5 invoices and 10,000 BYN in 24 hours. Invoices are issued in Russian.'
              )}
            </p>
          )}

          {items.length > 0 && <DataTableView table={table} />}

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
        </>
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
