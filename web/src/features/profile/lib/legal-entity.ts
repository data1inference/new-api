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

type CheckedField =
  | 'tax_id'
  | 'postal_code'
  | 'bank_account'
  | 'bank_bic'
  | 'phone'
  | 'email'

function validIbanChecksum(iban: string): boolean {
  let remainder = 0
  for (const char of iban.slice(4) + iban.slice(0, 4)) {
    const value = Number.parseInt(char, 36)
    remainder = (remainder * (value > 9 ? 100 : 10) + value) % 97
  }
  return remainder === 1
}

// The ninth digit of a UNP is the weighted sum of the other eight modulo 11.
function validUnpChecksum(unp: string): boolean {
  const sum = [29, 23, 19, 17, 13, 7, 5, 3].reduce(
    (total, weight, index) => total + weight * Number(unp[index]),
    0
  )
  return sum % 11 === Number(unp[8])
}

/** Drops what a field cannot contain while the customer types or pastes. */
export function formatLegalField(
  field: CheckedField,
  value: string,
  belarus: boolean
): string {
  if (field === 'tax_id' && belarus) {
    return value.replaceAll(/\D/g, '').slice(0, 9)
  }
  if (field === 'postal_code' && belarus) {
    return value.replaceAll(/\D/g, '').slice(0, 6)
  }
  if (field === 'tax_id' || field === 'postal_code') return value.toUpperCase()
  if (field === 'bank_account' || field === 'bank_bic') {
    return value.replaceAll(/\s/g, '').toUpperCase()
  }
  if (field === 'phone') return value.replaceAll(/[^\d+ ()-]/g, '')
  return value.trim()
}

/**
 * The message for a value that cannot be right, or undefined. An empty value is
 * left to the required-field rule. The server applies the same rules.
 */
export function checkLegalField(
  field: CheckedField,
  input: string,
  belarus: boolean
): string | undefined {
  const value = input.trim()
  if (!value) return undefined
  switch (field) {
    case 'tax_id':
      if (belarus) {
        if (!/^\d{9}$/.test(value)) return 'The UNP must be 9 digits'
        return validUnpChecksum(value)
          ? undefined
          : 'Check the UNP: the last digit does not match'
      }
      return /^[0-9A-Z-]{5,20}$/i.test(value)
        ? undefined
        : 'Check the taxpayer number (UNP / INN)'
    case 'postal_code':
      if (belarus) {
        return /^\d{6}$/.test(value)
          ? undefined
          : 'The postal code must be 6 digits'
      }
      return /^[0-9A-Z][0-9A-Z -]{1,10}[0-9A-Z]$/i.test(value)
        ? undefined
        : 'Check the postal code'
    case 'bank_account': {
      const account = value.replaceAll(/\s/g, '').toUpperCase()
      if (!belarus) {
        return /^[0-9A-Z]{5,34}$/.test(account)
          ? undefined
          : 'Check the bank account number'
      }
      if (!/^BY\d{2}[0-9A-Z]{4}\d{4}[0-9A-Z]{16}$/.test(account)) {
        return 'The IBAN must start with BY and have 28 characters'
      }
      return validIbanChecksum(account)
        ? undefined
        : 'Check the bank account number'
    }
    case 'bank_bic': {
      const pattern = belarus
        ? /^[A-Z]{4}BY[0-9A-Z]{2}([0-9A-Z]{3})?$/i
        : /^[0-9A-Z]{8,11}$/i
      return pattern.test(value) ? undefined : 'Check the bank BIC'
    }
    case 'phone': {
      const digits = value.replaceAll(/\D/g, '').length
      return /^\+?[\d ()-]+$/.test(value) && digits >= 7 && digits <= 15
        ? undefined
        : 'Check the phone number'
    }
    case 'email':
      return /^[^\s@<>]+@[^\s@<>]+\.[^\s@<>]{2,}$/.test(value)
        ? undefined
        : 'Check the email address'
  }
}
