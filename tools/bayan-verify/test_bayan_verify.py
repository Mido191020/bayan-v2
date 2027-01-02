#!/usr/bin/env python3
"""
SI-01 Outside-Judge Test Suite (T01..T07 + path-traversal security guard).

Generates real Tahoma.ttf PDFs in a temporary directory and runs the compiled
bayan_verify.py CLI as an external subprocess to verify exact exit codes (0/1/2/3),
JSON verdicts, XSS-safe zero-CDN HTML report, batch mode, and zero network imports.
"""

from __future__ import annotations

import ast
import base64
import json
import re
import subprocess
import sys
import tempfile
import unittest
from pathlib import Path

import fitz  # type: ignore

TOOL_DIR = Path(__file__).resolve().parent
CLI_PATH = TOOL_DIR / "bayan_verify.py"
TAHOMA_TTF = Path(r"C:\Windows\Fonts\tahoma.ttf")
FORBIDDEN_NET_MODULES = {"urllib", "requests", "http", "socket", "httpx", "aiohttp"}

SAMPLE_UBL_XML = """<?xml version="1.0" encoding="UTF-8"?>
<Invoice xmlns="urn:oasis:names:specification:ubl:schema:xsd:Invoice-2"
         xmlns:cac="urn:oasis:names:specification:ubl:schema:xsd:CommonAggregateComponents-2"
         xmlns:cbc="urn:oasis:names:specification:ubl:schema:xsd:CommonBasicComponents-2">
  <cbc:ID>INV-2026-0042</cbc:ID>
  <cbc:IssueDate>2026-12-27</cbc:IssueDate>
  <cac:AccountingSupplierParty>
    <cac:Party>
      <cac:PartyTaxScheme>
        <cbc:CompanyID>300000000000003</cbc:CompanyID>
      </cac:PartyTaxScheme>
      <cac:PartyLegalEntity>
        <cbc:RegistrationName>Alnoor Trading LLC</cbc:RegistrationName>
      </cac:PartyLegalEntity>
    </cac:Party>
  </cac:AccountingSupplierParty>
  <cac:TaxTotal>
    <cbc:TaxAmount currencyID="SAR">163.11</cbc:TaxAmount>
  </cac:TaxTotal>
  <cac:LegalMonetaryTotal>
    <cbc:TaxInclusiveAmount currencyID="SAR">1250.50</cbc:TaxInclusiveAmount>
  </cac:LegalMonetaryTotal>
</Invoice>
"""


def _encode_tlv(tags: list[tuple[int, str]]) -> str:
    buf = bytearray()
    for tag, val in tags:
        vb = val.encode("utf-8")
        buf.append(tag)
        buf.append(len(vb))
        buf.extend(vb)
    return base64.b64encode(bytes(buf)).decode("ascii")


def _make_pdf(path: Path, lines: list[str], embed_xml: tuple[str, bytes] | None = None) -> None:
    doc = fitz.open()
    page = doc.new_page(width=595, height=842)
    font_kw = {"fontname": "tahoma", "fontfile": str(TAHOMA_TTF)} if TAHOMA_TTF.exists() else {}
    y = 70
    for ln in lines:
        page.insert_text((50, y), ln, fontsize=12, **font_kw)
        y += 24
    if embed_xml is not None:
        doc.embfile_add(embed_xml[0], embed_xml[1])
    doc.save(str(path))
    doc.close()


def _run_cli(*args: str) -> subprocess.CompletedProcess[str]:
    return subprocess.run(
        [sys.executable, str(CLI_PATH), *args],
        capture_output=True,
        text=True,
        encoding="utf-8",
        errors="replace",
        check=False,
    )


