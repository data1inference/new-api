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

export const CUSTOMER_PAGE_SIZE = 10

export type CustomerTab = 'active' | 'archive'

export interface AdminInvoice {
  id: number
  number: string
  amount_kopecks: number
  paid_kopecks: number
  status: 'unpaid' | 'paid' | 'deleted'
  issued_at: number
  valid_until: number
  payment_order: string
  /** YYYY-MM-DD, empty until the payment is confirmed. */
  payment_date: string
  customer_name: string
  customer_tax_id: string
  account_deleted: boolean
}

export interface InvoiceTotals {
  customers: number
  invoices: number
  amount_kopecks: number
  paid_kopecks: number
}

export interface PrivatePayment {
  id: number
  user_id: number
  /** Empty once the account is erased. */
  username: string
  account_deleted: boolean
  amount_kopecks: number
  paid_at: number
  method: string
  trade_no: string
}

export interface PrivateTotals {
  customers: number
  paid_kopecks: number
}

interface ListResponse<Item, Totals> {
  success: boolean
  message?: string
  data?: { items: Item[]; total: number; totals: Totals }
}

export async function getBusinessInvoices(params: {
  tab: CustomerTab
  page: number
  keyword: string
  sort: string
  descending: boolean
}): Promise<ListResponse<AdminInvoice, InvoiceTotals>> {
  const res = await api.get('/api/invoice', {
    params: {
      tab: params.tab,
      p: params.page,
      page_size: CUSTOMER_PAGE_SIZE,
      keyword: params.keyword,
      sort: params.sort,
      order: params.descending ? 'desc' : 'asc',
    },
  })
  return res.data
}

export async function getPrivatePayments(
  tab: CustomerTab,
  page: number
): Promise<ListResponse<PrivatePayment, PrivateTotals>> {
  const res = await api.get('/api/invoice/private', {
    params: { tab, p: page, page_size: CUSTOMER_PAGE_SIZE },
  })
  return res.data
}

export async function confirmInvoicePayment(
  id: number,
  payment: { amount: string; payment_order: string; payment_date: string },
  proofToken: string
): Promise<{ success: boolean; message?: string }> {
  const res = await api.post(`/api/invoice/${id}/payment`, payment, {
    headers: { 'X-Security-Proof': proofToken },
    singleUseAuthorization: true,
    skipErrorHandler: true,
  })
  return res.data
}

/** Returns the workbook, or null when the server refused the request. */
export async function getCustomerExport(): Promise<Blob | null> {
  const res = await api.get<Blob>('/api/invoice/export', {
    responseType: 'blob',
    disableDuplicate: true,
    skipBusinessError: true,
  })
  return res.data.type.includes('spreadsheetml') ? res.data : null
}
