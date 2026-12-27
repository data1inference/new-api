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
import { useId, useState, type ReactNode } from 'react'
import { useTranslation } from 'react-i18next'

import { Checkbox } from '@/components/ui/checkbox'
import { cn } from '@/lib/utils'

import type { useTransferConsent } from '../hooks/use-transfer-consent'
import type { TransferConsentPurpose } from '../lib/transfer-consent'
import { TransferConsentDialog } from './transfer-consent-dialog'

type TransferConsentProps = {
  purpose: TransferConsentPurpose
  consent: ReturnType<typeof useTransferConsent>
  /** What is unavailable without consent; hidden once consent is given. */
  refusalNote?: ReactNode
  /** The risks are already shown by another consent block above this one. */
  risksShownAbove?: boolean
  className?: string
}

export function TransferConsent(props: TransferConsentProps) {
  const { t } = useTranslation()
  const id = useId()
  const [detailsOpen, setDetailsOpen] = useState(false)
  const { granted, isSaving, setGranted } = props.consent

  return (
    <div
      className={cn(
        'border-border/60 bg-muted/40 flex items-start gap-3 rounded-md border p-3',
        props.className
      )}
    >
      <Checkbox
        id={id}
        checked={granted}
        disabled={isSaving}
        onCheckedChange={(checked) => setGranted(checked === true)}
        className='border-foreground/60 mt-0.5 rounded-[4px]'
      />
      <div className='min-w-0 space-y-1.5 text-xs leading-5'>
        <label htmlFor={id} className='block cursor-pointer'>
          {props.purpose === 'cloudflare'
            ? t(
                'I consent to the transfer of my IP address and browser data to Cloudflare, Inc. (USA) for protection against bots.'
              )
            : t(
                'I consent to the transfer of my IP address, browser data, and the fact that I sign in to the portal to Google LLC or GitHub, Inc. (USA) if I choose to sign in through that company.'
              )}
          {props.risksShownAbove &&
            ` ${t('The risks are the same as stated above.')}`}
        </label>
        {!props.risksShownAbove && (
          <p className='text-muted-foreground'>
            {t(
              'Risks: the USA has no equivalent personal data safeguards and no independent supervisory authority, and government bodies may gain access to the data.'
            )}
          </p>
        )}
        {!granted && props.refusalNote && (
          <p className='text-muted-foreground'>{props.refusalNote}</p>
        )}
        <button
          type='button'
          onClick={() => setDetailsOpen(true)}
          className='text-start underline underline-offset-4'
        >
          {t('More about this consent and your rights')}
        </button>
      </div>
      <TransferConsentDialog open={detailsOpen} onOpenChange={setDetailsOpen} />
    </div>
  )
}
