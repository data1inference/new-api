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
import { render, screen } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { beforeEach, expect, it, vi } from 'vitest'

import { api } from '@/lib/api'

import { InvoiceCard } from '../components/invoice-card'

vi.mock('react-i18next', () => ({
  useTranslation: () => ({
    t: (key: string) => key,
    i18n: { language: 'en' },
  }),
}))
vi.mock('@tanstack/react-router', () => ({
  Link: (props: { children: React.ReactNode }) => <a>{props.children}</a>,
}))

function respond(entity: object | null, client = new QueryClient()) {
  vi.spyOn(api, 'get').mockImplementation(async (url: string) => ({
    data: {
      success: true,
      data: url.includes('legal_entity')
        ? entity
        : {
            total: 2,
            items: ['unpaid', 'deleted'].map((status, index) => ({
              id: index + 1,
              number: `2026-000${index + 1}`,
              amount_kopecks: 5050,
              status,
              issued_at: 1798617600,
              valid_until: 4102444800,
            })),
          },
    },
  }))
  render(
    <QueryClientProvider client={client}>
      <InvoiceCard />
    </QueryClientProvider>
  )
}

beforeEach(() => {
  vi.restoreAllMocks()
})

it('creates an invoice from 50 BYN and offers no actions for a deleted one', async () => {
  respond({ name: 'Company' })
  const post = vi
    .spyOn(api, 'post')
    .mockResolvedValue({ data: { success: true } })
  const user = userEvent.setup()
  const input = await screen.findByLabelText('Amount, BYN')
  const button = screen.getByRole('button', { name: 'Create invoice' })

  await user.type(input, '49.99')
  expect(button).toBeDisabled()
  await user.clear(input)
  await user.type(input, '50,5')
  await user.click(button)

  expect(post).toHaveBeenCalledWith('/api/user/self/invoices', {
    amount: '50,5',
  })
  expect(await screen.findByText('2026-0002')).toBeVisible()
  expect(screen.getAllByRole('button', { name: 'Delete' })).toHaveLength(1)
})

it('asks an individual to save company details first', async () => {
  respond(null)
  expect(await screen.findByText('Open profile')).toBeVisible()
  expect(screen.queryByLabelText('Amount, BYN')).toBeNull()
})

it('shows the form as soon as the profile page has saved the details', async () => {
  // The profile page writes the saved details straight into the shared cache.
  const client = new QueryClient({
    defaultOptions: { queries: { staleTime: 60_000 } },
  })
  client.setQueryData(['legal-entity', 'self'], { name: 'Company' })
  respond(null, client)
  expect(await screen.findByLabelText('Amount, BYN')).toBeVisible()
})

it('lists the newest first and asks the server to sort by another column', async () => {
  respond({ name: 'Company' })
  const user = userEvent.setup()
  await screen.findByText('2026-0001')
  const list = expect.objectContaining({
    params: expect.objectContaining({ sort: 'issued', order: 'desc' }),
  })
  expect(api.get).toHaveBeenCalledWith('/api/user/self/invoices', list)

  await user.click(screen.getByRole('button', { name: 'Amount' }))
  await user.click(await screen.findByRole('menuitem', { name: 'Asc' }))

  expect(api.get).toHaveBeenCalledWith(
    '/api/user/self/invoices',
    expect.objectContaining({
      params: expect.objectContaining({ sort: 'amount', order: 'asc' }),
    })
  )
})

it('shows acts on their own tab, without the invoice form', async () => {
  respond({ name: 'Company' })
  const user = userEvent.setup()
  await screen.findByLabelText('Amount, BYN')
  vi.spyOn(api, 'get').mockResolvedValue({
    data: {
      success: true,
      data: {
        total: 1,
        items: [
          {
            id: 1,
            number: 'А-2027-0001',
            period: '2027-01',
            amount_kopecks: 4000,
            issued_at: 1801634400,
          },
        ],
      },
    },
  })

  await user.click(screen.getByRole('tab', { name: 'Acts' }))

  expect(await screen.findByText('А-2027-0001')).toBeVisible()
  expect(screen.getByText('January 2027')).toBeVisible()
  expect(screen.queryByLabelText('Amount, BYN')).not.toBeInTheDocument()
})
