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
import { useQuery } from '@tanstack/react-query'
import { useTranslation } from 'react-i18next'

import { SideDrawerSection } from '@/components/drawer-layout'
import {
  type LegalEntityAddress,
  getUserLegalEntity,
} from '@/features/profile/legal-entity-api'

/** Read-only company details of a customer, shown to administrators. */
export function UserLegalEntitySection(props: { userId: number }) {
  const { t } = useTranslation()
  const { data } = useQuery({
    queryKey: ['legal-entity', 'user', props.userId],
    queryFn: async () => {
      const response = await getUserLegalEntity(props.userId)
      return response.success ? (response.data ?? null) : null
    },
  })
  if (!data?.legal_address || !data.postal_address) return null

  const line = (address: LegalEntityAddress) =>
    [address.postal_code, address.country, address.city, address.street].join(
      ', '
    )
  const rows = [
    [t('Organization name'), data.name],
    [t('Taxpayer number (UNP / INN)'), data.tax_id],
    [t('Legal address'), line(data.legal_address)],
    [
      t('Postal address'),
      data.postal_same_as_legal
        ? t('Same as legal address')
        : line(data.postal_address),
    ],
    [t('Bank account (IBAN)'), data.bank_account],
    [t('Bank name'), data.bank_name],
    [t('Bank BIC'), data.bank_bic],
    [t('Phone'), data.phone || '-'],
    [t('Email'), data.email || '-'],
  ]

  return (
    <SideDrawerSection>
      <h3 className='text-sm font-semibold'>{t('Company details')}</h3>
      <dl className='space-y-2 text-sm'>
        {rows.map(([label, value]) => (
          <div key={label}>
            <dt className='text-muted-foreground text-xs'>{label}</dt>
            <dd className='break-words'>{value}</dd>
          </div>
        ))}
      </dl>
    </SideDrawerSection>
  )
}
