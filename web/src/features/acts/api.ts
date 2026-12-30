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

export interface Act {
  id: number
  number: string
  /** The month of service, YYYY-MM. */
  period: string
  amount_kopecks: number
  issued_at: number
  customer_name: string
  customer_tax_id: string
}

/** Own acts, or those of every customer for the main administrator. */
export async function getActs(params: {
  all: boolean
  page: number
  pageSize: number
  keyword: string
}): Promise<{
  success: boolean
  message?: string
  data?: { items: Act[]; total: number }
}> {
  const res = await api.get(params.all ? '/api/act' : '/api/user/self/acts', {
    params: {
      p: params.page,
      page_size: params.pageSize,
      keyword: params.keyword || undefined,
    },
  })
  return res.data
}

/** Returns the PDF, or null when the server refused the request. */
export async function getActPdf(
  all: boolean,
  id: number
): Promise<Blob | null> {
  const base = all ? '/api/act' : '/api/user/self/acts'
  const res = await api.get<Blob>(`${base}/${id}/pdf`, {
    responseType: 'blob',
    disableDuplicate: true,
    skipBusinessError: true,
  })
  return res.data.type === 'application/pdf' ? res.data : null
}
