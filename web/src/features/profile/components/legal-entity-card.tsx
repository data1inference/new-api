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
import { zodResolver } from '@hookform/resolvers/zod'
import { useQueryClient } from '@tanstack/react-query'
import { Building2 } from 'lucide-react'
import { useMemo, useState } from 'react'
import { useForm, useWatch } from 'react-hook-form'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'
import { z } from 'zod'

import { ConfirmDialog } from '@/components/confirm-dialog'
import { Button } from '@/components/ui/button'
import { Checkbox } from '@/components/ui/checkbox'
import { Combobox } from '@/components/ui/combobox'
import {
  Form,
  FormControl,
  FormField,
  FormItem,
  FormLabel,
  FormMessage,
} from '@/components/ui/form'
import { Input } from '@/components/ui/input'
import { TitledCard } from '@/components/ui/titled-card'
import { ToggleGroup, ToggleGroupItem } from '@/components/ui/toggle-group'
import { getPrivacyPolicyUrl } from '@/features/auth/lib/transfer-consent'
import { toIntlLocale } from '@/i18n/languages'
import { handleServerError } from '@/lib/handle-server-error'

import { LEGAL_ENTITY_CONSENT_VERSION } from '../constants'
import {
  type LegalEntity,
  deleteLegalEntity,
  lookupTaxpayer,
  saveLegalEntity,
  selfLegalEntityQueryKey,
} from '../legal-entity-api'
import { COUNTRY_CODES } from '../lib/countries'
import {
  checkLegalField,
  findBelarusBank,
  formatLegalField,
  splitRegistryAddress,
} from '../lib/legal-entity'

const REQUIRED = 'This field is required'
// Field labels sit a step below the entered values in colour and size.
const FIELD_LABEL = 'text-foreground/70 text-[13px]'

const addressSchema = z.object({
  street: z.string(),
  postal_code: z.string(),
  city: z.string(),
  country: z.string(),
})

const legalEntitySchema = z
  .object({
    name: z.string().trim().min(1, REQUIRED),
    tax_id: z.string().trim().min(1, REQUIRED),
    legal_address: addressSchema,
    postal_same_as_legal: z.boolean(),
    postal_address: addressSchema,
    bank_account: z.string().trim().min(1, REQUIRED),
    bank_name: z.string().trim().min(1, REQUIRED),
    bank_bic: z.string().trim().min(1, REQUIRED),
    phone: z.string(),
    email: z.string(),
    consent: z
      .boolean()
      .refine((value) => value, 'Consent to data processing is required'),
  })
  .superRefine((values, context) => {
    const addresses = values.postal_same_as_legal
      ? (['legal_address'] as const)
      : (['legal_address', 'postal_address'] as const)
    const belarus = values.legal_address.country === 'BY'
    for (const field of [
      'tax_id',
      'bank_account',
      'bank_bic',
      'phone',
      'email',
    ] as const) {
      const message = checkLegalField(field, values[field], belarus)
      if (message) context.addIssue({ code: 'custom', path: [field], message })
    }
    for (const address of addresses) {
      const message = checkLegalField(
        'postal_code',
        values[address].postal_code,
        values[address].country === 'BY'
      )
      if (message) {
        context.addIssue({
          code: 'custom',
          path: [address, 'postal_code'],
          message,
        })
      }
      for (const key of ['street', 'postal_code', 'city', 'country'] as const) {
        if (values[address][key].trim()) continue
        context.addIssue({
          code: 'custom',
          path: [address, key],
          message: REQUIRED,
        })
      }
    }
  })

type LegalEntityForm = z.infer<typeof legalEntitySchema>

const emptyAddress = { street: '', postal_code: '', city: '', country: 'BY' }

function formValues(
  entity: LegalEntity | null,
  accountEmail: string
): LegalEntityForm {
  if (!entity) {
    return {
      name: '',
      tax_id: '',
      legal_address: { ...emptyAddress },
      postal_same_as_legal: true,
      postal_address: { ...emptyAddress },
      bank_account: '',
      bank_name: '',
      bank_bic: '',
      phone: '',
      email: accountEmail,
      consent: false,
    }
  }
  return {
    ...entity,
    postal_address: entity.postal_same_as_legal
      ? { ...emptyAddress }
      : entity.postal_address,
    consent: entity.consent_version === LEGAL_ENTITY_CONSENT_VERSION,
  }
}

