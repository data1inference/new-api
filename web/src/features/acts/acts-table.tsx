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
import { Download, Eye } from 'lucide-react'
import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'

import { DataTableView, useDataTable } from '@/components/data-table'
import { Dialog } from '@/components/dialog'
import { Button } from '@/components/ui/button'
import { toIntlLocale } from '@/i18n/languages'
import { handleServerError } from '@/lib/handle-server-error'

import { type Act, getActPdf, getActs } from './api'

const PAGE_SIZE = 10

/** Monthly acts. With `all` it lists every customer for the administrator. */
export function ActsTable(props: { all?: boolean; keyword?: string }) {
  const { t, i18n } = useTranslation()
  const locale = toIntlLocale(i18n.resolvedLanguage || i18n.language)
  const all = Boolean(props.all)
  const keyword = props.keyword?.trim() ?? ''
  const [paging, setPaging] = useState({ keyword, page: 1 })
  // A new search starts from the first page.
  const page = paging.keyword === keyword ? paging.page : 1
  const setPage = (next: number) => setPaging({ keyword, page: next })
  const [preview, setPreview] = useState<{ act: Act; url: string }>()

  const acts = useQuery({
    queryKey: ['acts', all, page, keyword],
    queryFn: () => getActs({ all, page, pageSize: PAGE_SIZE, keyword }),
    placeholderData: keepPreviousData,
  })
  const items = acts.data?.data?.items ?? []
  const total = acts.data?.data?.total ?? 0
  const pages = Math.ceil(total / PAGE_SIZE)

  const openPdf = async (act: Act, action: 'preview' | 'download') => {
    try {
      const file = await getActPdf(all, act.id)
      if (!file) {
        toast.error(t('Failed to open the act'))
        return
      }
      const url = URL.createObjectURL(file)
      if (action === 'preview') {
        setPreview({ act, url })
        return
      }
      const link = document.createElement('a')
      link.href = url
      link.download = `act-${act.number}.pdf`
      link.click()
      URL.revokeObjectURL(url)
    } catch (error) {
      handleServerError(error, t('Failed to open the act'))
    }
  }

  const closePreview = () => {
    if (preview) URL.revokeObjectURL(preview.url)
    setPreview(undefined)
  }

  // Dates are Minsk dates, whatever the browser's time zone.
  const format = (date: Date, options?: Intl.DateTimeFormatOptions) =>
    date.toLocaleDateString(locale, { timeZone: 'Europe/Minsk', ...options })

  const columns: ColumnDef<Act>[] = [
    {
      id: 'number',
      header: t('Act number'),
      cell: ({ row }) => row.original.number,
    },
    ...(all
      ? ([
          {
            id: 'customer',
            header: t('Customer'),
            cell: ({ row }) => (
              <div>
                {row.original.customer_name}
                <div className='text-muted-foreground text-xs'>
                  {row.original.customer_tax_id}
                </div>
              </div>
            ),
          },
        ] satisfies ColumnDef<Act>[])
      : []),
    {
      id: 'period',
      header: t('Period'),
      cell: ({ row }) =>
        format(new Date(`${row.original.period}-15T12:00:00+03:00`), {
          month: 'long',
          year: 'numeric',
        }),
    },
    {
      id: 'amount',
      header: t('Amount'),
      cell: ({ row }) =>
        `${(row.original.amount_kopecks / 100).toLocaleString(locale, { minimumFractionDigits: 2 })} BYN`,
    },
    {
      id: 'issued',
      header: t('Issue date'),
      cell: ({ row }) => format(new Date(row.original.issued_at * 1000)),
    },
    {
      id: 'actions',
      header: t('Actions'),
      cell: ({ row }) => (
        <div className='flex gap-1'>
          <Button
            variant='ghost'
            size='icon'
            aria-label={t('Preview')}
            title={t('Preview')}
            onClick={() => openPdf(row.original, 'preview')}
          >
            <Eye />
          </Button>
          <Button
            variant='ghost'
            size='icon'
            aria-label={t('Download')}
            title={t('Download')}
            onClick={() => openPdf(row.original, 'download')}
          >
            <Download />
          </Button>
        </div>
      ),
    },
  ]

  const { table } = useDataTable({
    data: items,
    columns,
    getRowId: (act) => String(act.id),
    totalCount: total,
    pagination: { pageIndex: page - 1, pageSize: PAGE_SIZE },
    manualPagination: true,
    enableSorting: false,
    columnVisibilityStorageKey: false,
    columnSizingStorageKey: false,
  })

  return (
    <>
      {items.length === 0 ? (
        !acts.isPending && (
          <p className='text-muted-foreground text-sm'>{t('No acts yet')}</p>
        )
      ) : (
        <DataTableView table={table} />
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
          title={`№ ${preview.act.number}`}
          contentClassName='sm:max-w-3xl'
          footer={
            <Button onClick={() => openPdf(preview.act, 'download')}>
              {t('Download')}
            </Button>
          }
        >
          <object
            data={`${preview.url}#navpanes=0&view=FitH`}
            type='application/pdf'
            aria-label={t('Act preview')}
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
    </>
  )
}
