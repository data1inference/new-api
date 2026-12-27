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
import { requireServerSuccess } from '@/lib/server-error-message'

import type {
  PriceChangeNotice,
  PriceRateOverview,
  PriceRateSetting,
} from './types'

type Response<T> = { success: boolean; message?: string; data: T }

export async function getPriceChangeNotice() {
  const res = await api.get<Response<PriceChangeNotice | null>>(
    '/api/user/price_change'
  )
  return requireServerSuccess(res.data).data
}

export async function dismissPriceChangeNotice(id: number) {
  const res = await api.post<Response<null>>(
    `/api/user/price_change/${id}/dismiss`
  )
  requireServerSuccess(res.data)
}

export async function getPriceRate() {
  const res = await api.get<Response<PriceRateOverview>>('/api/price_rate')
  return requireServerSuccess(res.data).data
}

export async function updatePriceRate(setting: PriceRateSetting) {
  const res = await api.put<Response<null>>('/api/price_rate', setting)
  requireServerSuccess(res.data)
}

export async function checkPriceRate() {
  const res = await api.post<Response<null>>('/api/price_rate/check')
  requireServerSuccess(res.data)
}

export async function decidePriceChange(
  id: number,
  decision: 'cancel' | 'approve'
) {
  const res = await api.post<Response<null>>(
    `/api/price_rate/changes/${id}/${decision}`
  )
  requireServerSuccess(res.data)
}