type TextFieldName =
  | 'name'
  | 'tax_id'
  | 'bank_account'
  | 'bank_name'
  | 'bank_bic'
  | 'phone'
  | 'email'
  | `${'legal_address' | 'postal_address'}.${'street' | 'postal_code' | 'city'}`

interface LegalEntityCardProps {
  /** The saved details, or null for an individual. */
  entity: LegalEntity | null
  accountEmail: string
}

export function LegalEntityCard(props: LegalEntityCardProps) {
  const { t, i18n } = useTranslation()
  const queryClient = useQueryClient()
  const [isLegal, setIsLegal] = useState(props.entity !== null)
  const [confirmOpen, setConfirmOpen] = useState(false)
  const [removing, setRemoving] = useState(false)
  const [lookingUp, setLookingUp] = useState(false)
  const form = useForm<LegalEntityForm>({
    resolver: zodResolver(legalEntitySchema),
    // A mistake shows as soon as the customer leaves the field.
    mode: 'onTouched',
    defaultValues: formValues(props.entity, props.accountEmail),
  })
  const postalSameAsLegal = useWatch({
    control: form.control,
    name: 'postal_same_as_legal',
  })
  const legalCountry = useWatch({
    control: form.control,
    name: 'legal_address.country',
  })

  const postalCountry = useWatch({
    control: form.control,
    name: 'postal_address.country',
  })
  const belarus = legalCountry === 'BY'
  const belarusAddress = (prefix: 'legal_address' | 'postal_address') =>
    (prefix === 'legal_address' ? legalCountry : postalCountry) === 'BY'

  const locale = toIntlLocale(i18n.resolvedLanguage || i18n.language)
  const countries = useMemo(() => {
    const names = new Intl.DisplayNames(locale ? [locale] : [], {
      type: 'region',
    })
    return COUNTRY_CODES.map((code) => ({
      value: code,
      label: names.of(code) ?? code,
    })).sort((a, b) => a.label.localeCompare(b.label, locale))
  }, [locale])

  const switchToIndividual = () => {
    form.reset(formValues(null, props.accountEmail))
    setIsLegal(false)
    setConfirmOpen(false)
  }

  const handleTypeChange = (values: string[]) => {
    const next = values[0]
    if (next === 'legal') setIsLegal(true)
    if (next !== 'individual') return
    // Entered or saved details would be lost, so ask first.
    if (props.entity || form.formState.isDirty) {
      setConfirmOpen(true)
      return
    }
    switchToIndividual()
  }

  const handleRemove = async () => {
    if (!props.entity) {
      switchToIndividual()
      return
    }
    setRemoving(true)
    try {
      const response = await deleteLegalEntity()
      if (!response.success) {
        handleServerError(response, t('Failed to delete company details'))
        return
      }
      queryClient.setQueryData(selfLegalEntityQueryKey, null)
      switchToIndividual()
      toast.success(t('Company details deleted'))
    } catch (error) {
      handleServerError(error, t('Failed to delete company details'))
    } finally {
      setRemoving(false)
    }
  }

  const handleSave = async (values: LegalEntityForm) => {
    try {
      const response = await saveLegalEntity(values)
      if (!response.success || !response.data) {
        handleServerError(response, t('Failed to save company details'))
        return
      }
      const { registry_warning: warning, ...saved } = response.data
      queryClient.setQueryData(selfLegalEntityQueryKey, saved)
      form.reset(formValues(saved, props.accountEmail))
      toast.success(t('Company details saved'))
      if (warning === 'not_found') {
        toast.warning(
          t('This UNP is not in the tax register. Please check the number.')
        )
      }
      if (warning === 'inactive') {
        toast.warning(
          t('The tax register does not list this taxpayer as active')
        )
      }
    } catch (error) {
      handleServerError(error, t('Failed to save company details'))
    }
  }

  const handleLookup = async () => {
    setLookingUp(true)
    try {
      const response = await lookupTaxpayer(form.getValues('tax_id'))
      if (!response.success || !response.data) {
        handleServerError(response, t('Nothing was found for this number'))
        return
      }
      const options = { shouldDirty: true, shouldValidate: true }
      const address = splitRegistryAddress(response.data.address)
      form.setValue('name', response.data.name, options)
      form.setValue('legal_address.street', address.street, options)
      if (address.city) {
        form.setValue('legal_address.city', address.city, options)
      }
      if (!response.data.active) {
        toast.warning(
          t('The tax register does not list this taxpayer as active')
        )
      }
    } catch (error) {
      handleServerError(error, t('Nothing was found for this number'))
    } finally {
      setLookingUp(false)
    }
  }

  const suggestBank = (account: string) => {
    const bank = findBelarusBank(account)
    if (!bank) return
    const options = { shouldDirty: true, shouldValidate: true }
    form.setValue('bank_name', bank.name, options)
    form.setValue('bank_bic', bank.bic, options)
  }

  const textField = (
    name: TextFieldName,
    label: string,
    input?: React.ComponentProps<typeof Input>,
    format?: (value: string) => string
  ) => (
    <FormField
      control={form.control}
      name={name}
      render={({ field }) => (
        <FormItem>
          <FormLabel className={FIELD_LABEL}>{label}</FormLabel>
          <FormControl>
            <Input
              {...field}
              {...input}
              onChange={(event) => {
                if (format) event.target.value = format(event.target.value)
                field.onChange(event)
                input?.onChange?.(event)
              }}
            />
          </FormControl>
          <FormMessage />
        </FormItem>
      )}
    />
  )

  const addressFields = (
    prefix: 'legal_address' | 'postal_address',
    streetLabel: string
  ) => (
    <>
      {textField(`${prefix}.street`, streetLabel, { maxLength: 255 })}
      <div className='grid items-start gap-3 sm:grid-cols-2'>
        {textField(
          `${prefix}.postal_code`,
          t('Postal code'),
          { inputMode: belarusAddress(prefix) ? 'numeric' : 'text' },
          (value) =>
            formatLegalField('postal_code', value, belarusAddress(prefix))
        )}
        {textField(`${prefix}.city`, t('City'), { maxLength: 100 })}
      </div>
      <FormField
        control={form.control}
        name={`${prefix}.country`}
        render={({ field }) => (
          <FormItem>
            <FormLabel className={FIELD_LABEL}>{t('Country')}</FormLabel>
            <FormControl>
              <Combobox
                options={countries}
                value={field.value}
                onValueChange={(value) => field.onChange(value ?? '')}
                aria-label={t('Country')}
              />
            </FormControl>
            <FormMessage />
          </FormItem>
        )}
      />
    </>
  )

  return (
    <TitledCard
      title={t('Account type')}
      description={t('Details used for invoices and accounting documents')}
      icon={<Building2 className='h-4 w-4' />}
      disableHoverEffect
      action={
        <ToggleGroup
          variant='outline'
          value={[isLegal ? 'legal' : 'individual']}
          onValueChange={handleTypeChange}
          aria-label={t('Account type')}
        >
          <ToggleGroupItem value='individual'>
            {t('Individual')}
          </ToggleGroupItem>
          <ToggleGroupItem value='legal'>
            {t('Company / sole proprietor')}
          </ToggleGroupItem>
        </ToggleGroup>
      }
      contentClassName={isLegal ? 'p-3 sm:p-5' : 'hidden'}
    >
      {isLegal && (
        <Form {...form}>
          <form
            noValidate
            onSubmit={form.handleSubmit(handleSave)}
            className='space-y-5'
          >
            <div className='grid gap-6 lg:grid-cols-3'>
              <div className='space-y-3'>
                {textField('name', t('Organization name'), {
                  maxLength: 255,
                })}
                <FormField
                  control={form.control}
                  name='tax_id'
                  render={({ field }) => (
                    <FormItem>
                      <div className='flex flex-wrap items-center gap-2'>
                        <FormLabel className={`${FIELD_LABEL} shrink-0`}>
                          {t('Taxpayer number (UNP / INN)')}
                        </FormLabel>
                        <FormControl>
                          <Input
                            {...field}
                            onChange={(event) =>
                              field.onChange(
                                formatLegalField(
                                  'tax_id',
                                  event.target.value,
                                  belarus
                                )
                              )
                            }
                            inputMode={belarus ? 'numeric' : 'text'}
                            className='w-32 min-w-0 flex-1'
                          />
                        </FormControl>
                        {legalCountry === 'BY' && (
                          <Button
                            type='button'
                            variant='outline'
                            size='sm'
                            onClick={handleLookup}
                            disabled={lookingUp}
                          >
                            {t('Fill in by UNP')}
                          </Button>
                        )}
                      </div>
                      <FormMessage />
                    </FormItem>
                  )}
                />
                <h3 className='pt-2 text-sm font-semibold'>{t('Contacts')}</h3>
                {textField(
                  'phone',
                  t('Phone (optional)'),
                  { type: 'tel', autoComplete: 'tel', maxLength: 32 },
                  (value) => formatLegalField('phone', value, belarus)
                )}
                {textField('email', t('Email (optional)'), {
                  type: 'email',
                  maxLength: 254,
                })}
              </div>

              <div className='space-y-3'>
                <h3 className='text-sm font-semibold'>{t('Legal address')}</h3>
                {addressFields('legal_address', t('Street, building, office'))}
                <h3 className='pt-2 text-sm font-semibold'>
                  {t('Postal address')}
                </h3>
                <FormField
                  control={form.control}
                  name='postal_same_as_legal'
                  render={({ field }) => (
                    <FormItem className='flex items-center gap-2'>
                      <FormControl>
                        <Checkbox
                          checked={field.value}
                          onCheckedChange={field.onChange}
                        />
                      </FormControl>
                      <FormLabel>{t('Same as legal address')}</FormLabel>
                    </FormItem>
                  )}
                />
                {!postalSameAsLegal &&
                  addressFields('postal_address', t('Street (postal)'))}
              </div>

              <div className='space-y-3'>
                <h3 className='text-sm font-semibold'>{t('Bank')}</h3>
                {textField(
                  'bank_account',
                  t('Bank account (IBAN)'),
                  {
                    maxLength: 42,
                    onChange: (event) => suggestBank(event.target.value),
                  },
                  (value) => formatLegalField('bank_account', value, belarus)
                )}
                {textField('bank_name', t('Bank name'), { maxLength: 255 })}
                {textField(
                  'bank_bic',
                  t('Bank BIC'),
                  { maxLength: 11 },
                  (value) => formatLegalField('bank_bic', value, belarus)
                )}
              </div>
            </div>

            <FormField
              control={form.control}
              name='consent'
              render={({ field }) => (
                <FormItem>
                  <div className='flex items-start gap-2'>
                    <FormControl>
                      <Checkbox
                        checked={field.value}
                        onCheckedChange={field.onChange}
                        className='mt-0.5'
                      />
                    </FormControl>
                    <FormLabel className='block leading-5 font-normal'>
                      {t(
                        'I consent to DATA ONE INFERENCE LLC processing the company, bank and contact details entered here to perform the contract and issue accounting documents.'
                      )}{' '}
                      <a
                        href={getPrivacyPolicyUrl(i18n.language)}
                        target='_blank'
                        rel='noopener noreferrer'
                        className='underline'
                      >
                        {t('Privacy Policy')}
                      </a>
                    </FormLabel>
                  </div>
                  <FormMessage />
                </FormItem>
              )}
            />

            <Button type='submit' disabled={form.formState.isSubmitting}>
              {form.formState.isSubmitting
                ? t('Saving...')
                : t('Save Settings')}
            </Button>
          </form>
        </Form>
      )}

      <ConfirmDialog
        open={confirmOpen}
        onOpenChange={setConfirmOpen}
        title={t('Switch to an individual account?')}
        desc={t(
          'The company details entered in this form, including saved ones, will be permanently lost.'
        )}
        confirmText={t('Delete and switch')}
        destructive
        isLoading={removing}
        handleConfirm={handleRemove}
      />
    </TitledCard>
  )
}
