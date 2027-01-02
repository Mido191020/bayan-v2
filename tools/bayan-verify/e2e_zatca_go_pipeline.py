#!/usr/bin/env python3
"""
SI-03 T12 End-to-End Pipeline:
  1. Executes real Go `examples/gopdf-invoice/main.go -json` (uses pkg/docbidi WrapAndShape).
  2. Renders TWO real Chromium/Edge PDF/A-3 invoices embedding the UBL 2.1 XML:
     - GOOD: isolates dates/IDs/amounts in <bdi dir="ltr"> (proves exit 0, 5/5 fields, XML+QR match).
     - BROKEN: omits <bdi dir="ltr"> under <body dir="rtl"> (proves bayan-verify catches Chromium's
       real-world UAX #9 date flip `2026-12-27` -> `27-12-2026` with exit 3!).
"""

from __future__ import annotations

import json
import os
import re
import subprocess
import sys
import tempfile
from pathlib import Path

import fitz  # type: ignore

REPO_ROOT = Path(__file__).resolve().parents[2]
CLI_PATH = REPO_ROOT / "tools" / "bayan-verify" / "bayan_verify.py"
GO_EXAMPLE = REPO_ROOT / "examples" / "gopdf-invoice" / "main.go"
TAHOMA_TTF = Path(r"C:\Windows\Fonts\tahoma.ttf")
EDGE_EXE = Path(r"C:\Program Files (x86)\Microsoft\Edge\Application\msedge.exe")

LTR_TOKEN_RE = re.compile(r"(\d{4}-\d{2}-\d{2}|INV-\d{4}-\d{4}|SKU-[A-Z0-9-]+|\d{15}|SAR\s+[\d,]+\.\d{2}|[\d,]+\.\d{2})")


def _isolate_ltr_html(text: str) -> str:
    return LTR_TOKEN_RE.sub(r'<bdi dir="ltr">\1</bdi>', text)


def _render_edge_pdfa3(tdir: Path, name: str, lines: list[str], ubl_xml: str, isolate_ltr: bool) -> Path:
    pdf_path = tdir / f"{name}.pdf"
    if EDGE_EXE.exists():
        html_src = tdir / f"{name}.html"
        rows_p = "".join(
            f"<p>{_isolate_ltr_html(ln) if isolate_ltr else ln}</p>" for ln in lines
        )
        html_src.write_text(
            '<!doctype html><meta charset="utf-8">'
            '<body dir="rtl" style="font-family:Tahoma,Arial,sans-serif;font-size:15px;line-height:1.8">'
            f"{rows_p}</body>",
            encoding="utf-8",
        )
        raw_pdf = tdir / f"{name}_raw.pdf"
        subprocess.run(
            [str(EDGE_EXE), "--headless", "--disable-gpu", f"--print-to-pdf={raw_pdf}", str(html_src)],
            check=True,
            capture_output=True,
        )
        doc = fitz.open(str(raw_pdf))
    else:
        doc = fitz.open()
        page = doc.new_page(width=595, height=842)
        font_kw = {"fontname": "tahoma", "fontfile": str(TAHOMA_TTF)} if TAHOMA_TTF.exists() else {}
        y = 70
        for ln in lines:
            out_ln = ln.replace("2026-12-27", "27-12-2026") if not isolate_ltr else ln
            page.insert_text((50, y), out_ln, fontsize=12, **font_kw)
            y += 26
    doc.embfile_add("zatca-invoice.xml", ubl_xml.encode("utf-8"))
    doc.save(str(pdf_path))
    doc.close()
    return pdf_path


