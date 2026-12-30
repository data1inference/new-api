package invoicepdf

import (
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/signintech/gopdf"
)

// Act is the monthly act of services rendered to a business customer.
type Act struct {
	Number        string
	IssuedOn      time.Time
	From, To      time.Time
	AmountKopecks int64
	Buyer         Party
}

const actService = "Доступ к моделям искусственного интеллекта посредством программного интерфейса (API)"

// RenderAct returns the act as a one page PDF file.
func RenderAct(act Act) ([]byte, error) {
	p := &page{}
	p.pdf.Start(gopdf.Config{PageSize: *gopdf.PageSizeA4})
	options := gopdf.TtfOption{OnGlyphNotFoundSubstitute: func(rune) rune { return '?' }}
	options.Style = gopdf.Regular
	p.check(p.pdf.AddTTFFontDataWithOption("carlito", regularFont, options))
	options.Style = gopdf.Bold
	p.check(p.pdf.AddTTFFontDataWithOption("carlito", boldFont, options))
	p.pdf.SetInfo(gopdf.PdfInfo{Title: "Акт № " + act.Number, Author: sellerName, CreationDate: act.IssuedOn})
	p.pdf.AddPage()
	if p.err != nil {
		return nil, p.err
	}

	p.y = 61
	p.font("B", 14)
	p.text(left, "Акт об оказании услуг (выполнении работ)")
	p.y = 80
	p.font("", 11)
	p.text(left, "№ "+act.Number)

	p.y = 122
	p.font("", 10)
	p.text(left, "г. Минск")
	issued := "Дата составления: " + act.IssuedOn.Format("02.01.2006")
	p.text(right-p.width(issued), issued)

	p.y += 32
	p.party("Заказчик", act.Buyer)
	p.y += 24
	p.party("Исполнитель", Party{Name: sellerName, Details: []string{"УНП " + sellerUNP, sellerAddress, "", sellerBank}})

	p.y += 6
	p.pdf.SetLineWidth(0.6)
	p.pdf.Line(left, p.y, right, p.y)
	p.y += 22
	p.text(left, "Основание:")
	p.paragraph(valueLeft, right-valueLeft, "Публичный договор (оферта) на оказание услуг доступа к моделям искусственного интеллекта посредством программного интерфейса (API): "+offerURL)

	p.y += 16
	p.text(left, "Период оказания услуг")
	p.text(valueLeft, "с "+act.From.Format("02.01.2006")+" по "+act.To.Format("02.01.2006"))
	p.y += lineHeight
	p.text(left, "(выполненных работ):")

	p.y += 28
	p.paragraph(left, right-left, "Настоящим Актом стороны подтверждают, что Исполнителем с надлежащим качеством оказаны услуги (выполнены работы), а Заказчиком приняты указанные ниже услуги (работы):")

	p.y += 2
	amount := formatAmount(act.AmountKopecks)
	p.actTable(amount)

	p.y += 22
	p.font("B", 10)
	p.text(left, "Итого:")
	p.text(valueLeft, amount+" BYN")
	after := valueLeft + p.width(amount+" BYN") + 6
	p.font("", 10)
	p.paragraph(after, right-after, "("+capitalize(AmountInWords(act.AmountKopecks))+")")

	p.y += 22
	p.paragraph(left, right-left, "Заказчик в течение 5 (пяти) рабочих дней с даты получения акта обязан подписать его либо направить исполнителю мотивированный письменный отказ. Если в этот срок акт не подписан и мотивированный отказ не направлен, услуги считаются оказанными надлежащим образом и принятыми заказчиком, а акт — подписанным. Исполнитель вправе подписать акт в одностороннем порядке.")

	// Signature blocks side by side: customer left, us right.
	const second = 330.0
	p.y += 32
	top := p.y
	p.font("B", 10)
	p.paragraph(left, second-left-24, act.Buyer.Name)
	bottom := p.y
	p.y = top
	p.paragraph(second, right-second, sellerName)
	p.y += 8
	p.font("", 10)
	p.text(second, signerTitle)
	p.y += lineHeight
	p.text(second, signerName)
	p.y = max(p.y, bottom) + 46
	p.pdf.Line(left, p.y, left+150, p.y)
	p.pdf.Line(second, p.y, second+150, p.y)

	if p.err != nil {
		return nil, p.err
	}
	return p.pdf.GetBytesPdfReturnErr()
}

func (p *page) actTable(amount string) {
	columns := []float64{left, 281, 323, 359, 421, 477, right}
	align := []int{gopdf.Left, gopdf.Center, gopdf.Center, gopdf.Right, gopdf.Center, gopdf.Right}
	rows := []struct {
		style  string
		height float64
		cells  []string
	}{
		{"B", 20, []string{"Наименование услуги (работы)", "Ед. изм.", "Кол-во", "Цена, BYN", "Ставка НДС", "Стоимость, BYN"}},
		{"", 28, []string{actService, "усл.", "1", amount, "без НДС", amount}},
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

func capitalize(value string) string {
	first, size := utf8.DecodeRuneInString(value)
	return string(unicode.ToUpper(first)) + value[size:]
}
