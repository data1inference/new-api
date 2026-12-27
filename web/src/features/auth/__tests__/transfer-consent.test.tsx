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
import { render, screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { beforeEach, expect, it, vi } from 'vitest'

import { STATUS_QUERY_KEY } from '@/lib/status-query'

import { getTransferConsent, updateTransferConsent } from '../api'
import { UserAuthForm } from '../sign-in/components/user-auth-form'

vi.mock('../api', async (importOriginal) => ({
  ...(await importOriginal<typeof import('../api')>()),
  getTransferConsent: vi.fn(),
  updateTransferConsent: vi.fn(),
}))

const provider = (id: number, name: string, slug: string) => ({
  id,
  name,
  slug,
  icon: slug,
  client_id: 'c',
  authorization_endpoint: 'https://example.com/authorize',
  scopes: 'openid',
})

function renderSignIn() {
  const client = new QueryClient()
  client.setQueryData(STATUS_QUERY_KEY, {
    password_login_enabled: true,
    turnstile_check: true,
    turnstile_site_key: 'key',
    github_oauth: true,
    github_client_id: 'gh',
    custom_oauth_providers: [
      provider(1, 'Google', 'google'),
      provider(2, 'Yandex', 'yandex'),
    ],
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
}

const button = (name: string | RegExp) => screen.getByRole('button', { name })
const cloudflareScript = () => document.querySelector('#cf-turnstile')

beforeEach(() => {
  cloudflareScript()?.remove()
  vi.mocked(getTransferConsent).mockResolvedValue({
    cloudflare: false,
    google_github: false,
  })
  vi.mocked(updateTransferConsent).mockReset()
})

it('keeps US services off until each consent is saved', async () => {
  let save: () => void = () => {}
  vi.mocked(updateTransferConsent).mockImplementation(
    (purpose, granted) =>
      new Promise((resolve) => {
        save = () =>
          resolve({
            cloudflare: false,
            google_github: false,
            [purpose]: granted,
          })
      })
  )
  renderSignIn()

  const [cloudflare, googleGitHub] = await screen.findAllByRole('checkbox')
  expect(cloudflare).not.toBeChecked()
  expect(googleGitHub).not.toBeChecked()
  expect(button('Sign in')).toBeDisabled()
  expect(button(/with Google/)).toBeDisabled()
  expect(button(/with GitHub/)).toBeDisabled()
  expect(button(/with Yandex/)).toBeEnabled()

  await userEvent.click(cloudflare)
  expect(cloudflareScript()).toBeNull()
  save()
  await waitFor(() => expect(cloudflareScript()).not.toBeNull())
  expect(button('Sign in')).toBeEnabled()
  expect(button(/with Google/)).toBeDisabled()

  await userEvent.click(cloudflare)
  await waitFor(() => expect(button('Sign in')).toBeDisabled())
  save()

  await waitFor(() => expect(googleGitHub).toBeEnabled())
  await userEvent.click(googleGitHub)
  save()
  await waitFor(() => expect(button(/with Google/)).toBeEnabled())
  expect(button(/with GitHub/)).toBeEnabled()
  expect(vi.mocked(updateTransferConsent).mock.calls).toEqual([
    ['cloudflare', true, expect.any(String)],
    ['cloudflare', false, expect.any(String)],
    ['google_github', true, expect.any(String)],
  ])
})

it('stays closed when the consent cannot be saved', async () => {
  vi.mocked(updateTransferConsent).mockRejectedValue(new Error('offline'))
  renderSignIn()
  const [cloudflare] = await screen.findAllByRole('checkbox')
  await userEvent.click(cloudflare)
  await waitFor(() => expect(cloudflare).toBeEnabled())
  expect(cloudflare).not.toBeChecked()
  expect(cloudflareScript()).toBeNull()
})

it('explains the terms and rights before consent', async () => {
  renderSignIn()
  const [details] = await screen.findAllByRole('button', {
    name: 'More about the risks, this consent, and your rights',
  })
  await userEvent.click(details)
  const dialog = await screen.findByRole('dialog')
  expect(within(dialog).getAllByRole('heading', { level: 3 })).toHaveLength(10)
  expect(
    within(dialog).getByRole('link', {
      name: 'Personal data processing policy',
    })
  ).toHaveAttribute('href', 'https://data1.by/en/privacy/')
})
