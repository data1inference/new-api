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
import { FileSpreadsheet } from 'lucide-react'
import { useState } from 'react'
import { useTranslation } from 'react-i18next'

import { SectionPageLayout } from '@/components/layout'
import { Button } from '@/components/ui/button'
import { handleServerError } from '@/lib/handle-server-error'

import { getCustomerExport } from './api'
import { BusinessAccounts } from './components/business-accounts'
import { BusinessActs } from './components/business-acts'
import { PrivateAccounts } from './components/private-accounts'

export function Customers() {
  const { t } = useTranslation()
  const [exporting, setExporting] = useState(false)

  const download = async () => {
    setExporting(true)
    try {
      const file = await getCustomerExport()
      if (!file) throw new Error(t('Failed to export'))
      const url = URL.createObjectURL(file)
      const link = document.createElement('a')
      link.href = url
      link.download = `data1-payments-${new Date().toLocaleDateString('sv-SE', { timeZone: 'Europe/Minsk' })}.xlsx`
      link.click()
      URL.revokeObjectURL(url)
    } catch (error) {
      handleServerError(error, t('Failed to export'))
    } finally {
      setExporting(false)
    }
  }

  return (
    <SectionPageLayout>
      <SectionPageLayout.Title>
        {t('Customers and payments')}
      </SectionPageLayout.Title>
      <SectionPageLayout.Actions>
        <Button variant='outline' onClick={download} disabled={exporting}>
          <FileSpreadsheet />
          {t('Export to Excel')}
        </Button>
      </SectionPageLayout.Actions>
      <SectionPageLayout.Content>
        <div className='space-y-4'>
          <BusinessAccounts />
          <BusinessActs />
          <PrivateAccounts />
        </div>
      </SectionPageLayout.Content>
    </SectionPageLayout>
  )
}
