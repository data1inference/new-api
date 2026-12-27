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
import { useTranslation } from 'react-i18next'

import { Dialog } from '@/components/dialog'

import { getPrivacyPolicyUrl } from '../lib/transfer-consent'

type TransferConsentDialogProps = {
  open: boolean
  onOpenChange: (open: boolean) => void
}

/** Information the law requires before consent (Law No. 99-Z, article 5). */
export function TransferConsentDialog(props: TransferConsentDialogProps) {
  const { t, i18n } = useTranslation()
  const sections = [
    [
      t('Who receives your consent'),
      t(
        'DATA ONE INFERENCE LLC, Tax ID (UNP) 194067252, 39 Lubimova Ave., Room 1N, Minsk 220017, Belarus, sales@data1.by.'
      ),
    ],
    [
      t('Cloudflare check'),
      t(
        'Purpose: protecting sign-in, registration, and password recovery against automated requests. Data: IP address, browser data (including the User-Agent and TLS connection characteristics), information about the site. Recipient: Cloudflare, Inc., USA. The company processes the data on our behalf, and also as an independent operator to improve bot detection.'
      ),
    ],
    [
      t('Sign-in through Google or GitHub'),
      t(
        'Purpose: sign-in and registration through the service you choose. Data: IP address, browser details, the fact that you sign in to the api.data1.by portal. Recipient: Google LLC or GitHub, Inc., USA. Only the service you choose receives the data.'
      ),
    ],
    [
      t('What happens to the data'),
      t(
        'The data is collected automatically and transferred to the USA, where the recipient uses and stores it under its own rules.'
      ),
    ],
    [
      t('Risks of transfer to the USA'),
      t(
        'There are no equivalent legal safeguards and no independent supervisory authority, government bodies may gain access to the data, and your ability to enforce your rights is limited.'
      ),
    ],
    [
      t('Term of consent'),
      t('1 year from the date of consent. After that we will ask you again.'),
    ],
    [
      t('Your rights'),
      t(
        'You can withdraw your consent at any time, receive information about the processing of your data and its provision to third parties, ask for the data to be corrected, for processing to stop and for the data to be deleted, and appeal our actions to the National Personal Data Protection Center of the Republic of Belarus.'
      ),
    ],
    [
      t('How to withdraw your consent'),
      t(
        "Untick the box on the sign-in page or write to sales@data1.by. After you withdraw consent, no more data is transferred to these companies. To exercise your other rights, send an application to sales@data1.by or to the company's address."
      ),
    ],
    [
      t('If you agree or refuse'),
      t(
        'With consent, you can sign in with a password and through Google or GitHub. Without the first consent, sign-in, registration, and recovery with a password are unavailable; without the second, sign-in through Google and GitHub is unavailable. Sign-in through Yandex is always available.'
      ),
    ],
    [
      t('Age'),
      t(
        'You can give consent from the age of 16. For anyone younger, a legal representative gives it.'
      ),
    ],
  ]

  return (
    <Dialog
      open={props.open}
      onOpenChange={props.onOpenChange}
      title={t('Consent to data transfer to the USA')}
      contentClassName='sm:max-w-lg'
      bodyClassName='space-y-3'
    >
      {sections.map(([heading, text]) => (
        <section key={heading} className='text-sm leading-5'>
          <h3 className='font-medium'>{heading}</h3>
          <p className='text-muted-foreground'>{text}</p>
        </section>
      ))}
      <a
        href={getPrivacyPolicyUrl(i18n.resolvedLanguage || i18n.language)}
        target='_blank'
        rel='noopener noreferrer'
        className='text-sm underline underline-offset-4'
      >
        {t('Personal data processing policy')}
      </a>
    </Dialog>
  )
}
