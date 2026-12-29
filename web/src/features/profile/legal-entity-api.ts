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
import { api } from '@/lib/api'

import type { ApiResponse } from './types'

export interface LegalEntityAddress {
  street: string
  postal_code: string
  city: string
  country: string
}

export interface LegalEntity {
  name: string
  tax_id: string
  legal_address: LegalEntityAddress
  postal_same_as_legal: boolean
  postal_address: LegalEntityAddress
  bank_account: string
  bank_name: string
  bank_bic: string
  phone: string
  email: string
  consent_version?: string
}

export const selfLegalEntityQueryKey = ['legal-entity', 'self'] as const

export async function getSelfLegalEntity(): Promise<
  ApiResponse<LegalEntity | null>
> {
  const res = await api.get('/api/user/self/legal_entity')
  return res.data
}

export async function getUserLegalEntity(
  userId: number
): Promise<ApiResponse<LegalEntity | null>> {
  const res = await api.get(`/api/user/${userId}/legal_entity`)
  return res.data
}

export async function saveLegalEntity(
  data: LegalEntity & { consent: boolean }
): Promise<
  ApiResponse<LegalEntity & { registry_warning?: 'not_found' | 'inactive' }>
> {
  const res = await api.put('/api/user/self/legal_entity', data)
  return res.data
}

export async function deleteLegalEntity(): Promise<ApiResponse> {
  const res = await api.delete('/api/user/self/legal_entity')
  return res.data
}

export async function lookupTaxpayer(
  unp: string
): Promise<ApiResponse<{ name: string; address: string; active: boolean }>> {
  const res = await api.get('/api/user/self/legal_entity/lookup', {
    params: { unp },
  })
  return res.data
}
