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
import { ScrollText } from 'lucide-react'
import { useState } from 'react'
import { useTranslation } from 'react-i18next'

import { Input } from '@/components/ui/input'
import { TitledCard } from '@/components/ui/titled-card'
import { ActsTable } from '@/features/acts/acts-table'

/** Acts of all business customers. */
export function BusinessActs() {
  const { t } = useTranslation()
  const [keyword, setKeyword] = useState('')

  return (
    <TitledCard
      title={t('Acts')}
      icon={<ScrollText />}
      disableHoverEffect
      contentClassName='space-y-3 p-3 sm:p-5'
      action={
        <Input
          aria-label={t('Search by name, tax ID or act number')}
          placeholder={t('Search by name, tax ID or act number')}
          className='w-full sm:w-80'
          value={keyword}
          onChange={(event) => setKeyword(event.target.value)}
        />
      }
    >
      <ActsTable all keyword={keyword} />
    </TitledCard>
  )
}
