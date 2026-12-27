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
export type PriceChangeRow = {
  model: string
  old_input: number
  new_input: number
  old_output: number
  new_output: number
}

/** The price change banner of the signed-in customer. */
export type PriceChangeNotice = {
  id: number
  phase: 'upcoming' | 'applied'
  change_percent: number
  old_rate: number
  new_rate: number
  effective_at: number
  currency: string
  models: PriceChangeRow[]
}

export type PriceRateSetting = {
  enabled: boolean
  base_rate: number
  threshold_percent: number
  notice_working_days: number
  emails_per_hour: number
  extra_days_off: string
}

export type PriceChange = {
  id: number
  status: 'notifying' | 'scheduled' | 'applying' | 'applied' | 'cancelled'
  old_rate: number
  new_rate: number
  rate_date: string
  effective_at: number
  approved_at: number
  models: PriceChangeRow[]
  notices: {
    pending: number
    sent: number
    failed: number
    no_email: number
    late: number
    dismissed: number
  }
  needs_approval: boolean
}

export type PriceRateOverview = {
  setting: PriceRateSetting
  state: {
    rate: number
    rate_date: string
    checked_at: number
    last_error: string
  }
  problems: { currency: boolean; base_rate: boolean; models: string[] | null }
  change: PriceChange | null
}
