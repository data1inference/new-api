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
import { keepPreviousData, useQuery } from '@tanstack/react-query'
import type { ColumnDef } from '@tanstack/react-table'
import { User } from 'lucide-react'
import { useState } from 'react'
import { useTranslation } from 'react-i18next'

import { DataTableView, useDataTable } from '@/components/data-table'

import {
  CUSTOMER_PAGE_SIZE,
  type CustomerTab,
  getPrivatePayments,
  type PrivatePayment,
} from '../api'
import { useCustomerFormat } from '../format'
import { CustomerSection, DeletedMark } from './customer-section'

/** Online payments of private customers. */
export function PrivateAccounts() {
  const { t } = useTranslation()
  const { money, day } = useCustomerFormat()
  const [tab, setTab] = useState<CustomerTab>('active')
  const [page, setPage] = useState(1)

  const payments = useQuery({
    queryKey: ['private-payments', tab, page],
    queryFn: () => getPrivatePayments(tab, page),
    placeholderData: keepPreviousData,
  })
  const data = payments.data?.data
  const items = data?.items ?? []

  const columns: ColumnDef<PrivatePayment>[] = [
    {
      id: 'user',
      header: t('User name'),
      cell: ({ row }) => (
        <span className='font-medium'>
          {row.original.username || `ID ${row.original.user_id}`}
          {row.original.account_deleted && <DeletedMark />}
        </span>
      ),
    },
    {
      id: 'amount',
      header: t('Amount'),
      cell: ({ row }) => money(row.original.amount_kopecks),
    },
    {
      id: 'paid_at',
      header: t('Paid date'),
      cell: ({ row }) => day(new Date(row.original.paid_at * 1000)),
    },
    {
      id: 'method',
      header: t('Payment Method'),
      cell: ({ row }) => row.original.method,
    },
    {
      id: 'order',
      header: t('Order number'),
      cell: ({ row }) => row.original.trade_no,
    },
    {
      // Filled from the card processor once one is connected.
      id: 'confirmation',
      header: t('Payment confirmation'),
      cell: () => '—',
    },
  ]

  const { table } = useDataTable({
    data: items,
    columns,
    getRowId: (row) => String(row.id),
    totalCount: data?.total ?? 0,
    pagination: { pageIndex: page - 1, pageSize: CUSTOMER_PAGE_SIZE },
    manualPagination: true,
    enableSorting: false,
    columnVisibilityStorageKey: false,
    columnSizingStorageKey: false,
  })

  return (
    <CustomerSection
      title={t('Private accounts')}
      icon={<User />}
      activeLabel={t('Active private accounts')}
      tab={tab}
      onTabChange={(next) => {
        setTab(next)
        setPage(1)
      }}
      page={page}
      total={data?.total ?? 0}
      onPageChange={setPage}
      totals={[
        [t('Unique users'), data?.totals.customers ?? 0],
        [t('Paid amount'), money(data?.totals.paid_kopecks ?? 0)],
      ]}
    >
      {items.length === 0 ? (
        <p className='text-muted-foreground text-sm'>{t('No payments')}</p>
      ) : (
        <DataTableView table={table} />
      )}
    </CustomerSection>
  )
}
