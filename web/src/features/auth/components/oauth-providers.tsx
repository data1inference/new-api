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
import type { ReactNode } from 'react'
import { useTranslation } from 'react-i18next'

import {
  IconDiscord,
  IconGithub,
  IconGoogle,
  IconLinuxDo,
  IconTelegram,
  IconWeChat,
  IconYandex,
} from '@/assets/brand-icons'
import { Button } from '@/components/ui/button'
import { cn } from '@/lib/utils'

import { useOAuthLogin } from '../hooks/use-oauth-login'
import { useTransferConsent } from '../hooks/use-transfer-consent'
import { requiresTransferConsent } from '../lib/transfer-consent'
import type { SystemStatus } from '../types'
import { TransferConsent } from './transfer-consent'

type OAuthProvidersProps = {
  status: SystemStatus | null
  disabled?: boolean
  className?: string
  onWeChatLogin?: () => void
  isWeChatLoading?: boolean
  redirectTo?: string
  risksShownAbove?: boolean
  /** Square corners, as on the sign-in page. */
  square?: boolean
}

type ProviderButton = {
  key: string
  label: string
  onClick: () => void
  icon?: ReactNode
  disabled?: boolean
}

const CUSTOM_PROVIDER_ICONS: Partial<Record<string, ReactNode>> = {
  google: <IconGoogle className='h-4 w-4' />,
  yandex: <IconYandex className='h-4 w-4' />,
}

// Buttons shown first, in this order. The server returns custom providers in
// no fixed order, so the rest are sorted by slug to keep the page stable.
const PRIORITY_PROVIDER_KEYS = ['custom-google', 'github', 'custom-yandex']

function getProviderRank(key: string): number {
  const index = PRIORITY_PROVIDER_KEYS.indexOf(key)
  return index === -1 ? PRIORITY_PROVIDER_KEYS.length : index
}

export function OAuthProviders({
  status,
  disabled = false,
  className,
  onWeChatLogin,
  isWeChatLoading = false,
  redirectTo,
  risksShownAbove,
  square = false,
}: OAuthProvidersProps) {
  const { t } = useTranslation()
  const {
    isLoading,
    githubButtonText,
    githubButtonDisabled,
    handleGitHubLogin,
    handleDiscordLogin,
    handleOIDCLogin,
    handleLinuxDOLogin,
    handleTelegramLogin,
    handleCustomOAuthLogin,
  } = useOAuthLogin(status, redirectTo)
  const needsTransferConsent = Boolean(
    status?.github_oauth ||
    status?.custom_oauth_providers?.some((provider) =>
      requiresTransferConsent(provider.slug)
    )
  )
  const transferConsent = useTransferConsent(
    'google_github',
    needsTransferConsent
  )

  const providerButtons: ProviderButton[] = []

  if (status?.wechat_login && onWeChatLogin) {
    providerButtons.push({
      key: 'wechat',
      label: t('Continue with WeChat'),
      onClick: onWeChatLogin,
      icon: <IconWeChat className='h-4 w-4' />,
      disabled: isWeChatLoading,
    })
  }

  if (status?.github_oauth) {
    providerButtons.push({
      key: 'github',
      label: githubButtonText || t('Continue with GitHub'),
      onClick: handleGitHubLogin,
      icon: <IconGithub className='h-4 w-4' />,
      disabled: githubButtonDisabled || !transferConsent.granted,
    })
  }

  if (status?.discord_oauth) {
    providerButtons.push({
      key: 'discord',
      label: t('Continue with Discord'),
      onClick: handleDiscordLogin,
      icon: <IconDiscord className='h-4 w-4' />,
    })
  }

  if (status?.oidc_enabled) {
    const oidcDisplayName = status.oidc_display_name?.trim() || 'OIDC'
    providerButtons.push({
      key: 'oidc',
      label: t('Continue with {{name}}', {
        name: oidcDisplayName,
      }),
      onClick: handleOIDCLogin,
    })
  }

  if (status?.linuxdo_oauth) {
    providerButtons.push({
      key: 'linuxdo',
      label: t('Continue with LinuxDO'),
      onClick: handleLinuxDOLogin,
      icon: <IconLinuxDo className='h-4 w-4' />,
    })
  }

  if (status?.telegram_oauth) {
    providerButtons.push({
      key: 'telegram',
      label: t('Continue with Telegram'),
      onClick: handleTelegramLogin,
      icon: <IconTelegram data-icon='inline-start' />,
    })
  }

  // Custom OAuth providers
  const customProviders = [...(status?.custom_oauth_providers ?? [])].sort(
    (a, b) => a.slug.localeCompare(b.slug)
  )
  for (const provider of customProviders) {
    providerButtons.push({
      key: `custom-${provider.slug}`,
      label: t('Continue with {{name}}', { name: provider.name }),
      onClick: () => handleCustomOAuthLogin(provider),
      icon: CUSTOM_PROVIDER_ICONS[provider.slug],
      disabled:
        requiresTransferConsent(provider.slug) && !transferConsent.granted,
    })
  }

  if (providerButtons.length === 0) return null

  const orderedButtons = [...providerButtons].sort(
    (a, b) => getProviderRank(a.key) - getProviderRank(b.key)
  )

  return (
    <div className={cn('space-y-3', className)}>
      <div className='relative'>
        <div className='absolute inset-0 flex items-center'>
          <span className='w-full border-t' />
        </div>
        <div className='relative flex justify-center text-xs uppercase'>
          <span className='bg-background text-muted-foreground px-2'>
            {t('Or continue with')}
          </span>
        </div>
      </div>

      {needsTransferConsent && (
        <TransferConsent
          purpose='google_github'
          consent={transferConsent}
          risksShownAbove={risksShownAbove}
          className={square ? 'rounded-none' : undefined}
        />
      )}

      <div className='flex flex-col gap-2'>
        {orderedButtons.map(
          ({ key, label, onClick, icon, disabled: extraDisabled }) => (
            <Button
              key={key}
              variant='outline'
              type='button'
              disabled={disabled || isLoading || extraDisabled}
              onClick={onClick}
              className={cn(
                'h-11 w-full justify-center gap-2 rounded-lg',
                square && 'rounded-none'
              )}
            >
              {icon}
              {label}
            </Button>
          )
        )}
      </div>
    </div>
  )
}
