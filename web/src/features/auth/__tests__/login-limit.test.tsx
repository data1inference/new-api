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
  createRoute,
  createRouter,
  RouterProvider,
} from '@tanstack/react-router'
import { render, screen } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { AxiosError, AxiosHeaders, type AxiosAdapter } from 'axios'
import i18n from 'i18next'
import { afterEach, expect, it } from 'vitest'

import { Toaster } from '@/components/ui/sonner'
import ru from '@/i18n/locales/ru.json'
import { api } from '@/lib/api'
import { STATUS_QUERY_KEY } from '@/lib/status-query'

import { UserAuthForm } from '../sign-in/components/user-auth-form'

const originalAdapter = api.defaults.adapter
const originalLanguage = i18n.language

afterEach(async () => {
  api.defaults.adapter = originalAdapter
  await i18n.changeLanguage(originalLanguage)
})

it.each([
  {
    language: 'en',
    key: 'Too many login attempts. Please try again in {{minutes}} min.',
    shown: 'Too many login attempts. Please try again in 15 min.',
  },
  {
    language: 'ru',
    key: 'Too many login attempts. Please try again in {{minutes}} min.',
    shown: 'Слишком много попыток входа. Повторите через 15 мин.',
  },
  {
    language: 'en',
    key: 'Too many requests. Please try again in {{minutes}} min.',
    shown: 'Too many requests. Please try again in 15 min.',
  },
  {
    language: 'ru',
    key: 'Too many requests. Please try again in {{minutes}} min.',
    shown: 'Слишком много запросов. Повторите через 15 мин.',
  },
])('shows "$shown" when sign-in is limited', async (scenario) => {
  i18n.addResourceBundle('ru', 'translation', ru.translation)
  await i18n.changeLanguage(scenario.language)
  // Reject at the transport, so the real response interceptors run.
  const adapter: AxiosAdapter = async (config) => {
    const response = {
      status: 429,
      statusText: 'Too Many Requests',
      headers: new AxiosHeaders(),
      config,
      data: {
        success: false,
        message: scenario.key.replace('{{minutes}}', '15'),
        message_key: scenario.key,
        message_params: { minutes: 15 },
      },
    }
    throw new AxiosError(
      'Request failed with status code 429',
      AxiosError.ERR_BAD_REQUEST,
      config,
      undefined,
      response
    )
  }
  api.defaults.adapter = adapter

  const client = new QueryClient()
  client.setQueryData(STATUS_QUERY_KEY, { password_login_enabled: true })
  const rootRoute = createRootRoute()
  const router = createRouter({
    routeTree: rootRoute.addChildren([
      createRoute({
        getParentRoute: () => rootRoute,
        path: '/',
        component: () => <UserAuthForm />,
      }),
    ]),
    history: createMemoryHistory({ initialEntries: ['/'] }),
  })
  render(
    <QueryClientProvider client={client}>
      <RouterProvider router={router} />
      <Toaster />
    </QueryClientProvider>
  )
  const user = userEvent.setup()
  await screen.findAllByRole('button')
  const [username] = screen.getAllByRole('textbox')
  await user.type(username, 'limit-test')
  await user.type(
    screen.getByLabelText(i18n.t('Password'), { selector: 'input' }),
    'wrong-pass-1'
  )
  await user.keyboard('{Enter}')

  expect(await screen.findByText(scenario.shown)).toBeVisible()
  expect(screen.queryByText(/status code 429/)).toBeNull()
})