class TestBayanVerifySI01(unittest.TestCase):
    def setUp(self) -> None:
        self._tmp = tempfile.TemporaryDirectory(prefix="bayan_verify_si01_")
        self.tmp = Path(self._tmp.name)

    def tearDown(self) -> None:
        self._tmp.cleanup()

    def test_T01_valid_saudi_zatca_invoice_passes_with_cmap_alias(self) -> None:
        pdf = self.tmp / "good_saudi.pdf"
        _make_pdf(
            pdf,
            [
                "FATURA / Tax Invoice",
                "VAT ID: 300000000000003",
                "Total SAR: 1,250.50",
                "Date: 2026-12-27",
                "Invoice No: INV-2026-0042",
                "شركة النور للتجارة",
            ],
        )
        expect = self.tmp / "expect.json"
        expect.write_text(
            json.dumps(
                [
                    {"id": "vat", "field": "VAT ID", "logical": "300000000000003"},
                    {"id": "amt", "field": "Total SAR", "logical": "1,250.50"},
                    {"id": "date", "field": "Issue Date", "logical": "2026-12-27"},
                    {"id": "inv", "field": "Invoice ID", "logical": "INV-2026-0042"},
                ],
                ensure_ascii=False,
            ),
            encoding="utf-8",
        )
        out_json = self.tmp / "out.json"
        out_html = self.tmp / "report.html"
        proc = _run_cli(str(pdf), "--expect", str(expect), "--json", str(out_json), "--html", str(out_html))
        self.assertEqual(proc.returncode, 0, proc.stderr + proc.stdout)
        rep = json.loads(out_json.read_text(encoding="utf-8"))
        self.assertTrue(rep["ok"])
        self.assertEqual(rep["passed_fields"], 4)
        self.assertEqual(rep["spoof_controls_detected"], [])
        if TAHOMA_TTF.exists():
            self.assertTrue(rep["cmap_alias_applied"])
        self.assertTrue(out_html.exists())

    def test_T02_reversed_amount_date_id_exit_2(self) -> None:
        pdf = self.tmp / "broken_rtl.pdf"
        _make_pdf(
            pdf,
            [
                "Total SAR: 05.052,1",
                "Date: 72-21-6202",
                "Invoice No: 2400-6202-VNI",
            ],
        )
        expect = self.tmp / "expect.json"
        expect.write_text(
            json.dumps(
                [
                    {"id": "amt", "field": "Total SAR", "logical": "1,250.50"},
                    {"id": "date", "field": "Issue Date", "logical": "2026-12-27"},
                    {"id": "inv", "field": "Invoice ID", "logical": "INV-2026-0042"},
                ]
            ),
            encoding="utf-8",
        )
        proc = _run_cli(str(pdf), "--expect", str(expect))
        self.assertEqual(proc.returncode, 2, proc.stderr + proc.stdout)
        rep = json.loads(proc.stdout)
        statuses = {v["id"]: (v["status"], v["reversed_hit"]) for v in rep["verdicts"]}
        self.assertEqual(statuses["amt"], ("FAIL_REVERSED_AMOUNT", "05.052,1"))
        self.assertEqual(statuses["date"], ("FAIL_REVERSED_AMOUNT", "72-21-6202"))
        self.assertEqual(statuses["inv"], ("FAIL_REVERSED_AMOUNT", "2400-6202-VNI"))

    def test_T03_presentation_forms_only_exit_2(self) -> None:
        # Arabic Presentation Forms for "مرحبا" (visual order without logical /ActualText)
        pdf = self.tmp / "pres_forms.pdf"
        _make_pdf(pdf, ["\uFE8E\uFE92\uFEA4\uFEAE\uFEE3"])
        expect = self.tmp / "expect.json"
        expect.write_text(
            json.dumps([{"id": "ar", "field": "Greeting", "logical": "مرحبا"}], ensure_ascii=False),
            encoding="utf-8",
        )
        proc = _run_cli(str(pdf), "--expect", str(expect))
        self.assertEqual(proc.returncode, 2, proc.stderr + proc.stdout)
        rep = json.loads(proc.stdout)
        self.assertEqual(rep["verdicts"][0]["status"], "FAIL_PRESENTATION_FORMS_ONLY")
        self.assertTrue(rep["has_presentation_forms"])

    def test_T04_bidi_spoof_control_exit_3(self) -> None:
        pdf = self.tmp / "spoof.pdf"
        _make_pdf(pdf, ["Total: \u202E1,250.50"])
        expect = self.tmp / "expect.json"
        expect.write_text(
            json.dumps([{"id": "amt", "field": "Total", "logical": "1,250.50"}]),
            encoding="utf-8",
        )
        proc = _run_cli(str(pdf), "--expect", str(expect))
        self.assertEqual(proc.returncode, 3, proc.stderr + proc.stdout)
        rep = json.loads(proc.stdout)
        self.assertEqual(rep["status"], "FAIL_BIDI_SPOOF")
        self.assertIn("U+202E", rep["spoof_controls_detected"])
        self.assertGreaterEqual(len(rep["spoof_details"]), 1)

    def test_T05_html_report_xss_escaped_and_zero_cdn(self) -> None:
        pdf = self.tmp / "xss.pdf"
        _make_pdf(pdf, ["Customer: <script>alert(1)</script> 1,250.50"])
        expect = self.tmp / "expect.json"
        expect.write_text(
            json.dumps([{"id": "x", "field": "<img src=x onerror=alert(1)>", "logical": "<script>alert(1)</script>"}]),
            encoding="utf-8",
        )
        out_html = self.tmp / "xss_report.html"
        proc = _run_cli(str(pdf), "--expect", str(expect), "--html", str(out_html))
        self.assertIn(proc.returncode, (0, 2), proc.stderr + proc.stdout)
        html_text = out_html.read_text(encoding="utf-8")
        self.assertIn("&lt;script&gt;alert(1)&lt;/script&gt;", html_text)
        self.assertNotIn("<script>", html_text.lower())
        self.assertNotIn("<img src=x", html_text.lower())
        self.assertIsNone(re.search(r"<(script|link)\b[^>]+https?://", html_text, re.IGNORECASE))

    def test_T06_batch_dir_mode_and_path_traversal_guard(self) -> None:
        batch = self.tmp / "invoices"
        batch.mkdir()
        _make_pdf(batch / "ok.pdf", ["Total: 1,250.50"])
        _make_pdf(batch / "bad.pdf", ["Total: 05.052,1"])
        manifest = batch / "manifest.json"
        manifest.write_text(
            json.dumps(
                [
                    {"pdf": "ok.pdf", "fields": [{"id": "a", "field": "Total", "logical": "1,250.50"}]},
                    {"pdf": "bad.pdf", "fields": [{"id": "a", "field": "Total", "logical": "1,250.50"}]},
                ]
            ),
            encoding="utf-8",
        )
        out_html = self.tmp / "batch.html"
        proc = _run_cli("--dir", str(batch), "--manifest", str(manifest), "--html", str(out_html))
        self.assertEqual(proc.returncode, 2, proc.stderr + proc.stdout)
        rep = json.loads(proc.stdout)
        self.assertEqual(rep["passed_pdfs"], 1)
        self.assertEqual(rep["failed_pdfs"], 1)
        self.assertTrue(out_html.exists())

        # Path traversal attempt MUST fail with exit 1
        evil_manifest = batch / "evil.json"
        evil_manifest.write_text(
            json.dumps([{"pdf": "../../outside.pdf", "fields": []}]),
            encoding="utf-8",
        )
        evil_proc = _run_cli("--dir", str(batch), "--manifest", str(evil_manifest))
        self.assertEqual(evil_proc.returncode, 1)
        self.assertIn("escapes --dir", evil_proc.stderr)

    def test_T07_static_zero_network_imports(self) -> None:
        tree = ast.parse(CLI_PATH.read_text(encoding="utf-8"))
        imported: set[str] = set()
        for node in ast.walk(tree):
            if isinstance(node, ast.Import):
                for alias in node.names:
                    imported.add(alias.name.split(".")[0])
            elif isinstance(node, ast.ImportFrom) and node.module:
                imported.add(node.module.split(".")[0])
        self.assertEqual(imported & FORBIDDEN_NET_MODULES, set())

    def test_T08_valid_pdfa3_embedded_ubl_xml_exit_0(self) -> None:
        pdf = self.tmp / "zatca_good.pdf"
        _make_pdf(
            pdf,
            [
                "Alnoor Trading LLC",
                "VAT ID: 300000000000003",
                "Invoice No: INV-2026-0042",
                "Date: 2026-12-27",
                "VAT (15%): 163.11 SAR",
                "Total: 1,250.50 SAR",
            ],
            embed_xml=("factur-x.xml", SAMPLE_UBL_XML.encode("utf-8")),
        )
        out_html = self.tmp / "zatca_good.html"
        proc = _run_cli(str(pdf), "--zatca", "--html", str(out_html))
        self.assertEqual(proc.returncode, 0, proc.stderr + proc.stdout)
        rep = json.loads(proc.stdout)
        self.assertTrue(rep["ok"])
        self.assertTrue(rep["zatca"]["zatca_xml_match"])
        self.assertEqual(rep["zatca"]["xml_file"], "factur-x.xml")
        self.assertIn("ZATCA Phase 2 Cross-Check", out_html.read_text(encoding="utf-8"))

    def test_T09_tampered_pdfa3_visual_vs_xml_mismatch_exit_3(self) -> None:
        # Case A: Visual total tampered to 9,999.00 while embedded XML says 1250.50
        pdf_tampered = self.tmp / "zatca_tampered.pdf"
        _make_pdf(
            pdf_tampered,
            [
                "Alnoor Trading LLC",
                "VAT ID: 300000000000003",
                "Invoice No: INV-2026-0042",
                "Date: 2026-12-27",
                "VAT (15%): 163.11 SAR",
                "Total: 9,999.00 SAR",
            ],
            embed_xml=("zatca.xml", SAMPLE_UBL_XML.encode("utf-8")),
        )
        proc = _run_cli(str(pdf_tampered), "--zatca")
        self.assertEqual(proc.returncode, 3, proc.stderr + proc.stdout)
        rep = json.loads(proc.stdout)
        self.assertEqual(rep["status"], "FAIL_ZATCA_MISMATCH")
        self.assertFalse(rep["zatca"]["zatca_xml_match"])
        mismatches = [c["field"] for c in rep["zatca"]["checks"] if c["status"] == "FAIL_ZATCA_MISMATCH"]
        self.assertIn("TaxInclusiveAmount", mismatches)

        # Case B: Visual total reversed as 05.052,1
        pdf_rev = self.tmp / "zatca_rev.pdf"
        _make_pdf(
            pdf_rev,
            [
                "Alnoor Trading LLC",
                "300000000000003",
                "INV-2026-0042",
                "2026-12-27",
                "163.11",
                "05.052,1",
            ],
            embed_xml=("zatca.xml", SAMPLE_UBL_XML.encode("utf-8")),
        )
        proc_rev = _run_cli(str(pdf_rev), "--zatca")
        self.assertEqual(proc_rev.returncode, 3)
        rep_rev = json.loads(proc_rev.stdout)
        amt_chk = [c for c in rep_rev["zatca"]["checks"] if c["field"] == "TaxInclusiveAmount"][0]
        self.assertEqual(amt_chk["status"], "FAIL_ZATCA_MISMATCH")
        self.assertEqual(amt_chk["reversed_hit"], "05.052,1")

    def test_T10_zatca_tlv_base64_qr_match_and_xml_conflict(self) -> None:
        pdf = self.tmp / "zatca_qr.pdf"
        _make_pdf(
            pdf,
            [
                "Alnoor Trading LLC",
                "300000000000003",
                "INV-2026-0042",
                "2026-12-27",
                "163.11",
                "1,250.50",
            ],
            embed_xml=("zatca.xml", SAMPLE_UBL_XML.encode("utf-8")),
        )
        good_qr = _encode_tlv(
            [
                (1, "Alnoor Trading LLC"),
                (2, "300000000000003"),
                (3, "2026-12-27T10:30:00Z"),
                (4, "1250.50"),
                (5, "163.11"),
            ]
        )
        proc_ok = _run_cli(str(pdf), "--zatca", "--qr", good_qr)
        self.assertEqual(proc_ok.returncode, 0, proc_ok.stderr + proc_ok.stdout)
        rep_ok = json.loads(proc_ok.stdout)
        self.assertTrue(rep_ok["zatca"]["zatca_qr_match"])
        self.assertEqual(rep_ok["zatca"]["qr_fields"]["VatID"], "300000000000003")

        # Conflicting QR total (999.00 vs XML 1250.50) must exit 3
        bad_qr = _encode_tlv(
            [
                (1, "Alnoor Trading LLC"),
                (2, "300000000000003"),
                (3, "2026-12-27T10:30:00Z"),
                (4, "999.00"),
                (5, "163.11"),
            ]
        )
        proc_bad = _run_cli(str(pdf), "--zatca", "--qr", bad_qr)
        self.assertEqual(proc_bad.returncode, 3)
        rep_bad = json.loads(proc_bad.stdout)
        sources = {c["source"] for c in rep_bad["zatca"]["checks"] if c["status"] == "FAIL_ZATCA_MISMATCH"}
        self.assertIn("xml_vs_qr", sources)

    def test_T11_xxe_xml_and_truncated_tlv_rejected_safely(self) -> None:
        xxe_xml = b'<?xml version="1.0"?><!DOCTYPE foo [<!ENTITY xxe SYSTEM "file:///etc/passwd">]><Invoice><ID>&xxe;</ID></Invoice>'
        pdf_xxe = self.tmp / "xxe.pdf"
        _make_pdf(pdf_xxe, ["Total: 1,250.50"], embed_xml=("evil.xml", xxe_xml))
        proc_xxe = _run_cli(str(pdf_xxe), "--zatca")
        self.assertEqual(proc_xxe.returncode, 3, proc_xxe.stderr + proc_xxe.stdout)
        rep_xxe = json.loads(proc_xxe.stdout)
        self.assertEqual(rep_xxe["status"], "FAIL_XML_UNSAFE")

        # Truncated TLV (tag 1, claims length 50, only 3 bytes follow)
        trunc_qr = base64.b64encode(bytes([1, 50, 65, 66, 67])).decode("ascii")
        pdf_plain = self.tmp / "plain.pdf"
        _make_pdf(pdf_plain, ["Total: 1,250.50"])
        proc_tlv = _run_cli(str(pdf_plain), "--qr", trunc_qr)
        self.assertEqual(proc_tlv.returncode, 3, proc_tlv.stderr + proc_tlv.stdout)
        rep_tlv = json.loads(proc_tlv.stdout)
        self.assertEqual(rep_tlv["status"], "FAIL_INVALID_TLV")

    def test_T12_breaker_edge_cases_digit_boundary_multi_xml_dup_tlv_bom(self) -> None:
        # 1. Substring false-pass guard: XML 1250.50 MUST NOT match visual 91250.50
        pdf_sub = self.tmp / "sub_bypass.pdf"
        _make_pdf(
            pdf_sub,
            [
                "Alnoor Trading LLC",
                "300000000000003",
                "INV-2026-0042",
                "2026-12-27",
                "163.11",
                "91250.50",
            ],
            embed_xml=("zatca.xml", SAMPLE_UBL_XML.encode("utf-8")),
        )
        proc_sub = _run_cli(str(pdf_sub), "--zatca")
        self.assertEqual(proc_sub.returncode, 3, proc_sub.stderr + proc_sub.stdout)
        rep_sub = json.loads(proc_sub.stdout)
        mismatches = [c["field"] for c in rep_sub["zatca"]["checks"] if c["status"] == "FAIL_ZATCA_MISMATCH"]
        self.assertIn("TaxInclusiveAmount", mismatches)

        # 2. Multi-XML smuggling: two UBL invoice attachments MUST fail with FAIL_ZATCA_AMBIGUOUS_XML
        pdf_multi = self.tmp / "multi_xml.pdf"
        doc = fitz.open()
        page = doc.new_page(width=595, height=842)
        page.insert_text((50, 70), "Alnoor Trading LLC 300000000000003 INV-2026-0042 2026-12-27 163.11 1,250.50", fontsize=11)
        doc.embfile_add("invoice1.xml", SAMPLE_UBL_XML.encode("utf-8"))
        doc.embfile_add("invoice2.xml", SAMPLE_UBL_XML.replace("1250.50", "9999.00").encode("utf-8"))
        doc.save(str(pdf_multi))
        doc.close()
        proc_multi = _run_cli(str(pdf_multi), "--zatca")
        self.assertEqual(proc_multi.returncode, 3)
        self.assertEqual(json.loads(proc_multi.stdout)["status"], "FAIL_ZATCA_AMBIGUOUS_XML")

        # 3. Duplicate TLV tag 4 MUST fail with FAIL_INVALID_TLV
        dup_qr = _encode_tlv([(1, "Alnoor"), (4, "1250.50"), (4, "9999.00")])
        proc_dup = _run_cli(str(pdf_sub), "--qr", dup_qr)
        self.assertEqual(proc_dup.returncode, 3)
        self.assertEqual(json.loads(proc_dup.stdout)["status"], "FAIL_INVALID_TLV")

        # 4. UTF-8 BOM embedded XML (common in .NET Saudi ERPs) MUST pass cleanly
        pdf_bom = self.tmp / "bom_xml.pdf"
        _make_pdf(
            pdf_bom,
            [
                "Alnoor Trading LLC",
                "300000000000003",
                "INV-2026-0042",
                "2026-12-27",
                "163.11",
                "1,250.50",
            ],
            embed_xml=("zatca_bom.xml", b"\xef\xbb\xbf" + SAMPLE_UBL_XML.encode("utf-8")),
        )
        proc_bom = _run_cli(str(pdf_bom), "--zatca")
        self.assertEqual(proc_bom.returncode, 0, proc_bom.stderr + proc_bom.stdout)

    def test_T13_phase2_binary_tlv_utf16_xml_and_tampered_arabic_seller(self) -> None:
        # 1. UTF-16LE BOM embedded XML MUST parse and pass cleanly
        pdf_u16 = self.tmp / "u16_xml.pdf"
        _make_pdf(
            pdf_u16,
            [
                "Alnoor Trading LLC",
                "300000000000003",
                "INV-2026-0042",
                "2026-12-27",
                "163.11",
                "1,250.50",
            ],
            embed_xml=("zatca_u16.xml", SAMPLE_UBL_XML.encode("utf-16")),
        )
        # 2. ZATCA Phase 2 TLV with raw binary Tag 8 (ECDSA pubkey) & Tag 9 (stamp sig) MUST decode without UTF-8 crash
        buf = bytearray()
        for t, v in [
            (1, b"Alnoor Trading LLC"),
            (2, b"300000000000003"),
            (3, b"2026-12-27T10:30:00Z"),
            (4, b"1250.50"),
            (5, b"163.11"),
            (6, b"YWJjMTIz"),
            (7, b"c2lnNDU2"),
            (8, bytes([0x30, 0x56, 0xFF, 0xFE, 0x80, 0x99])),  # non-UTF8 raw DER pubkey bytes
            (9, bytes([0x30, 0x44, 0xDE, 0xAD, 0xBE, 0xEF])),  # non-UTF8 raw ECDSA stamp bytes
        ]:
            buf.append(t)
            buf.append(len(v))
            buf.extend(v)
        p2_qr = base64.b64encode(bytes(buf)).decode("ascii")
        proc = _run_cli(str(pdf_u16), "--zatca", "--qr", p2_qr)
        self.assertEqual(proc.returncode, 0, proc.stderr + proc.stdout)
        rep = json.loads(proc.stdout)
        self.assertEqual(rep["zatca"]["qr_phase"], "phase2")
        self.assertIn("PublicKey", rep["zatca"]["qr_fields"])

        # 3. Tampered Arabic SellerName MUST still fail exit 3
        ar_xml = SAMPLE_UBL_XML.replace("Alnoor Trading LLC", "شركة بيان للأنظمة")
        pdf_fake = self.tmp / "fake_seller.pdf"
        _make_pdf(
            pdf_fake,
            [
                "شركة وهمية أخرى",
                "300000000000003",
                "INV-2026-0042",
                "2026-12-27",
                "163.11",
                "1,250.50",
            ],
            embed_xml=("zatca.xml", ar_xml.encode("utf-8")),
        )
        proc_fake = _run_cli(str(pdf_fake), "--zatca")
        self.assertEqual(proc_fake.returncode, 3)
        rep_fake = json.loads(proc_fake.stdout)
        mismatches = [c["field"] for c in rep_fake["zatca"]["checks"] if c["status"] == "FAIL_ZATCA_MISMATCH"]
        self.assertIn("SellerName", mismatches)

    def test_T14_adversarial_torture_suite_corrupt_encrypted_scanned_multipage_anagram_dos(self) -> None:
        exp = self.tmp / "exp.json"
        exp.write_text(json.dumps([{"id": "a", "field": "Total", "logical": "1,250.50"}]), encoding="utf-8")

        # A1: 0-byte & garbage corrupt PDFs -> exit 1, zero unhandled traceback
        for name, data in [("empty.pdf", b""), ("garbage.pdf", b"NOT A PDF %%%% \x00\xff")]:
            p = self.tmp / name
            p.write_bytes(data)
            proc = _run_cli(str(p), "--expect", str(exp))
            self.assertEqual(proc.returncode, 1)
            self.assertNotIn("Traceback", proc.stderr)

        # A2: Encrypted password-protected PDF -> exit 1, zero unhandled traceback
        enc_pdf = self.tmp / "encrypted.pdf"
        doc = fitz.open()
        pg = doc.new_page()
        pg.insert_text((50, 70), "Total: 1,250.50")
        doc.save(str(enc_pdf), encryption=fitz.PDF_ENCRYPT_AES_256, user_pw="secret", owner_pw="owner")
        doc.close()
        proc_enc = _run_cli(str(enc_pdf), "--expect", str(exp))
        self.assertIn(proc_enc.returncode, (1, 2), proc_enc.stderr)
        self.assertNotIn("Traceback", proc_enc.stderr)

        # A3: Scanned image-only PDF (0 text layer) -> MUST NOT false-pass (exit 2, FAIL_MISSING)
        img_pdf = self.tmp / "scanned.pdf"
        doc = fitz.open()
        doc.new_page(width=595, height=842)
        doc.save(str(img_pdf))
        doc.close()
        proc_img = _run_cli(str(img_pdf), "--expect", str(exp))
        self.assertEqual(proc_img.returncode, 2)
        self.assertEqual(json.loads(proc_img.stdout)["verdicts"][0]["status"], "FAIL_MISSING")

        # A4: 20-page PDF with Total on page 20 AND hidden U+202E spoof on page 17 -> exit 3
        mp_pdf = self.tmp / "multipage_20.pdf"
        doc = fitz.open()
        font_kw = {"fontname": "tahoma", "fontfile": str(TAHOMA_TTF)} if TAHOMA_TTF.exists() else {}
        for idx in range(1, 21):
            pg = doc.new_page()
            if idx == 17:
                pg.insert_text((50, 70), "Note: \u202Ehidden", fontsize=11, **font_kw)
            elif idx == 20:
                pg.insert_text((50, 70), "Total: 1,250.50", fontsize=11, **font_kw)
            else:
                pg.insert_text((50, 70), f"Page {idx} line item", fontsize=11, **font_kw)
        doc.save(str(mp_pdf))
        doc.close()
        proc_mp = _run_cli(str(mp_pdf), "--expect", str(exp))
        self.assertEqual(proc_mp.returncode, 3)
        rep_mp = json.loads(proc_mp.stdout)
        self.assertEqual(rep_mp["passed_fields"], 1)
        self.assertIn("U+202E", rep_mp["spoof_controls_detected"])

        # A5: Arabic-Indic (١٦٣٫١١ -> 163.11) & Persian (۱۲۵۰.۵۰ -> 1250.50) digits matching XML -> exit 0
        ar_dig_pdf = self.tmp / "arabic_indic.pdf"
        _make_pdf(
            ar_dig_pdf,
            [
                "Alnoor Trading LLC",
                "300000000000003",
                "INV-2026-0042",
                "2026-12-27",
                "١٦٣٫١١",
                "۱۲۵۰.۵۰",
            ],
            embed_xml=("zatca.xml", SAMPLE_UBL_XML.encode("utf-8")),
        )
        proc_ar = _run_cli(str(ar_dig_pdf), "--zatca")
        self.assertEqual(proc_ar.returncode, 0, proc_ar.stderr + proc_ar.stdout)

        # A6: Arabic Anagram SellerName attack ("كرشة نابي" vs XML "شركة بيان") -> MUST fail exit 3
        anagram_xml = SAMPLE_UBL_XML.replace("Alnoor Trading LLC", "شركة بيان")
        pdf_ana = self.tmp / "anagram_attack.pdf"
        _make_pdf(
            pdf_ana,
            [
                "كرشة نابي",
                "300000000000003",
                "INV-2026-0042",
                "2026-12-27",
                "163.11",
                "1,250.50",
            ],
            embed_xml=("zatca.xml", anagram_xml.encode("utf-8")),
        )
        proc_ana = _run_cli(str(pdf_ana), "--zatca")
        self.assertEqual(proc_ana.returncode, 3, proc_ana.stderr + proc_ana.stdout)
        mismatches = [c["field"] for c in json.loads(proc_ana.stdout)["zatca"]["checks"] if c["status"] == "FAIL_ZATCA_MISMATCH"]
        self.assertIn("SellerName", mismatches)

        # A7: Oversized >5MB XML DoS -> rejected BEFORE XML parsing with FAIL_XML_UNSAFE
        dos_pdf = self.tmp / "dos_xml.pdf"
        _make_pdf(dos_pdf, ["Total: 1,250.50"], embed_xml=("huge.xml", b"<Invoice>" + (b"A" * (5 * 1024 * 1024 + 64)) + b"</Invoice>"))
        proc_dos = _run_cli(str(dos_pdf), "--zatca")
        self.assertEqual(proc_dos.returncode, 3)
        self.assertEqual(json.loads(proc_dos.stdout)["status"], "FAIL_XML_UNSAFE")

        # A8: Corrupted binary garbage disguised as zatca.xml -> clean exit 3, zero crash
        bin_pdf = self.tmp / "bin_xml.pdf"
        _make_pdf(bin_pdf, ["Total: 1,250.50"], embed_xml=("zatca.xml", b"\x89PNG\r\n\x1a\n\xff\xfe\x00\x01"))
        proc_bin = _run_cli(str(bin_pdf), "--zatca")
        self.assertEqual(proc_bin.returncode, 3)
        self.assertNotIn("Traceback", proc_bin.stderr)


if __name__ == "__main__":
    unittest.main(verbosity=2)
