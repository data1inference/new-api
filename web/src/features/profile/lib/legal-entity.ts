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
import { BELARUS_BANKS } from './belarus-banks'

/**
 * Splits the single address line of the tax register into city and street.
 * The register gives no postal code. An unrecognised line stays whole.
 */
export function splitRegistryAddress(address: string): {
  city: string
  street: string
} {
  const parts = address.split(',').map((part) => part.trim())
  const index = parts.findIndex((part) =>
    /^(г\.|гп\b|г\.п\.|аг\.|пос\.)/i.test(part)
  )
  if (index === -1 || index === parts.length - 1) {
    return { city: '', street: address }
  }
  return {
    city: parts[index].replace(/^г\.\s*(?!п\.)/i, ''),
    street: parts.slice(index + 1).join(', '),
  }
}

/** The bank that a Belarusian IBAN belongs to, when its code is known. */
export function findBelarusBank(account: string) {
  const compact = account.replaceAll(/\s/g, '').toUpperCase()
  if (!/^BY\d{2}[A-Z]{4}/.test(compact)) return undefined
  return BELARUS_BANKS[compact.slice(4, 8)]
}