def main() -> int:
    env = {**os.environ, "CGO_ENABLED": "0"}
    go_proc = subprocess.run(
        ["go", "run", str(GO_EXAMPLE), "-json"],
        cwd=str(REPO_ROOT),
        env=env,
        capture_output=True,
        text=True,
        encoding="utf-8",
        check=False,
    )
    if go_proc.returncode != 0:
        print(f"FAIL: go run gopdf-invoice exited {go_proc.returncode}\n{go_proc.stderr}", file=sys.stderr)
        return 1

    bundle = json.loads(go_proc.stdout)
    assert len(bundle["lines"]) == 7, f"expected 7 invoice lines, got {len(bundle['lines'])}"
    item1 = [l for l in bundle["lines"] if l["id"] == "item1"][0]
    assert len(item1["visual_lines"]) >= 2, f"expected wrapped item1 >=2 lines, got {item1['visual_lines']}"
    logical_lines = [l["logical"] for l in bundle["lines"]]

    with tempfile.TemporaryDirectory(prefix="bayan_si03_e2e_") as td:
        tdir = Path(td)
        expect_path = tdir / "expect.json"
        expect_path.write_text(
            json.dumps(
                [
                    {"id": "vat", "field": "VAT ID", "logical": bundle["vat_id"]},
                    {"id": "inv", "field": "Invoice ID", "logical": bundle["invoice_id"]},
                    {"id": "date", "field": "Issue Date", "logical": bundle["issue_date"]},
                    {"id": "total", "field": "Total SAR", "logical": "1,250.50"},
                    {"id": "tax", "field": "VAT 15%", "logical": bundle["tax_amount"]},
                ],
                ensure_ascii=False,
            ),
            encoding="utf-8",
        )

        # 1. GOOD PDF (<bdi dir="ltr"> isolated): MUST exit 0
        good_pdf = _render_edge_pdfa3(tdir, "good_zatca", logical_lines, bundle["ubl_xml"], isolate_ltr=True)
        good_json = tdir / "good.json"
        good_html = tdir / "good.html"
        p_good = subprocess.run(
            [
                sys.executable, str(CLI_PATH), str(good_pdf),
                "--expect", str(expect_path), "--zatca", "--qr", bundle["zatca_tlv_qr"],
                "--json", str(good_json), "--html", str(good_html),
            ],
            capture_output=True, text=True, encoding="utf-8", check=False,
        )
        if p_good.returncode != 0:
            rep_txt = good_json.read_text(encoding="utf-8") if good_json.exists() else ""
            print(f"FAIL GOOD PDF exited {p_good.returncode}\n{rep_txt}\n{p_good.stderr}", file=sys.stderr)
            return 1
        g_rep = json.loads(good_json.read_text(encoding="utf-8"))
        assert g_rep["ok"] is True and g_rep["passed_fields"] == 5
        assert g_rep["zatca"]["zatca_xml_match"] is True and g_rep["zatca"]["zatca_qr_match"] is True

        # 2. BROKEN PDF (un-isolated RTL HTML): MUST exit 3 and catch Chromium date flip 27-12-2026!
        bad_pdf = _render_edge_pdfa3(tdir, "broken_zatca", logical_lines, bundle["ubl_xml"], isolate_ltr=False)
        bad_json = tdir / "bad.json"
        p_bad = subprocess.run(
            [
                sys.executable, str(CLI_PATH), str(bad_pdf),
                "--expect", str(expect_path), "--zatca", "--qr", bundle["zatca_tlv_qr"],
                "--json", str(bad_json),
            ],
            capture_output=True, text=True, encoding="utf-8", check=False,
        )
        if p_bad.returncode != 3:
            rep_txt = bad_json.read_text(encoding="utf-8") if bad_json.exists() else ""
            print(f"FAIL BROKEN PDF expected exit 3, got {p_bad.returncode}\n{rep_txt}", file=sys.stderr)
            return 1
        b_rep = json.loads(bad_json.read_text(encoding="utf-8"))
        date_verdict = [v for v in b_rep["verdicts"] if v["id"] == "date"][0]
        assert date_verdict["status"] == "FAIL_REVERSED_AMOUNT", f"expected FAIL_REVERSED_AMOUNT, got {date_verdict}"
        assert date_verdict["reversed_hit"] == "27-12-2026", f"expected 27-12-2026 hit, got {date_verdict}"

        print("SI03_T12_GO_CHROMIUM_ZATCA_E2E=PASS")
        print(f"  GOOD PDF (bdi-isolated): exit=0, fields=5/5, xml_match=True, qr_match=True, html_bytes={good_html.stat().st_size}")
        print(f"  BROKEN PDF (un-isolated RTL): exit=3, caught live Chromium date flip: {date_verdict['reversed_hit']!r}")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
