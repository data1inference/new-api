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
import type { ReactNode } from 'react'
import { useTranslation } from 'react-i18next'

import { Button } from '@/components/ui/button'
import { Tabs, TabsList, TabsTrigger } from '@/components/ui/tabs'
import { TitledCard } from '@/components/ui/titled-card'
import {
  Tooltip,
  TooltipContent,
  TooltipTrigger,
} from '@/components/ui/tooltip'

import { CUSTOMER_PAGE_SIZE, type CustomerTab } from '../api'

/** A card with the active and archive tabs, totals and pages of one list. */
export function CustomerSection(props: {
  title: string
  icon: ReactNode
  activeLabel: string
  tab: CustomerTab
  onTabChange: (tab: CustomerTab) => void
  page: number
  total: number
  onPageChange: (page: number) => void
  totals: [label: string, value: ReactNode][]
  action?: ReactNode
  children: ReactNode
}) {
  const { t } = useTranslation()
  const pages = Math.ceil(props.total / CUSTOMER_PAGE_SIZE)
  const tabs: [CustomerTab, string, string][] = [
    [
      'active',
      props.activeLabel,
      t(
        'Accounts that are not deleted and were active in the past 30 days: signed in, used the API, created or paid an invoice, or paid online.'
      ),
    ],
    [
      'archive',
      t('Archive'),
      t('Deleted accounts and accounts inactive for more than 30 days.'),
    ],
  ]

  return (
    <TitledCard
      title={props.title}
      icon={props.icon}
      action={props.action}
      disableHoverEffect
      contentClassName='space-y-3 p-3 sm:p-5'
    >
      <Tabs
        value={props.tab}
        onValueChange={(value) => props.onTabChange(value as CustomerTab)}
      >
        <TabsList>
          {tabs.map(([value, label, hint]) => (
            <Tooltip key={value}>
              <TooltipTrigger render={<TabsTrigger value={value} />}>
                {label}
              </TooltipTrigger>
              <TooltipContent className='max-w-xs'>{hint}</TooltipContent>
            </Tooltip>
          ))}
        </TabsList>
      </Tabs>

      {props.children}

      <dl className='bg-muted/40 flex flex-wrap gap-x-6 gap-y-1 rounded-lg px-3 py-2 text-sm'>
        <dt className='font-semibold'>{t('Total')}</dt>
        {props.totals.map(([label, value]) => (
          <div key={label} className='flex gap-1.5'>
            <dd className='text-muted-foreground'>{label}:</dd>
            <dd className='font-medium tabular-nums'>{value}</dd>
          </div>
        ))}
      </dl>

      {pages > 1 && (
        <div className='flex items-center justify-end gap-2 text-sm'>
          <Button
            variant='outline'
            size='sm'
            disabled={props.page <= 1}
            onClick={() => props.onPageChange(props.page - 1)}
          >
            {t('Previous page')}
          </Button>
          <span className='tabular-nums'>
            {props.page} / {pages}
          </span>
          <Button
            variant='outline'
            size='sm'
            disabled={props.page >= pages}
            onClick={() => props.onPageChange(props.page + 1)}
          >
            {t('Next page')}
          </Button>
        </div>
      )}
    </TitledCard>
  )
}

/** The small red mark beside the name of a deleted account. */
export function DeletedMark() {
  const { t } = useTranslation()
  return (
    <sup className='text-destructive ml-1 text-[10px] font-medium whitespace-nowrap'>
      {t('Account deleted')}
    </sup>
  )
}
