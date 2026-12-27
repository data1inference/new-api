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
import {
  createMemoryHistory,
  createRootRoute,
  createRouter,
  RouterProvider,
} from '@tanstack/react-router'
import { render, screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { createInstance, type i18n } from 'i18next'
import { useState, type ReactNode } from 'react'
import { I18nextProvider } from 'react-i18next'
import { beforeEach, describe, expect, it, vi } from 'vitest'

import { SettingsPageProvider } from '@/features/system-settings/components/settings-page-context'
import ru from '@/i18n/locales/ru.json'
import { api } from '@/lib/api'

import { PriceChangeBanner } from '../components/price-change-banner'
import { PriceRateSettings } from '../components/price-rate-settings'
import type {
  PriceChange,
  PriceChangeNotice,
  PriceRateOverview,
} from '../types'

const models = [
  {
    model: 'gpt-6.1-terra',
    old_input: 3.5055,
    new_input: 3.6217,
    old_output: 17.5276,
    new_output: 18.1089,
  },
]
const notice: PriceChangeNotice = {
  id: 7,
  phase: 'upcoming',
  change_percent: 3.3162,
  old_rate: 3.0155,
  new_rate: 3.1155,
  // 13 January 2027, 00:00 in Minsk is still 12 January in UTC.
  effective_at: Date.UTC(2027, 0, 12, 21) / 1000,
  currency: 'BYN',
  models,
}
const change: PriceChange = {
  id: 7,
  status: 'scheduled',
  old_rate: 3.0155,
  new_rate: 3.1155,
  rate_date: '2027-01-04',
  effective_at: notice.effective_at,
  approved_at: 0,
  models,
  notices: {
    pending: 0,
    sent: 3,
    failed: 0,
    no_email: 1,
    late: 0,
    dismissed: 2,
  },
  needs_approval: false,
}
const overview: PriceRateOverview = {
  setting: {
    enabled: true,
    base_rate: 3.0155,
    threshold_percent: 3,
    notice_working_days: 5,
    emails_per_hour: 200,
    extra_days_off: '2027-05-10',
  },
  state: {
    rate: 3.1155,
    rate_date: '2027-01-04',
    checked_at: 1799000000,
    last_error: '',
  },
  problems: { currency: false, base_rate: false, models: null },
  change: null,
}

let testI18n: i18n

function Providers(props: { children: ReactNode }) {
  const [container, setContainer] = useState<HTMLDivElement | null>(null)
  const [client] = useState(
    () => new QueryClient({ defaultOptions: { queries: { retry: false } } })
  )
  return (
    <I18nextProvider i18n={testI18n}>
      <QueryClientProvider client={client}>
        <div ref={setContainer} />
        <SettingsPageProvider actionsContainer={container}>
          {props.children}
        </SettingsPageProvider>
      </QueryClientProvider>
    </I18nextProvider>
  )
}

async function renderPage(page: ReactNode, data: unknown) {
  vi.spyOn(api, 'get').mockResolvedValue({ data: { success: true, data } })
  const route = createRootRoute({
    component: () => <Providers>{page}</Providers>,
  })
  const router = createRouter({
    routeTree: route,
    history: createMemoryHistory({ initialEntries: ['/'] }),
  })
  await router.load()
  render(<RouterProvider router={router} />)
}

beforeEach(async () => {
  testI18n = createInstance()
  await testI18n.init({
    lng: 'ru',
    resources: { ru },
    nsSeparator: false,
    interpolation: { escapeValue: false },
  })
  vi.spyOn(api, 'post').mockResolvedValue({ data: { success: true } })
  vi.spyOn(api, 'put').mockResolvedValue({ data: { success: true } })
})

describe('price change banner', () => {
  it('shows the Minsk date and old and new prices, and disappears when closed', async () => {
    const user = userEvent.setup()
    await renderPage(<PriceChangeBanner />, notice)

    const banner = await screen.findByRole('region', { name: 'Изменение цен' })
    expect(banner).toHaveTextContent('Изменение цен с 13 января 2027')
    expect(banner).toHaveTextContent(/\+3,3\s%/)

    await user.click(
      screen.getByRole('button', { name: 'Старые и новые цены' })
    )
    const dialog = await screen.findByRole('dialog')
    expect(dialog).toHaveTextContent('17,5276 → 18,1089')
    expect(dialog).toHaveTextContent('вправе расторгнуть договор')
    await user.click(screen.getAllByRole('button', { name: 'Закрыть' })[0])

    await user.click(await screen.findByRole('button', { name: 'Понятно' }))
    await waitFor(() =>
      expect(
        screen.queryByRole('region', { name: 'Изменение цен' })
      ).not.toBeInTheDocument()
    )
    expect(api.post).toHaveBeenCalledWith('/api/user/price_change/7/dismiss')
  })

  it('stays hidden when there is no price change', async () => {
    await renderPage(<PriceChangeBanner />, null)
    await waitFor(() => expect(api.get).toHaveBeenCalled())
    expect(screen.queryByRole('region')).not.toBeInTheDocument()
  })
})

describe('exchange rate settings', () => {
  it('saves all settings together', async () => {
    const user = userEvent.setup()
    await renderPage(<PriceRateSettings />, overview)
    const threshold = await screen.findByRole('spinbutton', {
      name: 'Изменение курса для обновления цен, %',
    })
    await user.clear(threshold)
    await user.type(threshold, '4')
    await user.click(
      screen.getByRole('button', { name: 'Сохранить изменения' })
    )
    await waitFor(() =>
      expect(api.put).toHaveBeenCalledWith('/api/price_rate', {
        ...overview.setting,
        threshold_percent: 4,
      })
    )
  })

  it('does not save a notice period shorter than the public offer allows', async () => {
    const user = userEvent.setup()
    await renderPage(<PriceRateSettings />, overview)
    const days = await screen.findByRole('spinbutton', {
      name: 'Срок уведомления, рабочих дней',
    })
    await user.clear(days)
    await user.type(days, '4')
    await user.click(
      screen.getByRole('button', { name: 'Сохранить изменения' })
    )
    await waitFor(() => expect(days).toHaveAttribute('aria-invalid', 'true'))
    expect(api.put).not.toHaveBeenCalled()
  })

  it('cancels an announced change only after confirmation', async () => {
    const user = userEvent.setup()
    await renderPage(<PriceRateSettings />, { ...overview, change })
    await user.click(
      await screen.findByRole('button', { name: 'Отменить изменение цен' })
    )
    expect(api.post).not.toHaveBeenCalled()
    await user.click(
      within(await screen.findByRole('alertdialog')).getByRole('button', {
        name: 'Отменить изменение цен',
      })
    )
    await waitFor(() =>
      expect(api.post).toHaveBeenCalledWith('/api/price_rate/changes/7/cancel')
    )
  })

  it('offers approval only when notices were missed', async () => {
    await renderPage(<PriceRateSettings />, {
      ...overview,
      change: { ...change, needs_approval: true },
    })
    expect(
      await screen.findByRole('button', { name: 'Всё равно подтвердить' })
    ).toBeInTheDocument()
  })
})
