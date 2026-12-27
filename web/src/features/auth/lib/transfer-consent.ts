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
export type TransferConsentPurpose = 'cloudflare' | 'google_github'

export type TransferConsentState = Record<TransferConsentPurpose, boolean>

/**
 * Version of the consent text in this folder and in the locale files. Keep it
 * equal to TransferConsentTextVersion in model/transfer_consent.go and change
 * both whenever the meaning of the text changes: everyone is then asked again.
 */
export const TRANSFER_CONSENT_TEXT_VERSION = '2026-12-27'

const PRIVACY_POLICY_URLS: Partial<Record<string, string>> = {
  ru: 'https://data1.by/ru/privacy/',
}

export function getPrivacyPolicyUrl(language: string): string {
  return PRIVACY_POLICY_URLS[language] ?? 'https://data1.by/en/privacy/'
}

/** Google and GitHub are in the USA, so the server requires consent for them. */
export function requiresTransferConsent(provider: string): boolean {
  return provider === 'google' || provider === 'github'
}
