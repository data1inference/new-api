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
import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { render, screen, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { afterEach, expect, it, vi } from 'vitest'

import { api } from '@/lib/api'

import { BusinessAccounts } from '../components/business-accounts'

vi.mock('react-i18next', async (importOriginal) => ({
  ...(await importOriginal<typeof import('react-i18next')>()),
  useTranslation: () => ({
    t: (key: string) => key,
    i18n: { language: 'en', resolvedLanguage: 'en' },
  }),
}))

afterEach(() => vi.restoreAllMocks())

const invoice = {
  amount_kopecks: 5000,
  paid_kopecks: 0,
  status: 'unpaid',
  issued_at: 1_798_600_000,
  valid_until: 4_000_000_000,
  payment_order: '',
  payment_date: '',
  customer_tax_id: '100582333',
}

it('blocks confirmation for a deleted account and asks the server for the tab and order', async () => {
  const get = vi.spyOn(api, 'get').mockResolvedValue({
    data: {
      success: true,
      data: {
        total: 2,
        totals: {
          customers: 2,
          invoices: 2,
          amount_kopecks: 10_000,
          paid_kopecks: 0,
        },
        items: [
          {
            ...invoice,
            id: 1,
            number: '2026-0001',
            customer_name: 'Alive',
            account_deleted: false,
          },
          {
            ...invoice,
            id: 2,
            number: '2026-0002',
            customer_name: 'Gone',
            account_deleted: true,
          },
        ],
      },
    },
  })
  render(
    <QueryClientProvider client={new QueryClient()}>
      <BusinessAccounts />
    </QueryClientProvider>
  )
  const user = userEvent.setup()

  const gone = (await screen.findByText('Gone')).closest('tr') as HTMLElement
  const alive = screen.getByText('Alive').closest('tr') as HTMLElement
  expect(within(gone).getByText('Account deleted')).toBeVisible()
  expect(
    within(gone).getByRole('button', { name: 'Confirm payment' })
  ).toBeDisabled()
  expect(
    within(alive).getByRole('button', { name: 'Confirm payment' })
  ).toBeEnabled()
  expect(get).toHaveBeenLastCalledWith('/api/invoice', {
    params: expect.objectContaining({
      tab: 'active',
      sort: 'issued',
      order: 'desc',
      page_size: 10,
    }),
  })

  await user.click(screen.getByRole('tab', { name: 'Archive' }))
  expect(get).toHaveBeenLastCalledWith('/api/invoice', {
    params: expect.objectContaining({ tab: 'archive' }),
  })
})
