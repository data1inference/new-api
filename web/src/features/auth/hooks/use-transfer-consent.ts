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
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { useTranslation } from 'react-i18next'

import { handleServerError } from '@/lib/handle-server-error'

import { getTransferConsent, updateTransferConsent } from '../api'
import type {
  TransferConsentPurpose,
  TransferConsentState,
} from '../lib/transfer-consent'

const TRANSFER_CONSENT_QUERY_KEY = ['transfer-consent'] as const

/**
 * Consent of this browser for one transfer to the USA. `granted` turns true only
 * after the server has saved the record, so nothing is sent before that.
 */
export function useTransferConsent(
  purpose: TransferConsentPurpose,
  enabled: boolean
) {
  const { i18n } = useTranslation()
  const queryClient = useQueryClient()
  const { data } = useQuery({
    queryKey: TRANSFER_CONSENT_QUERY_KEY,
    queryFn: getTransferConsent,
    enabled,
    staleTime: Infinity,
    retry: 1,
  })
  const mutation = useMutation({
    mutationFn: (granted: boolean) =>
      updateTransferConsent(
        purpose,
        granted,
        i18n.resolvedLanguage || i18n.language
      ),
    onMutate: async (granted) => {
      await queryClient.cancelQueries({ queryKey: TRANSFER_CONSENT_QUERY_KEY })
      // Stop the transfer at once when consent is withdrawn.
      if (!granted) {
        queryClient.setQueryData<TransferConsentState>(
          TRANSFER_CONSENT_QUERY_KEY,
          (current) => current && { ...current, [purpose]: false }
        )
      }
    },
    onSuccess: (state) =>
      queryClient.setQueryData(TRANSFER_CONSENT_QUERY_KEY, state),
    onError: (error) => {
      handleServerError(error)
      void queryClient.invalidateQueries({
        queryKey: TRANSFER_CONSENT_QUERY_KEY,
      })
    },
  })

  return {
    granted: data?.[purpose] ?? false,
    isSaving: mutation.isPending,
    setGranted: (granted: boolean) => mutation.mutate(granted),
  }
}
