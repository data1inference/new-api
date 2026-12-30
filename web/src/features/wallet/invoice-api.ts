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

export const INVOICE_PAGE_SIZE = 20
export const ADMIN_INVOICE_PAGE_SIZE = 5

export interface Invoice {
  id: number
  number: string
  amount_kopecks: number
  status: 'unpaid' | 'paid' | 'deleted'
  paid_kopecks: number
  /** YYYY-MM-DD, empty until the payment is confirmed. */
  payment_date: string
  issued_at: number
  valid_until: number
}

export async function getInvoices(
  page: number,
  sort: string,
  descending: boolean
): Promise<ApiResponse<{ items: Invoice[]; total: number }>> {
  const res = await api.get('/api/user/self/invoices', {
    params: {
      p: page,
      page_size: INVOICE_PAGE_SIZE,
      sort,
      order: descending ? 'desc' : 'asc',
    },
  })
  return res.data
}

export async function createInvoice(
  amount: string
): Promise<ApiResponse<Invoice>> {
  const res = await api.post('/api/user/self/invoices', { amount })
  return res.data
}

export async function deleteInvoice(id: number): Promise<ApiResponse> {
  const res = await api.delete(`/api/user/self/invoices/${id}`)
  return res.data
}

/** Returns the PDF, or null when the server refused the request. */
export async function getInvoicePdf(id: number): Promise<Blob | null> {
  // An iframe or link cannot carry the Bearer token, so fetch the file here.
  const res = await api.get<Blob>(`/api/user/self/invoices/${id}/pdf`, {
    responseType: 'blob',
    disableDuplicate: true,
    skipBusinessError: true,
  })
  return res.data.type === 'application/pdf' ? res.data : null
}

export interface AdminInvoice {
  id: number
  number: string
  amount_kopecks: number
  paid_kopecks: number
  status: Invoice['status']
  issued_at: number
  payment_order: string
  payment_date: string
  buyer_name: string
  buyer_tax_id: string
}

export interface InvoicePayment {
  amount: string
  payment_order: string
  payment_date: string
}

export async function getAllInvoices(
  page: number,
  number: string
): Promise<ApiResponse<{ items: AdminInvoice[]; total: number }>> {
  const res = await api.get('/api/invoice', {
    params: { p: page, page_size: ADMIN_INVOICE_PAGE_SIZE, number },
  })
  return res.data
}

export async function confirmInvoicePayment(
  id: number,
  payment: InvoicePayment,
  proofToken: string
): Promise<ApiResponse> {
  const res = await api.post(`/api/invoice/${id}/payment`, payment, {
    headers: { 'X-Security-Proof': proofToken },
    singleUseAuthorization: true,
    skipErrorHandler: true,
  })
  return res.data
}

/** Kopecks of an amount typed in rubles, or 0 when it is not one. */
export function parseKopecks(amount: string): number {
  const parts = /^(\d{1,7})(?:[.,](\d{1,2}))?$/.exec(amount.trim())
  if (!parts) return 0
  return Number(parts[1]) * 100 + Number((parts[2] ?? '').padEnd(2, '0'))
}
