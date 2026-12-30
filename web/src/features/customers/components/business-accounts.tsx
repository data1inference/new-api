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
import type { ColumnDef, SortingState } from '@tanstack/react-table'
import { Building2 } from 'lucide-react'
import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'

import {
  DataTableColumnHeader,
  DataTableView,
  useDataTable,
} from '@/components/data-table'
import { Dialog } from '@/components/dialog'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import {
  SecureVerificationDialog,
  useSecureVerification,
} from '@/features/auth/secure-verification'
import { parseKopecks } from '@/features/wallet/invoice-api'
import { handleServerError } from '@/lib/handle-server-error'
import { AuthOperationError } from '@/lib/secure-verification'

import {
  type AdminInvoice,
  confirmInvoicePayment,
  CUSTOMER_PAGE_SIZE,
  type CustomerTab,
  getBusinessInvoices,
} from '../api'
import { useCustomerFormat } from '../format'
import { CustomerSection, DeletedMark } from './customer-section'

const MAX_KOPECKS = 10_000 * 100

/** Invoices of all business customers, where bank payments are confirmed. */
export function BusinessAccounts() {
  const { t } = useTranslation()
  const { money, day } = useCustomerFormat()
  const queryClient = useQueryClient()
  const verification = useSecureVerification()
  const [tab, setTab] = useState<CustomerTab>('active')
  const [keyword, setKeyword] = useState('')
  const [page, setPage] = useState(1)
  const [sorting, setSorting] = useState<SortingState>([
    { id: 'issued', desc: true },
  ])
  const sort = sorting[0]?.id ?? 'issued'
  const descending = sorting[0]?.desc ?? true
  const [invoice, setInvoice] = useState<AdminInvoice>()
  const [amount, setAmount] = useState('')
  const [order, setOrder] = useState('')
  const [date, setDate] = useState('')
  const [confirming, setConfirming] = useState(false)
  const [openedAt] = useState(() => Date.now())

  const invoices = useQuery({
    queryKey: ['invoices', 'all', tab, page, keyword.trim(), sort, descending],
    queryFn: () =>
      getBusinessInvoices({
        tab,
        page,
        keyword: keyword.trim(),
        sort,
        descending,
      }),
    placeholderData: keepPreviousData,
  })
  const data = invoices.data?.data
  const items = data?.items ?? []

  const kopecks = parseKopecks(amount)
  const ready =
    kopecks > 0 && kopecks <= MAX_KOPECKS && order.trim() !== '' && date !== ''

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
          { amount: (kopecks / 100).toFixed(2), number: target.number }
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

  const sortable = (id: string, title: string): ColumnDef<AdminInvoice> => ({
    id,
    accessorFn: (row) => row.id,
    enableHiding: false,
    header: ({ column }) => (
      <DataTableColumnHeader column={column} title={title} />
    ),
  })

  const columns: ColumnDef<AdminInvoice>[] = [
    {
      ...sortable('customer', t('Customer')),
      cell: ({ row }) => (
        <div>
          <div className='font-medium'>
            {row.original.customer_name}
            {row.original.account_deleted && <DeletedMark />}
          </div>
          <div className='text-muted-foreground text-xs'>
            {row.original.customer_tax_id}
          </div>
        </div>
      ),
    },
    {
      ...sortable('number', t('Invoice number')),
      cell: ({ row }) => row.original.number,
    },
    {
      ...sortable('amount', t('Amount')),
      cell: ({ row }) => money(row.original.amount_kopecks),
    },
    {
      ...sortable('issued', t('Issue date')),
      cell: ({ row }) => day(new Date(row.original.issued_at * 1000)),
    },
    {
      id: 'valid_until',
      enableSorting: false,
      header: t('Valid until'),
      cell: ({ row }) => day(new Date(row.original.valid_until * 1000)),
    },
    {
      id: 'status',
      enableSorting: false,
      header: t('Status'),
      cell: ({ row }) => {
        const { status, valid_until } = row.original
        let label = t('Awaiting payment')
        if (status === 'paid') {
          label = t('Invoice paid')
        } else if (status === 'deleted') {
          label = t('Deleted')
        } else if (valid_until * 1000 < openedAt) {
          label = t('Not paid in time')
        }
        return (
          <Badge variant={status === 'deleted' ? 'outline' : 'secondary'}>
            {label}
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
      cell: ({ row }) =>
        row.original.payment_date ? (
          <div>
            {day(new Date(`${row.original.payment_date}T12:00:00+03:00`))}
            <div className='text-muted-foreground text-xs'>
              № {row.original.payment_order}
            </div>
          </div>
        ) : (
          '—'
        ),
    },
    {
      id: 'confirm',
      enableSorting: false,
      header: t('Confirm payment'),
      cell: ({ row }) =>
        row.original.status === 'paid' ? (
          '—'
        ) : (
          <Button
            variant='outline'
            size='sm'
            disabled={confirming || row.original.account_deleted}
            onClick={() => open(row.original)}
          >
            {t('Confirm payment')}
          </Button>
        ),
    },
  ]

  const { table } = useDataTable({
    data: items,
    columns,
    getRowId: (row) => String(row.id),
    totalCount: data?.total ?? 0,
    pagination: { pageIndex: page - 1, pageSize: CUSTOMER_PAGE_SIZE },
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

  const totals = data?.totals
  return (
    <CustomerSection
      title={t('Business accounts')}
      icon={<Building2 />}
      activeLabel={t('Active business accounts')}
      tab={tab}
      onTabChange={(next) => {
        setTab(next)
        setPage(1)
      }}
      page={page}
      total={data?.total ?? 0}
      onPageChange={setPage}
      totals={[
        [t('Unique customers'), totals?.customers ?? 0],
        [t('Invoices'), totals?.invoices ?? 0],
        [t('Invoiced'), money(totals?.amount_kopecks ?? 0)],
        [t('Paid amount'), money(totals?.paid_kopecks ?? 0)],
      ]}
      action={
        <Input
          aria-label={t('Search by name, tax ID or invoice number')}
          placeholder={t('Search by name, tax ID or invoice number')}
          className='w-full sm:w-80'
          value={keyword}
          onChange={(event) => {
            setKeyword(event.target.value)
            setPage(1)
          }}
        />
      }
    >
      {items.length === 0 ? (
        <p className='text-muted-foreground text-sm'>{t('No invoices')}</p>
      ) : (
        <DataTableView table={table} />
      )}

      {invoice && (
        <Dialog
          open
          onOpenChange={(next) => !next && setInvoice(undefined)}
          title={t('Payment for invoice № {{number}}', {
            number: invoice.number,
          })}
          description={`${invoice.customer_name}, ${invoice.customer_tax_id}`}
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
                    { amount: (invoice.amount_kopecks / 100).toFixed(2) }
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
    </CustomerSection>
  )
}
