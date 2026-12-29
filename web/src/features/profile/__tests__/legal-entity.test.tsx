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
import { fireEvent, render, screen, waitFor } from '@testing-library/react'
import { afterEach, describe, expect, it, vi } from 'vitest'

import { api } from '@/lib/api'

import { LegalEntityCard } from '../components/legal-entity-card'
import type { LegalEntity } from '../legal-entity-api'
import {
  checkLegalField,
  findBelarusBank,
  splitRegistryAddress,
} from '../lib/legal-entity'

const address = {
  street: 'ул. Советская, 9',
  postal_code: '220030',
  city: 'Минск',
  country: 'BY',
}
const saved: LegalEntity = {
  name: 'ООО "КОМПАНИЯ А"',
  tax_id: '100582333',
  legal_address: address,
  postal_same_as_legal: true,
  postal_address: { street: '', postal_code: '', city: '', country: '' },
  bank_account: 'BY13NBRB3600900000002Z00AB00',
  bank_name: 'Национальный банк',
  bank_bic: 'NBRBBY2X',
  phone: '',
  email: '',
  consent_version: '2026-12-29',
}

function renderCard(entity: LegalEntity | null) {
  render(
    <QueryClientProvider client={new QueryClient()}>
      <LegalEntityCard entity={entity} accountEmail='user@example.com' />
    </QueryClientProvider>
  )
}

afterEach(() => vi.restoreAllMocks())

describe('company details on the profile page', () => {
  it('is an individual account by default and asks for nothing', () => {
    renderCard(null)
    expect(screen.queryByLabelText('Organization name')).toBeNull()
  })

  it('does not save until the required fields and consent are given', async () => {
    const put = vi.spyOn(api, 'put')
    renderCard(null)
    fireEvent.click(
      screen.getByRole('button', { name: 'Company / sole proprietor' })
    )
    expect(screen.getByLabelText('Email (optional)')).toHaveValue(
      'user@example.com'
    )
    expect(screen.queryByLabelText('Street (postal)')).toBeNull()
    fireEvent.click(screen.getByRole('button', { name: 'Save Settings' }))
    expect(await screen.findAllByText('This field is required')).toHaveLength(8) // the country is preselected
    expect(
      screen.getByText('Consent to data processing is required')
    ).toBeVisible()
    expect(put).not.toHaveBeenCalled()
  })

  it('cleans typed values and points out wrong ones', async () => {
    renderCard(null)
    fireEvent.click(
      screen.getByRole('button', { name: 'Company / sole proprietor' })
    )
    const type = (label: string, value: string) => {
      const input = screen.getByLabelText(label)
      fireEvent.change(input, { target: { value } })
      fireEvent.blur(input)
      return input
    }
    expect(type('Taxpayer number (UNP / INN)', 'ab 100-582')).toHaveValue(
      '100582'
    )
    expect(type('Phone (optional)', 'tel +375 29')).toHaveValue(' +375 29')
    type('Email (optional)', 'info@company')
    type('Bank account (IBAN)', 'by14 nbrb 3600 9000 0000 2z00 ab00')
    expect(
      await screen.findByText('The UNP must be 9 digits')
    ).toBeInTheDocument()
    expect(screen.getByText('Check the phone number')).toBeInTheDocument()
    expect(screen.getByText('Check the email address')).toBeInTheDocument()
    expect(
      screen.getByText('Check the bank account number')
    ).toBeInTheDocument()
  })

  it('asks for a postal address only when it differs from the legal one', async () => {
    renderCard(saved)
    expect(screen.queryByLabelText('Street (postal)')).toBeNull()
    fireEvent.click(
      screen.getByRole('checkbox', { name: 'Same as legal address' })
    )
    expect(screen.getByLabelText('Street (postal)')).toBeEnabled()
    fireEvent.click(screen.getByRole('button', { name: 'Save Settings' }))
    // Street, postal code and city; the country is preselected.
    expect(await screen.findAllByText('This field is required')).toHaveLength(3)
  })

  it('warns before erasing saved details and then deletes them', async () => {
    const remove = vi
      .spyOn(api, 'delete')
      .mockResolvedValue({ data: { success: true } })
    renderCard(saved)
    fireEvent.click(screen.getByRole('button', { name: 'Individual' }))
    expect(remove).not.toHaveBeenCalled()
    fireEvent.click(
      await screen.findByRole('button', { name: 'Delete and switch' })
    )
    await waitFor(() =>
      expect(remove).toHaveBeenCalledWith('/api/user/self/legal_entity')
    )
    await waitFor(() =>
      expect(screen.queryByLabelText('Organization name')).toBeNull()
    )
  })

  it('checks the control digit of a Belarusian UNP only', () => {
    expect(checkLegalField('tax_id', '194067252', true)).toBeUndefined()
    expect(checkLegalField('tax_id', '194067253', true)).toBe(
      'Check the UNP: the last digit does not match'
    )
    expect(checkLegalField('tax_id', '194067253', false)).toBeUndefined()
  })

  it('reads the city from a register address and the bank from an IBAN', () => {
    expect(
      splitRegistryAddress(
        'Республика Беларусь, Московский район, г. Минск, пр. Любимова, дом 39'
      )
    ).toEqual({ city: 'Минск', street: 'пр. Любимова, дом 39' })
    expect(splitRegistryAddress('Минская область')).toEqual({
      city: '',
      street: 'Минская область',
    })
    expect(findBelarusBank('by00 alfa 3012')?.bic).toBe('ALFABY2X')
    expect(findBelarusBank('RU00ALFA')).toBeUndefined()
  })
})
