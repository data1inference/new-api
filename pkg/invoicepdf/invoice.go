// Package invoicepdf draws the payment invoice (счет на оплату) that a business
// customer pays by bank transfer. The document is always in Russian.
package invoicepdf

import (
	_ "embed"
	"strings"
	"time"

	"github.com/signintech/gopdf"
)

var (
	//go:embed assets/Carlito-Regular.ttf
	regularFont []byte
	//go:embed assets/Carlito-Bold.ttf
	boldFont []byte
	//go:embed assets/logo.png
	logo []byte
)

// The seller is fixed in the code on purpose: a change of the bank account that
// receives customer money must go through review and deployment.
const (
	sellerName    = "ООО «ДАТА УАН ИНФЕРЕНС»"
	sellerUNP     = "194067252"
	sellerAddress = "Республика Беларусь, 220017, г.\u00a0Минск, пр. Любимова, д. 39, пом. 1Н"
	sellerBank    = "Р/с BY22POIS30120191080601933001 (BYN) в ОАО «Паритетбанк», 220002, г.\u00a0Минск, ул. Киселева, 61а, БИК POISBY2X"
	sellerContact = "sales@data1.by, +375 44 783 7304"
	signerTitle   = "Директор"
	signerName    = "Голабурда Д.С."
	offerURL      = "https://data1.by/ru/policies/public-offer/"
)

type Party struct {
	Name    string
	Details []string // an empty string leaves a gap
}

type Invoice struct {
	Number        string
	IssuedOn      time.Time
	ValidUntil    time.Time
	AmountKopecks int64
	Buyer         Party
}

const (
	left       = 77.0
	right      = 552.0
	valueLeft  = 197.0
	lineHeight = 12.5
	pageBottom = 815.0
)

// page keeps the first drawing error so that the layout reads top to bottom.
type page struct {
	pdf gopdf.GoPdf
	y   float64
	err error
}

func (p *page) check(err error) {
	if p.err == nil {
		p.err = err
	}
}

func (p *page) font(style string, size float64) {
	p.check(p.pdf.SetFont("carlito", style, size))
}

// text writes one line with its baseline at p.y.
func (p *page) text(x float64, value string) {
	p.pdf.SetXY(x, p.y)
	p.check(p.pdf.Text(value))
}

func (p *page) width(value string) float64 {
	width, err := p.pdf.MeasureTextWidth(value)
	p.check(err)
	return width
}

// wrap splits at spaces and breaks a word only when it cannot fit on a line.
// Non-breaking spaces stay together.
func (p *page) wrap(value string, max float64) []string {
	var lines []string
	line := ""
	for _, word := range strings.FieldsFunc(value, func(r rune) bool { return r == ' ' }) {
		if line != "" && p.width(line+" "+word) <= max {
			line += " " + word
			continue
		}
		if line != "" {
			lines = append(lines, line)
		}
		line = ""
		for _, char := range word {
			if line != "" && p.width(line+string(char)) > max {
				lines = append(lines, line)
				line = ""
			}
			line += string(char)
		}
	}
	return append(lines, line)
}

// paragraph writes wrapped text and moves p.y below it.
func (p *page) paragraph(x, max float64, value string) {
	for _, line := range p.wrap(value, max) {
		p.text(x, line)
		p.y += lineHeight
	}
}

// room starts a new page when a block of this height would not fit.
func (p *page) room(height float64) {
	if p.y+height > pageBottom {
		p.pdf.AddPage()
		p.y = 60
	}
}

func (p *page) party(label string, party Party) {
	p.room(float64(len(party.Details)+2) * lineHeight * 2)
	p.font("B", 10)
	p.text(left, label)
	p.paragraph(valueLeft, right-valueLeft, party.Name)
	p.font("", 10)
	for _, detail := range party.Details {
		if detail == "" {
			p.y += 10
			continue
		}
		p.paragraph(valueLeft, right-valueLeft, detail)
	}
}

// table draws the single service line.
func (p *page) table(amount string) {
	columns := []float64{60, 300, 345, 385, 460, 500, 552}
	align := []int{gopdf.Left, gopdf.Center, gopdf.Center, gopdf.Right, gopdf.Center, gopdf.Right}
	rows := []struct {
		style  string
		height float64
		cells  []string
	}{
		{"B", 26, []string{"Наименование услуги", "Ед. изм.", "Кол-во", "Цена, BYN", "НДС", "Сумма, BYN"}},
		{"", 36, []string{"Предварительная оплата услуг доступа к моделям искусственного интеллекта посредством программного интерфейса (API): пополнение лицевого счета", "усл.", "1", amount, "без\u00a0НДС", amount}},
	}
	p.pdf.SetLineWidth(1)
	for _, row := range rows {
		p.font(row.style, 8)
		for i, value := range row.cells {
			x, width := columns[i], columns[i+1]-columns[i]
			p.pdf.RectFromUpperLeft(x, p.y, width, row.height)
			top := p.y
			p.y += 11
			for _, line := range p.wrap(value, width-8) {
				switch align[i] {
				case gopdf.Left:
					p.text(x+4, line)
				case gopdf.Right:
					p.text(x+width-4-p.width(line), line)
				default:
					p.text(x+(width-p.width(line))/2, line)
				}
				p.y += 10
			}
			p.y = top
		}
		p.y += row.height
	}
}

