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
// Banks operating in Belarus, by the bank code at positions 5-8 of an IBAN.
// Source: the National Bank directory https://api.nbrb.by/bic, 2026-12-29.
// It only suggests values: the customer can type any bank by hand.
export const BELARUS_BANKS: Record<string, { bic: string; name: string }> = {
  ABIG: { bic: 'ABIGBY25', name: 'ОАО «НКФО «Белинкасгрупп»' },
  AEBK: { bic: 'AEBKBY2X', name: 'ЗАО «Нео Банк Азия»' },
  AKBB: { bic: 'AKBBBY2X', name: 'ОАО «АСБ Беларусбанк»' },
  ALFA: { bic: 'ALFABY2X', name: 'ЗАО «Альфа-Банк»' },
  BAPB: { bic: 'BAPBBY2X', name: 'ОАО «Белагропромбанк»' },
  BBTK: { bic: 'BBTKBY2X', name: 'ЗАО «ТК Банк»' },
  BCSX: { bic: 'BCSXBY22', name: 'ОАО «Белорусская валютно-фондовая биржа»' },
  BELB: { bic: 'BELBBY2X', name: 'ОАО «Банк БелВЭБ»' },
  BLBB: { bic: 'BLBBBY2X', name: 'ОАО «Белинвестбанк»' },
  BLNB: { bic: 'BLNBBY2X', name: 'ОАО «БНБ-Банк»' },
  BPSB: { bic: 'BPSBBY2X', name: 'ОАО «Сбер Банк»' },
  BRRB: { bic: 'BRRBBY2X', name: 'ОАО «Банк развития Республики Беларусь»' },
  EABR: { bic: 'EABRKZKA', name: 'Евразийский банк развития' },
  INEA: { bic: 'INEARUMM', name: 'Межгосударственный банк' },
  IRJS: { bic: 'IRJSBY22', name: 'ОАО «СтатусБанк»' },
  MMBN: { bic: 'MMBNBY22', name: 'ОАО «Банк Дабрабыт»' },
  MTBK: { bic: 'MTBKBY22', name: 'ЗАО «МТбанк»' },
  NBRB: { bic: 'NBRBBY2X', name: 'Национальный банк Республики Беларусь' },
  OLMP: { bic: 'OLMPBY2X', name: 'ОАО «Белгазпромбанк»' },
  PJCB: { bic: 'PJCBBY2X', name: '«Приорбанк» ОАО' },
  POIS: { bic: 'POISBY2X', name: 'ОАО «Паритетбанк»' },
  REDJ: { bic: 'REDJBY22', name: 'ЗАО «Банк РРБ»' },
  RSHN: { bic: 'RSHNBY2X', name: 'ЗАО «Банк «Решение»' },
  SLAN: { bic: 'SLANBY22', name: 'ЗАО «Банк ВТБ (Беларусь)»' },
  SSIS: { bic: 'SSISBY25', name: 'ОАО «НКФО «ЕРИП»' },
  TECN: { bic: 'TECNBY22', name: 'ОАО «Технобанк»' },
  UNBS: { bic: 'UNBSBY2X', name: 'ЗАО «БСБ Банк»' },
  ZEPT: { bic: 'ZEPTBY2X', name: 'ЗАО «Цептер Банк»' },
}
