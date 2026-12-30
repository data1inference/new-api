package invoicepdf

import (
	"fmt"
	"strings"
)

var (
	hundreds = []string{"", "сто", "двести", "триста", "четыреста", "пятьсот", "шестьсот", "семьсот", "восемьсот", "девятьсот"}
	tens     = []string{"", "", "двадцать", "тридцать", "сорок", "пятьдесят", "шестьдесят", "семьдесят", "восемьдесят", "девяносто"}
	teens    = []string{"десять", "одиннадцать", "двенадцать", "тринадцать", "четырнадцать", "пятнадцать", "шестнадцать", "семнадцать", "восемнадцать", "девятнадцать"}
	units    = []string{"", "один", "два", "три", "четыре", "пять", "шесть", "семь", "восемь", "девять"}
)

// plural picks the Russian word form that follows the number n.
func plural(n int64, one, few, many string) string {
	if n%100 >= 11 && n%100 <= 14 {
		return many
	}
	switch n % 10 {
	case 1:
		return one
	case 2, 3, 4:
		return few
	}
	return many
}

// group spells a number below one thousand. Thousands are feminine in Russian.
func group(n int64, feminine bool) []string {
	var words []string
	add := func(word string) {
		if word != "" {
			words = append(words, word)
		}
	}
	add(hundreds[n/100])
	if rest := n % 100; rest >= 10 && rest < 20 {
		add(teens[rest-10])
	} else {
		add(tens[rest/10])
		switch unit := rest % 10; {
		case feminine && unit == 1:
			add("одна")
		case feminine && unit == 2:
			add("две")
		default:
			add(units[unit])
		}
	}
	return words
}

// AmountInWords spells an amount of Belarusian rubles below one billion.
func AmountInWords(kopecks int64) string {
	rubles := kopecks / 100
	var words []string
	if millions := rubles / 1_000_000; millions > 0 {
		words = append(words, group(millions, false)...)
		words = append(words, plural(millions, "миллион", "миллиона", "миллионов"))
	}
	if thousands := rubles / 1000 % 1000; thousands > 0 {
		words = append(words, group(thousands, true)...)
		words = append(words, plural(thousands, "тысяча", "тысячи", "тысяч"))
	}
	words = append(words, group(rubles%1000, false)...)
	if rubles == 0 {
		words = append(words, "ноль")
	}
	rest := kopecks % 100
	return fmt.Sprintf("%s %s %02d %s", strings.Join(words, " "),
		plural(rubles, "белорусский рубль", "белорусских рубля", "белорусских рублей"),
		rest, plural(rest, "копейка", "копейки", "копеек"))
}

// formatAmount prints kopecks as "1 000,00". The space does not break.
func formatAmount(kopecks int64) string {
	digits := fmt.Sprintf("%d", kopecks/100)
	for i := len(digits) - 3; i > 0; i -= 3 {
		digits = digits[:i] + "\u00a0" + digits[i:]
	}
	return fmt.Sprintf("%s,%02d", digits, kopecks%100)
}
