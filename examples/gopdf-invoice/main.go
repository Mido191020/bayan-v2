//go:build ignore

// Reference integration: Saudi ZATCA Simplified Tax Invoice using Bayan v2 pkg/docbidi
// + signintech/gopdf MultiCellWithShaper (merged into signintech/gopdf master on 2027-01-02, PR #372).
//
// Run directly from the repository root:
//
//	go run ./examples/gopdf-invoice/main.go
//	go run ./examples/gopdf-invoice/main.go -json
package main

import (
	"encoding/base64"
	"encoding/json"
	"flag"
	"fmt"
	"os"

	"github.com/Mido191020/bayan-v2/pkg/bidi"
	"github.com/Mido191020/bayan-v2/pkg/docbidi"
)

type InvoiceLine struct {
	ID      string   `json:"id"`
	Field   string   `json:"field"`
	Logical string   `json:"logical"`
	Visual  []string `json:"visual_lines"`
}

type InvoiceBundle struct {
	SellerName         string        `json:"seller_name"`
	VatID              string        `json:"vat_id"`
	InvoiceID          string        `json:"invoice_id"`
	IssueDate          string        `json:"issue_date"`
	Timestamp          string        `json:"timestamp"`
	TaxAmount          string        `json:"tax_amount"`
	TaxInclusiveAmount string        `json:"tax_inclusive_amount"`
	ZatcaTLVQR         string        `json:"zatca_tlv_qr"`
	UBLXML             string        `json:"ubl_xml"`
	Lines              []InvoiceLine `json:"lines"`
}

func encodeZatcaTLV(tags []struct {
	Tag byte
	Val string
}) string {
	var buf []byte
	for _, t := range tags {
		vb := []byte(t.Val)
		buf = append(buf, t.Tag, byte(len(vb)))
		buf = append(buf, vb...)
	}
	return base64.StdEncoding.EncodeToString(buf)
}

func main() {
	asJSON := flag.Bool("json", false, "Emit structured JSON invoice bundle for CI/E2E verification")
	flag.Parse()

	// Drop-in shaper callback for signintech/gopdf (master, PR #372):
	//
	//   pdf.MultiCellWithShaper(
	//       &gopdf.Rect{W: 240, H: 120},
	//       invoiceNote,
	//       gopdf.CellOption{Align: gopdf.Right | gopdf.Top},
	//       func(line string) string {
	//           return docbidi.ShapeLine(line, bidi.DirRTL)
	//       },
	//   )
	seller := "شركة بيان للأنظمة — Bayan Systems"
	vatID := "300000000000003"
	invID := "INV-2026-0042"
	issueDate := "2026-12-27"
	timestamp := "2026-12-27T10:30:00Z"
	taxAmount := "163.11"
	totalAmount := "1250.50"

	rawLines := []struct {
		ID, Field, Logical string
		MaxCols            int
	}{
		{"seller", "Seller Name", seller, 48},
		{"vat", "VAT ID", "الرقم الضريبي: " + vatID, 48},
		{"inv", "Invoice ID", "فاتورة ضريبية مبسطة رقم " + invID, 48},
		{"date", "Issue Date", "تاريخ الإصدار: " + issueDate, 48},
		{"item1", "Line Item 1", "اشتراك فحص فواتير ZATCA الشهري — الباقة القياسية (SKU-AR-01)", 36},
		{"tax", "VAT 15%", "ضريبة القيمة المضافة (15%): SAR " + taxAmount, 48},
		{"total", "Total SAR", "الإجمالي شامل الضريبة: SAR 1,250.50", 48},
	}

	var lines []InvoiceLine
	for _, r := range rawLines {
		wrapped := docbidi.WrapAndShape(r.Logical, r.MaxCols, bidi.DirRTL)
		lines = append(lines, InvoiceLine{
			ID:      r.ID,
			Field:   r.Field,
			Logical: r.Logical,
			Visual:  wrapped,
		})
	}

	qr := encodeZatcaTLV([]struct {
		Tag byte
		Val string
	}{
		{1, seller},
		{2, vatID},
		{3, timestamp},
		{4, totalAmount},
		{5, taxAmount},
	})

	ubl := fmt.Sprintf(`<?xml version="1.0" encoding="UTF-8"?>
<Invoice xmlns="urn:oasis:names:specification:ubl:schema:xsd:Invoice-2"
         xmlns:cac="urn:oasis:names:specification:ubl:schema:xsd:CommonAggregateComponents-2"
         xmlns:cbc="urn:oasis:names:specification:ubl:schema:xsd:CommonBasicComponents-2">
  <cbc:ID>%s</cbc:ID>
  <cbc:IssueDate>%s</cbc:IssueDate>
  <cac:AccountingSupplierParty>
    <cac:Party>
      <cac:PartyTaxScheme><cbc:CompanyID>%s</cbc:CompanyID></cac:PartyTaxScheme>
      <cac:PartyLegalEntity><cbc:RegistrationName>%s</cbc:RegistrationName></cac:PartyLegalEntity>
    </cac:Party>
  </cac:AccountingSupplierParty>
  <cac:TaxTotal><cbc:TaxAmount currencyID="SAR">%s</cbc:TaxAmount></cac:TaxTotal>
  <cac:LegalMonetaryTotal><cbc:TaxInclusiveAmount currencyID="SAR">%s</cbc:TaxInclusiveAmount></cac:LegalMonetaryTotal>
</Invoice>
`, invID, issueDate, vatID, seller, taxAmount, totalAmount)

	bundle := InvoiceBundle{
		SellerName:         seller,
		VatID:              vatID,
		InvoiceID:          invID,
		IssueDate:          issueDate,
		Timestamp:          timestamp,
		TaxAmount:          taxAmount,
		TaxInclusiveAmount: totalAmount,
		ZatcaTLVQR:         qr,
		UBLXML:             ubl,
		Lines:              lines,
	}

	if *asJSON {
		enc := json.NewEncoder(os.Stdout)
		enc.SetEscapeHTML(false)
		enc.SetIndent("", "  ")
		if err := enc.Encode(bundle); err != nil {
			fmt.Fprintf(os.Stderr, "encode error: %v\n", err)
			os.Exit(1)
		}
		return
	}

	for i, l := range lines {
		fmt.Printf("[%d] %s logical=%q -> visual_lines=%q\n", i+1, l.ID, l.Logical, l.Visual)
	}
	fmt.Printf("ZATCA TLV QR Base64: %s\n", qr)
}
