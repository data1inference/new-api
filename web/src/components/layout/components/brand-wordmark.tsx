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
import { cn } from '@/lib/utils'

type BrandWordmarkProps = {
  className?: string
}

/**
 * DATA ONE INFERENCE wordmark (dark text on a transparent background).
 * Inverted in the dark theme so it stays readable.
 */
export function BrandWordmark(props: BrandWordmarkProps) {
  return (
    <img
      src='/data-one-inference-wordmark.png'
      alt='DATA ONE INFERENCE'
      width={608}
      height={161}
      className={cn(
        'h-10 w-auto shrink-0 object-contain object-left dark:invert',
        props.className
      )}
    />
  )
}
