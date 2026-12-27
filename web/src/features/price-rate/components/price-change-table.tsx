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
import { useTranslation } from 'react-i18next'

import {
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from '@/components/ui/table'
import { toIntlLocale } from '@/i18n/languages'

import { formatPrice } from '../format'
import type { PriceChangeRow } from '../types'

export function PriceChangeTable(props: { models: PriceChangeRow[] }) {
  const { t, i18n } = useTranslation()
  const locale = toIntlLocale(i18n.resolvedLanguage || i18n.language)
  const renderPrice = (before: number, after: number) => (
    <span className='tabular-nums'>
      {/* Old and new prices stack on phones so that both columns fit. */}
      <span className='text-muted-foreground block sm:inline'>
        {formatPrice(before, locale)}
        {' → '}
      </span>
      <span className='font-medium'>{formatPrice(after, locale)}</span>
    </span>
  )

  return (
    <Table>
      <TableHeader>
        <TableRow>
          <TableHead>{t('Model')}</TableHead>
          <TableHead>{t('Input')}</TableHead>
          <TableHead>{t('Output')}</TableHead>
        </TableRow>
      </TableHeader>
      <TableBody>
        {props.models.map((row) => (
          <TableRow key={row.model}>
            <TableCell className='font-medium break-words whitespace-normal'>
              {row.model}
            </TableCell>
            <TableCell>{renderPrice(row.old_input, row.new_input)}</TableCell>
            <TableCell>{renderPrice(row.old_output, row.new_output)}</TableCell>
          </TableRow>
        ))}
      </TableBody>
    </Table>
  )
}