// Render returns the invoice as a PDF file.
func Render(invoice Invoice) ([]byte, error) {
	p := &page{}
	p.pdf.Start(gopdf.Config{PageSize: *gopdf.PageSizeA4})
	// A character the font lacks is shown as "?" instead of failing.
	options := gopdf.TtfOption{OnGlyphNotFoundSubstitute: func(rune) rune { return '?' }}
	options.Style = gopdf.Regular
	p.check(p.pdf.AddTTFFontDataWithOption("carlito", regularFont, options))
	options.Style = gopdf.Bold
	p.check(p.pdf.AddTTFFontDataWithOption("carlito", boldFont, options))
	p.pdf.SetInfo(gopdf.PdfInfo{Title: "Счет на оплату № " + invoice.Number, Author: sellerName, CreationDate: invoice.IssuedOn})
	p.pdf.AddPage()
	if p.err != nil {
		return nil, p.err
	}

	holder, err := gopdf.ImageHolderByBytes(logo)
	if err != nil {
		return nil, err
	}
	// The picture has wide transparent margins, so it overhangs the text edge.
	p.check(p.pdf.ImageByHolder(holder, right-158, 40, &gopdf.Rect{W: 180, H: 56}))

	date := invoice.IssuedOn.Format("02.01.2006")
	p.y = 61
	p.font("B", 14)
	p.text(left, "Счет на оплату")
	p.y = 78
	p.font("", 11)
	p.text(left, "№ "+invoice.Number+" от "+date)

	p.y = 158
	p.font("", 10)
	p.text(left, "г. Минск")
	validity := "Действителен до: " + invoice.ValidUntil.Format("02.01.2006") + " включительно"
	p.text(right-p.width(validity), validity)

	p.y += 40
	p.party("Заказчик", invoice.Buyer)
	p.y += 30
	p.party("Исполнитель", Party{Name: sellerName, Details: []string{"УНП " + sellerUNP, sellerAddress, "", sellerBank, sellerContact}})

	p.room(390)
	p.y += 14
	p.pdf.SetLineWidth(0.6)
	p.pdf.Line(left, p.y, right, p.y)
	p.y += 22
	p.font("", 10)
	p.text(left, "Основание:")
	p.paragraph(valueLeft, right-valueLeft, "Публичный договор (оферта) на оказание услуг доступа к моделям искусственного интеллекта посредством программного интерфейса (API): "+offerURL)

	p.y += 26
	amount := formatAmount(invoice.AmountKopecks)
	p.table(amount)

	p.y += 24
	p.font("B", 10)
	p.text(60, "Итого к оплате:")
	p.text(valueLeft, amount+" BYN")
	afterTotal := valueLeft + p.width(amount+" BYN") + 8
	p.font("", 10)
	p.paragraph(afterTotal, right-afterTotal, "("+AmountInWords(invoice.AmountKopecks)+"), без НДС")

	p.y += 18
	p.paragraph(left, right-left, "НДС не предъявляется: исполнитель применяет упрощенную систему налогообложения и не является плательщиком НДС.")
	p.y += 8
	p.font("B", 10)
	p.text(left, "Назначение платежа:")
	p.y += lineHeight
	p.font("", 10)
	p.paragraph(left, right-left, "Оплата по счету № "+invoice.Number+" от "+date+" за услуги доступа к моделям ИИ по API. Без НДС.")
	p.y += 8
	p.paragraph(left, right-left, "Оплата счета означает согласие с условиями Публичной оферты. Комиссию банка оплачивает Заказчик. Денежные средства зачисляются на лицевой счет после их поступления на расчетный счет Исполнителя.")

	p.room(110)
	p.y += 26
	p.text(left, "Спасибо, что выбрали "+sellerName+"!")
	p.y += 40
	p.text(left, signerTitle)
	p.y += 13
	p.text(left, signerName)

	if p.err != nil {
		return nil, p.err
	}
	return p.pdf.GetBytesPdfReturnErr()
}
