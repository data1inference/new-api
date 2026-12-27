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
import { act, renderHook, waitFor } from '@testing-library/react'
import type { ReactNode } from 'react'
import { beforeEach, describe, expect, it, vi } from 'vitest'

import { useNotifications } from '@/hooks/use-notifications'
import { getNotice } from '@/lib/api'

vi.mock('@/lib/api', async (original) => ({
  ...(await original<typeof import('@/lib/api')>()),
  getNotice: vi.fn(),
}))
vi.mock('@/hooks/use-status', () => ({
  useStatus: () => ({
    loading: false,
    status: {
      announcements_enabled: true,
      announcements: [{ id: 1, content: 'Prices change' }],
    },
  }),
}))

function renderNotifications() {
  const client = new QueryClient({
    defaultOptions: { queries: { retry: false } },
  })
  return renderHook(() => useNotifications(), {
    wrapper: (props: { children: ReactNode }) => (
      <QueryClientProvider client={client}>
        {props.children}
      </QueryClientProvider>
    ),
  })
}

describe('notification center', () => {
  beforeEach(() => localStorage.clear())

  it('opens on announcements when only they are unread', async () => {
    vi.mocked(getNotice).mockResolvedValue({ success: true, data: '' })
    const { result } = renderNotifications()
    await waitFor(() => expect(result.current.loading).toBe(false))
    expect(result.current.unreadCount).toBe(1)
    act(() => result.current.setPopoverOpen(true))
    expect(result.current.activeTab).toBe('announcements')
    expect(result.current.unreadCount).toBe(0)
  })
})
