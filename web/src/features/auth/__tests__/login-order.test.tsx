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
import { expect, it } from 'vitest'

import { STATUS_QUERY_KEY } from '@/lib/status-query'

import { UserAuthForm } from '../sign-in/components/user-auth-form'

const google = {
  id: 1,
  name: 'Google',
  slug: 'google',
  icon: 'google',
  client_id: 'g',
  authorization_endpoint: 'https://accounts.google.com/o/oauth2/v2/auth',
  scopes: 'openid',
}
const yandex = {
  id: 2,
  name: 'Yandex',
  slug: 'yandex',
  icon: 'yandex',
  client_id: 'y',
  authorization_endpoint: 'https://oauth.yandex.ru/authorize',
  scopes: 'login:info',
}

it.each([
  { order: 'google first', providers: [google, yandex] },
  { order: 'yandex first', providers: [yandex, google] },
])(
  'shows the password form, then Google, GitHub and Yandex ($order from the server)',
  async ({ providers }) => {
    const client = new QueryClient()
    client.setQueryData(STATUS_QUERY_KEY, {
      password_login_enabled: true,
      github_oauth: true,
      github_client_id: 'gh',
      custom_oauth_providers: providers,
    })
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
      </QueryClientProvider>
    )

    const submit = await screen.findByRole('button', { name: 'Sign in' })
    const names = screen
      .getAllByRole('button', { name: /Continue with/ })
      .map((button) => button.textContent?.match(/Continue with \w+/)?.[0])
    expect(names).toEqual([
      'Continue with Google',
      'Continue with GitHub',
      'Continue with Yandex',
    ])
    const [firstProvider] = screen.getAllByRole('button', {
      name: /Continue with/,
    })
    expect(
      submit.compareDocumentPosition(firstProvider) &
        Node.DOCUMENT_POSITION_FOLLOWING
    ).toBeTruthy()
  }
)
