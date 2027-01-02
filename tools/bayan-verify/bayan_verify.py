#!/usr/bin/env python3
"""
Bayan Verify (SI-01 + SI-02) — Offline 2-Extractor Arabic PDF / Saudi ZATCA Phase 2 Verifier.

Verifies generated PDFs locally (zero network calls) using two independent extractors
(PyMuPDF + pdfplumber), raw PDF stream inspection (/ActualText + BiDi spoof scan),
and optional ZATCA Phase 2 PDF/A-3 embedded UBL 2.1 XML + TLV Base64 QR cross-checking.

Exit codes:
  0 = All expected fields (and ZATCA cross-checks if enabled) PASS with zero security violations
  1 = CLI usage, file I/O, JSON, or path-traversal error
  2 = RTL / Arabic rendering regression (reversed numbers, Presentation Forms only, missing, disagreement)
  3 = Security / integrity violation (BiDi spoof controls, ZATCA visual-vs-XML/QR mismatch, unsafe XML, invalid TLV)
"""

from __future__ import annotations

import argparse
import base64
import binascii
import html
import json
import re
import sys
import unicodedata
import xml.etree.ElementTree as ET
from dataclasses import asdict, dataclass
from decimal import Decimal, InvalidOperation
from pathlib import Path
from typing import Any, Dict, List, Optional, Tuple

if hasattr(sys.stdout, "reconfigure"):
    sys.stdout.reconfigure(encoding="utf-8", errors="replace")
if hasattr(sys.stderr, "reconfigure"):
    sys.stderr.reconfigure(encoding="utf-8", errors="replace")

# BiDi override / isolate / directional mark controls (Trojan Source & amount spoofing)
SPOOF_CONTROLS_RE = re.compile(r"[\u202A-\u202E\u2066-\u2069\u061C\u200E\u200F]")
PRES_FORMS_RE = re.compile(r"[\uFB50-\uFDFF\uFE70-\uFEFF]")
UNSAFE_XML_RE = re.compile(r"<!\s*(DOCTYPE|ENTITY)\b", re.IGNORECASE)
ARABIC_INDIC_MAP = str.maketrans("٠١٢٣٤٥٦٧٨٩٫٬", "0123456789.,")
PERSIAN_DIGIT_MAP = str.maketrans("۰۱۲۳۴۵۶۷۸۹٫٬", "0123456789.,")

# Strictly whitelisted benign TTF /ToUnicode CMap glyph aliases
# (e.g., Windows Tahoma.ttf maps U+002D '-' -> U+00AD and U+0020 ' ' -> U+00A0).
CMAP_ALIAS_MAP = str.maketrans({"\u00AD": "-", "\u00A0": " "})

MAX_XML_BYTES = 5 * 1024 * 1024  # 5 MB cap against DoS
MAX_TLV_TAGS = 16

ZATCA_TLV_TAGS = {
    1: "SellerName",
    2: "VatID",
    3: "Timestamp",
    4: "TaxInclusiveAmount",
    5: "TaxAmount",
}
ZATCA_PHASE2_TLV_TAGS = {
    6: "XmlHash",
    7: "Signature",
    8: "PublicKey",
    9: "StampSignature",
}
ARABIC_CHAR_RE = re.compile(r"[\u0600-\u06FF\u0750-\u077F\u08A0-\u08FF]")
WORD_TOKEN_RE = re.compile(r"[\w\u0600-\u06FF\uFB50-\uFDFF\uFE70-\uFEFF]+")


@dataclass
class FieldVerdict:
    id: str
    field: str
    expected: str
    status: str  # PASS | FAIL_REVERSED_AMOUNT | FAIL_PRESENTATION_FORMS_ONLY | FAIL_EXTRACTOR_DISAGREEMENT | FAIL_MISSING
    fitz_found: bool
    pdfplumber_found: bool
    cmap_alias_applied: bool = False
    reversed_hit: Optional[str] = None
    note: str = ""


def _scan_spoofs(text: str, source: str) -> List[Dict[str, Any]]:
    hits: List[Dict[str, Any]] = []
    for m in SPOOF_CONTROLS_RE.finditer(text):
        ch = m.group(0)
        hits.append(
            {
                "codepoint": f"U+{ord(ch):04X}",
                "name": unicodedata.name(ch, "BIDI_CONTROL"),
                "offset": m.start(),
                "extractor": source,
            }
        )
    return hits


def extract_with_fitz(pdf_path: Path, extract_xml: bool = False) -> Dict[str, Any]:
    import fitz  # type: ignore

    doc = fitz.open(str(pdf_path))
    pages_text: List[str] = []
    has_actual_text = False
    embedded_xmls: List[Tuple[str, bytes]] = []
    for page in doc:
        pages_text.append(page.get_text("text") or "")
        for xref in page.get_contents():
            raw = doc.xref_stream(xref)
            if raw and b"/ActualText" in raw:
                has_actual_text = True
    if extract_xml:
        for name in doc.embfile_names():
            raw_bytes = doc.embfile_get(name)
            stripped = raw_bytes.lstrip(b"\xef\xbb\xbf \t\r\n")
            is_utf16_xml = raw_bytes.startswith((b"\xff\xfe<\x00", b"\xfe\xff\x00<"))
            if name.lower().endswith(".xml") or stripped.startswith(b"<") or is_utf16_xml:
                embedded_xmls.append((name, raw_bytes))
    doc.close()
    full_text = "\n".join(pages_text)
    return {
        "text": full_text,
        "has_actual_text": has_actual_text,
        "has_pres_forms": bool(PRES_FORMS_RE.search(full_text)),
        "spoofs": _scan_spoofs(full_text, "pymupdf"),
        "embedded_xmls": embedded_xmls,
    }


def extract_with_pdfplumber(pdf_path: Path) -> Dict[str, Any]:
    import pdfplumber  # type: ignore

    pages_text: List[str] = []
    with pdfplumber.open(str(pdf_path)) as pdf:
        for page in pdf.pages:
            pages_text.append(page.extract_text() or "")
    full_text = "\n".join(pages_text)
    return {
        "text": full_text,
        "has_pres_forms": bool(PRES_FORMS_RE.search(full_text)),
        "spoofs": _scan_spoofs(full_text, "pdfplumber"),
    }


def reversed_variants(expected: str) -> List[str]:
    """Generate exact reversed / separator-swapped / RTL-flipped-date failure signatures."""
    s = expected.strip()
    if len(s) < 2:
        return []
    candidates = {s[::-1]}
    # Real-world Chromium/wkhtmltopdf RTL bug: UAX #9 ES hyphen splits YYYY-MM-DD into DD-MM-YYYY
    iso_m = re.fullmatch(r"(\d{4})-(\d{2})-(\d{2})", s)
    if iso_m:
        candidates.add(f"{iso_m.group(3)}-{iso_m.group(2)}-{iso_m.group(1)}")
    swapped = s[::-1].replace("\u066C", "\x00").replace("\u066B", "\u066C").replace("\x00", "\u066B")
    candidates.add(swapped)
    norm = s.translate(ARABIC_INDIC_MAP).translate(PERSIAN_DIGIT_MAP)
    if norm != s:
        candidates.add(norm[::-1])
    candidates.discard(s)
    return sorted(c for c in candidates if len(c) >= 2)


def _bounded_match(haystack: str, needle: str) -> bool:
    """Exact match with digit-boundary guard when needle starts or ends with a digit."""
    if not needle:
        return True
    prefix = r"(?<!\d)" if needle[0].isdigit() else ""
    suffix = r"(?!\d)" if needle[-1].isdigit() else ""
    if prefix or suffix:
        return re.search(f"{prefix}{re.escape(needle)}{suffix}", haystack) is not None
    return needle in haystack


def contains_exact(haystack: str, needle: str) -> bool:
    return _bounded_match(haystack, needle)


def contains_cmap_aliased(haystack: str, needle: str) -> bool:
    return _bounded_match(haystack.translate(CMAP_ALIAS_MAP), needle)


def contains_pres_form_normalized(haystack: str, needle: str) -> bool:
    if contains_exact(haystack, needle):
        return False
    nfkc_h = unicodedata.normalize("NFKC", haystack)
    nfkc_n = unicodedata.normalize("NFKC", needle)
    return (nfkc_n in nfkc_h) or (nfkc_n[::-1] in nfkc_h)


def _local_tag(tag: str) -> str:
    return tag.rsplit("}", 1)[-1] if "}" in tag else tag


def _find_child_text(elem: ET.Element, path: Tuple[str, ...]) -> Optional[str]:
    cur: Optional[ET.Element] = elem
    for seg in path:
        if cur is None:
            return None
        nxt = None
        for child in cur:
            if _local_tag(child.tag) == seg:
                nxt = child
                break
        cur = nxt
    if cur is None or cur.text is None:
        return None
    val = cur.text.strip()
    return val if val else None


def parse_ubl_xml_safe(xml_bytes: bytes) -> Tuple[Optional[Dict[str, str]], Optional[str], Optional[str]]:
    """
    Safely parse ZATCA UBL 2.1 XML bytes with XXE / Billion-Laughs guards.
    Returns (fields_dict, error_code, error_message).
    """
    if len(xml_bytes) > MAX_XML_BYTES:
        return None, "FAIL_XML_UNSAFE", f"Embedded XML exceeds {MAX_XML_BYTES} bytes cap"
    try:
        if xml_bytes.startswith((b"\xff\xfe", b"\xfe\xff")):
            text = xml_bytes.decode("utf-16")
        else:
            text = xml_bytes.decode("utf-8-sig")
    except UnicodeDecodeError:
        return None, "FAIL_XML_UNSAFE", "Embedded XML is not valid UTF-8/UTF-16"

    if UNSAFE_XML_RE.search(text):
        return None, "FAIL_XML_UNSAFE", "Rejected unsafe XML containing DOCTYPE or ENTITY declaration (XXE guard)"

    try:
        root = ET.fromstring(text)
    except ET.ParseError as exc:
        return None, "FAIL_XML_INVALID", f"Malformed embedded XML: {exc}"

    fields: Dict[str, str] = {}
    mappings = {
        "InvoiceID": ("ID",),
        "IssueDate": ("IssueDate",),
        "SellerName": ("AccountingSupplierParty", "Party", "PartyLegalEntity", "RegistrationName"),
        "VatID": ("AccountingSupplierParty", "Party", "PartyTaxScheme", "CompanyID"),
        "TaxAmount": ("TaxTotal", "TaxAmount"),
        "TaxInclusiveAmount": ("LegalMonetaryTotal", "TaxInclusiveAmount"),
    }
    for key, path in mappings.items():
        val = _find_child_text(root, path)
        if val is not None:
            fields[key] = val

    if not fields:
        return None, "FAIL_XML_INVALID", "Embedded XML contains no recognizable ZATCA UBL 2.1 invoice fields"
    return fields, None, None


def decode_zatca_tlv(b64_payload: str) -> Tuple[Optional[Dict[str, str]], Optional[str], Optional[str]]:
    """
    Decode ZATCA Phase 1/2 TLV Base64 QR payload (Tags 1..5+) with strict bounds checks.
    Returns (fields_dict, error_code, error_message).
    """
    cleaned = "".join(b64_payload.strip().split())
    if not cleaned:
        return None, "FAIL_INVALID_TLV", "Empty ZATCA QR Base64 payload"
    try:
        raw = base64.b64decode(cleaned, validate=True)
    except (binascii.Error, ValueError) as exc:
        return None, "FAIL_INVALID_TLV", f"Invalid Base64 in ZATCA QR: {exc}"

    if len(raw) < 3:
        return None, "FAIL_INVALID_TLV", "Truncated TLV payload"

    offset = 0
    tag_count = 0
    seen_tags: set[int] = set()
    decoded: Dict[str, str] = {}
    while offset < len(raw):
        tag_count += 1
        if tag_count > MAX_TLV_TAGS:
            return None, "FAIL_INVALID_TLV", f"TLV tag count exceeds cap ({MAX_TLV_TAGS})"
        if offset + 2 > len(raw):
            return None, "FAIL_INVALID_TLV", f"Truncated TLV header at byte {offset}"
        tag = raw[offset]
        length = raw[offset + 1]
        offset += 2
        if tag == 0:
            return None, "FAIL_INVALID_TLV", "Invalid TLV tag 0"
        if tag in seen_tags:
            return None, "FAIL_INVALID_TLV", f"Duplicate TLV tag {tag} detected"
        seen_tags.add(tag)
        if offset + length > len(raw):
            return None, "FAIL_INVALID_TLV", f"Truncated TLV value for tag {tag}: need {length} bytes, have {len(raw) - offset}"
        val_bytes = raw[offset : offset + length]
        offset += length
        if tag in ZATCA_TLV_TAGS:
            try:
                decoded[ZATCA_TLV_TAGS[tag]] = val_bytes.decode("utf-8").strip()
            except UnicodeDecodeError:
                return None, "FAIL_INVALID_TLV", f"TLV tag {tag} is not valid UTF-8"
        elif tag in ZATCA_PHASE2_TLV_TAGS:
            # Phase 2 Tags 6-7 are ASCII/UTF-8 base64; Tags 8-9 may be raw binary ECDSA key/stamp bytes.
            try:
                decoded[ZATCA_PHASE2_TLV_TAGS[tag]] = val_bytes.decode("utf-8").strip()
            except UnicodeDecodeError:
                decoded[ZATCA_PHASE2_TLV_TAGS[tag]] = base64.b64encode(val_bytes).decode("ascii")

    if not any(k in decoded for k in ZATCA_TLV_TAGS.values()):
        return None, "FAIL_INVALID_TLV", "No ZATCA Tags 1..5 found in TLV payload"
    return decoded, None, None


def _numeric_visual_candidates(val: str) -> List[str]:
    """Generate acceptable visual renderings of a numeric ZATCA amount (e.g., 1250.50 -> 1,250.50)."""
    out = [val]
    try:
        d = Decimal(val.replace(",", ""))
    except InvalidOperation:
        return out
    for fmt in (f"{d:,.2f}", f"{d:.2f}", f"{d:,f}".rstrip("0").rstrip(".")):
        if fmt and fmt not in out:
            out.append(fmt)
    return out


def _normalize_arabic_ligature_order(s: str) -> str:
    """Normalize NFKC Presentation Forms, Tahoma Farsi-Yeh (U+FBFF->U+06CC), and Alef variants for SellerName matching."""
    nfkc = unicodedata.normalize("NFKC", s).translate(CMAP_ALIAS_MAP)
    return (
        nfkc.replace("أ", "ا")
        .replace("إ", "ا")
        .replace("آ", "ا")
        .replace("\u06CC", "\u064A")  # Tahoma medial Yeh glyph maps to Farsi Yeh U+06CC
        .replace("\u06A9", "\u0643")  # Keheh U+06A9 -> Arabic Kaf U+0643
    )


def _lam_alef_variants(tok: str) -> set[str]:
    """Return exact token + specific Chromium Lam-Alef transposition (للا <-> لال), never arbitrary anagrams."""
    variants = {tok}
    if "للا" in tok:
        variants.add(tok.replace("للا", "لال"))
    if "لال" in tok:
        variants.add(tok.replace("لال", "للا"))
    return variants


def _token_bag_matches(text_haystack: str, expected_name: str) -> bool:
    """Verify every word token of a bilingual Arabic/English SellerName appears in PDF text (anti-anagram)."""
    exp_tokens = WORD_TOKEN_RE.findall(_normalize_arabic_ligature_order(expected_name))
    if not exp_tokens:
        return False
    norm_h = _normalize_arabic_ligature_order(text_haystack)
    h_tokens = WORD_TOKEN_RE.findall(norm_h)
    h_token_set = set(h_tokens)
    h_rev_set = {t[::-1] for t in h_tokens}
    for tok in exp_tokens:
        if any((v in h_token_set or v in h_rev_set) for v in _lam_alef_variants(tok)):
            continue
        return False
    return True


def _visual_matches_zatca_field(field_name: str, expected: str, fitz_text: str, plumber_text: str) -> Tuple[bool, Optional[str]]:
    """
    Verify that a ZATCA XML/QR value is visibly present in BOTH PDF extractors.
    Returns (matched, reversed_hit).
    """
    if field_name in ZATCA_PHASE2_TLV_TAGS.values():
        # Cryptographic hash/signature/public-key tags live in QR/XML only, never printed as text
        return True, None

    candidates = [expected]
    if field_name in ("TaxInclusiveAmount", "TaxAmount"):
        candidates = _numeric_visual_candidates(expected)
    elif field_name == "Timestamp" and len(expected) >= 10:
        # Visual invoice usually displays the YYYY-MM-DD date part of ISO timestamp
        candidates = [expected, expected[:10]]

    # Normalize Arabic-Indic / Persian digits in a secondary view ONLY for numeric amounts
    fitz_norm = fitz_text.translate(CMAP_ALIAS_MAP)
    plumber_norm = plumber_text.translate(CMAP_ALIAS_MAP)
    fitz_num = fitz_norm.translate(ARABIC_INDIC_MAP).translate(PERSIAN_DIGIT_MAP)
    plumber_num = plumber_norm.translate(ARABIC_INDIC_MAP).translate(PERSIAN_DIGIT_MAP)

    for cand in candidates:
        if field_name in ("TaxInclusiveAmount", "TaxAmount"):
            if _bounded_match(fitz_num, cand) and _bounded_match(plumber_num, cand):
                return True, None
        elif field_name == "VatID":
            if _bounded_match(fitz_norm, cand) and _bounded_match(plumber_norm, cand):
                return True, None
        else:
            if _bounded_match(fitz_norm, cand) and _bounded_match(plumber_norm, cand):
                return True, None

    # Real-world bilingual Arabic SellerName fallback: Chromium/pdfplumber extract RTL spans
    # in visual order or Presentation Forms while preserving every word token.
    if field_name == "SellerName" and ARABIC_CHAR_RE.search(expected):
        if _token_bag_matches(fitz_norm, expected) and _token_bag_matches(plumber_norm, expected):
            return True, None

    # Check if reversed version appears in either extractor
    for cand in candidates:
        for rev in reversed_variants(cand):
            if rev in fitz_norm or rev in plumber_norm:
                return False, rev
    return False, None


def _run_zatca_crosscheck(
    fitz_res: Dict[str, Any],
    plumber_text: str,
    enable_xml: bool,
    qr_payload: Optional[str],
) -> Dict[str, Any]:
    fitz_text = str(fitz_res["text"])
    result: Dict[str, Any] = {
        "enabled": True,
        "xml_checked": enable_xml,
        "xml_file": None,
        "xml_fields": {},
        "qr_checked": qr_payload is not None,
        "qr_fields": {},
        "checks": [],
        "errors": [],
        "zatca_xml_match": True,
        "zatca_qr_match": True,
        "ok": True,
    }

    xml_fields: Dict[str, str] = {}
    if enable_xml:
        xmls = fitz_res.get("embedded_xmls", [])
        if not xmls:
            result["zatca_xml_match"] = False
            result["ok"] = False
            result["errors"].append(
                {
                    "code": "FAIL_ZATCA_MISSING_XML",
                    "message": "No embedded UBL 2.1 XML attachment found inside PDF/A-3",
                }
            )
        else:
            # Inspect ALL embedded XMLs to prevent multi-attachment smuggling
            valid_invoices: List[Tuple[str, Dict[str, str]]] = []
            unsafe_found = False
            first_invalid: Optional[Tuple[str, str]] = None
            for xml_name, xml_bytes in xmls:
                parsed, err_code, err_msg = parse_ubl_xml_safe(xml_bytes)
                if err_code == "FAIL_XML_UNSAFE":
                    unsafe_found = True
                    result["zatca_xml_match"] = False
                    result["ok"] = False
                    result["errors"].append({"code": "FAIL_XML_UNSAFE", "message": f"{xml_name}: {err_msg}"})
                elif err_code is not None or parsed is None:
                    if first_invalid is None:
                        first_invalid = (err_code or "FAIL_XML_INVALID", f"{xml_name}: {err_msg}")
                else:
                    valid_invoices.append((xml_name, parsed))

            if unsafe_found:
                pass
            elif len(valid_invoices) > 1:
                result["zatca_xml_match"] = False
                result["ok"] = False
                names = ", ".join(n for n, _ in valid_invoices)
                result["errors"].append(
                    {
                        "code": "FAIL_ZATCA_AMBIGUOUS_XML",
                        "message": f"Multiple UBL invoice XML attachments detected ({names}); refusing ambiguous PDF/A-3",
                    }
                )
            elif not valid_invoices:
                result["zatca_xml_match"] = False
                result["ok"] = False
                ec, em = first_invalid or ("FAIL_XML_INVALID", "No valid UBL 2.1 invoice XML found")
                result["errors"].append({"code": ec, "message": em})
            else:
                xml_name, xml_fields = valid_invoices[0]
                result["xml_file"] = xml_name
                result["xml_fields"] = xml_fields
                for fname, fval in xml_fields.items():
                    matched, rev_hit = _visual_matches_zatca_field(fname, fval, fitz_text, plumber_text)
                    status = "PASS" if matched else "FAIL_ZATCA_MISMATCH"
                    note = "" if matched else (
                        f"Reversed visual token {rev_hit!r} found instead of XML {fname}={fval!r}"
                        if rev_hit
                        else f"Embedded XML {fname}={fval!r} does not match visual PDF text"
                    )
                    result["checks"].append(
                        {"source": "xml", "field": fname, "expected": fval, "status": status, "reversed_hit": rev_hit, "note": note}
                    )
                    if not matched:
                        result["zatca_xml_match"] = False
                        result["ok"] = False

    qr_fields: Dict[str, str] = {}
    if qr_payload is not None:
        parsed_qr, err_code, err_msg = decode_zatca_tlv(qr_payload)
        if err_code is not None or parsed_qr is None:
            result["zatca_qr_match"] = False
            result["ok"] = False
            result["errors"].append({"code": err_code or "FAIL_INVALID_TLV", "message": err_msg or ""})
        else:
            qr_fields = parsed_qr
            result["qr_fields"] = qr_fields
            result["qr_phase"] = "phase2" if all(k in qr_fields for k in ("XmlHash", "Signature", "PublicKey")) else "phase1"
            for fname, fval in qr_fields.items():
                if fname in ZATCA_PHASE2_TLV_TAGS.values():
                    continue
                matched, rev_hit = _visual_matches_zatca_field(fname, fval, fitz_text, plumber_text)
                status = "PASS" if matched else "FAIL_ZATCA_MISMATCH"
                note = "" if matched else (
                    f"Reversed visual token {rev_hit!r} found instead of QR {fname}={fval!r}"
                    if rev_hit
                    else f"ZATCA TLV QR {fname}={fval!r} does not match visual PDF text"
                )
                result["checks"].append(
                    {"source": "qr", "field": fname, "expected": fval, "status": status, "reversed_hit": rev_hit, "note": note}
                )
                if not matched:
                    result["zatca_qr_match"] = False
                    result["ok"] = False

    # Cross-check XML vs QR directly when both are decoded
    if xml_fields and qr_fields:
        for shared_key in ("VatID", "TaxInclusiveAmount", "TaxAmount"):
            if shared_key in xml_fields and shared_key in qr_fields:
                xv, qv = xml_fields[shared_key], qr_fields[shared_key]
                same = xv == qv
                if not same and shared_key in ("TaxInclusiveAmount", "TaxAmount"):
                    try:
                        same = Decimal(xv.replace(",", "")) == Decimal(qv.replace(",", ""))
                    except InvalidOperation:
                        same = False
                if not same:
                    result["zatca_xml_match"] = False
                    result["zatca_qr_match"] = False
                    result["ok"] = False
                    result["checks"].append(
                        {
                            "source": "xml_vs_qr",
                            "field": shared_key,
                            "expected": f"XML={xv} == QR={qv}",
                            "status": "FAIL_ZATCA_MISMATCH",
                            "reversed_hit": None,
                            "note": f"Embedded XML {shared_key}={xv!r} conflicts with TLV QR {shared_key}={qv!r}",
                        }
                    )

    return result


def verify_single_pdf(
    pdf_path: Path,
    expected_fields: List[Dict[str, Any]],
    zatca_xml: bool = False,
    qr_payload: Optional[str] = None,
) -> Tuple[Dict[str, Any], int]:
    fitz_res = extract_with_fitz(pdf_path, extract_xml=zatca_xml)
    plumber_res = extract_with_pdfplumber(pdf_path)

    fitz_text = str(fitz_res["text"])
    plumber_text = str(plumber_res["text"])
    verdicts: List[FieldVerdict] = []
    any_cmap_alias = False

    for idx, item in enumerate(expected_fields):
        fid = str(item.get("id", f"field_{idx+1}"))
        fname = str(item.get("field", fid))
        exp = str(item.get("logical", ""))

        f_exact = contains_exact(fitz_text, exp)
        p_exact = contains_exact(plumber_text, exp)
        f_ok = f_exact or contains_cmap_aliased(fitz_text, exp)
        p_ok = p_exact or contains_cmap_aliased(plumber_text, exp)

        rev_hit: Optional[str] = None
        for rev in reversed_variants(exp):
            if contains_cmap_aliased(fitz_text, rev) or contains_cmap_aliased(plumber_text, rev):
                rev_hit = rev
                break

        if rev_hit is not None and not (f_ok and p_ok):
            verdicts.append(
                FieldVerdict(
                    id=fid,
                    field=fname,
                    expected=exp,
                    status="FAIL_REVERSED_AMOUNT",
                    fitz_found=f_ok,
                    pdfplumber_found=p_ok,
                    reversed_hit=rev_hit,
                    note=f"Reversed token {rev_hit!r} detected instead of {exp!r}",
                )
            )
            continue

        if f_ok and p_ok:
            used_alias = not (f_exact and p_exact)
            if used_alias:
                any_cmap_alias = True
            verdicts.append(
                FieldVerdict(
                    id=fid,
                    field=fname,
                    expected=exp,
                    status="PASS",
                    fitz_found=True,
                    pdfplumber_found=True,
                    cmap_alias_applied=used_alias,
                    note="Matched via benign TTF CMap alias (U+00AD->'-' / U+00A0->' ')" if used_alias else "",
                )
            )
            continue

        if f_ok != p_ok:
            verdicts.append(
                FieldVerdict(
                    id=fid,
                    field=fname,
                    expected=exp,
                    status="FAIL_EXTRACTOR_DISAGREEMENT",
                    fitz_found=f_ok,
                    pdfplumber_found=p_ok,
                    note="PyMuPDF and pdfplumber disagree; inspect PDF glyph/ToUnicode stream.",
                )
            )
            continue

        if contains_pres_form_normalized(fitz_text, exp) or contains_pres_form_normalized(plumber_text, exp):
            verdicts.append(
                FieldVerdict(
                    id=fid,
                    field=fname,
                    expected=exp,
                    status="FAIL_PRESENTATION_FORMS_ONLY",
                    fitz_found=False,
                    pdfplumber_found=False,
                    note="Only Arabic Presentation Forms extracted (Ctrl+F logical search = 0 hits).",
                )
            )
            continue

        verdicts.append(
            FieldVerdict(
                id=fid,
                field=fname,
                expected=exp,
                status="FAIL_MISSING",
                fitz_found=False,
                pdfplumber_found=False,
                note="Expected field absent from both PyMuPDF and pdfplumber extractions.",
            )
        )

    zatca_res: Optional[Dict[str, Any]] = None
    if zatca_xml or qr_payload is not None:
        zatca_res = _run_zatca_crosscheck(fitz_res, plumber_text, zatca_xml, qr_payload)

    spoof_details = list(fitz_res["spoofs"]) + list(plumber_res["spoofs"])
    spoof_codes = sorted({s["codepoint"] for s in spoof_details})
    failed_count = sum(1 for v in verdicts if v.status != "PASS")

    if spoof_codes:
        exit_code = 3
        overall_status = "FAIL_BIDI_SPOOF"
    elif zatca_res is not None and not zatca_res["ok"]:
        exit_code = 3
        first_err = zatca_res["errors"][0]["code"] if zatca_res["errors"] else "FAIL_ZATCA_MISMATCH"
        overall_status = first_err
    elif failed_count > 0:
        exit_code = 2
        overall_status = "FAIL_REGRESSION"
    else:
        exit_code = 0
        overall_status = "PASS"

    report: Dict[str, Any] = {
        "pdf": str(pdf_path),
        "status": overall_status,
        "exit_code": exit_code,
        "ok": exit_code == 0,
        "extractors": ["pymupdf", "pdfplumber"],
        "has_actual_text": bool(fitz_res["has_actual_text"]),
        "has_presentation_forms": bool(fitz_res["has_pres_forms"] or plumber_res["has_pres_forms"]),
        "cmap_alias_applied": any_cmap_alias,
        "spoof_controls_detected": spoof_codes,
        "spoof_details": spoof_details,
        "total_fields": len(verdicts),
        "passed_fields": len(verdicts) - failed_count,
        "failed_fields": failed_count,
        "verdicts": [asdict(v) for v in verdicts],
    }
    if zatca_res is not None:
        report["zatca"] = zatca_res
    return report, exit_code


def _resolve_under_base(base_dir: Path, rel: str) -> Path:
    base_resolved = base_dir.resolve()
    target = (base_resolved / rel).resolve()
    try:
        target.relative_to(base_resolved)
    except ValueError as exc:
        raise ValueError(f"path escapes --dir boundary: {rel!r}") from exc
    return target


def verify_batch(base_dir: Path, manifest_path: Path, zatca_xml: bool = False) -> Tuple[Dict[str, Any], int]:
    manifest = json.loads(manifest_path.read_text(encoding="utf-8"))
    if not isinstance(manifest, list):
        raise ValueError("manifest JSON must be a list of {pdf, expect} entries")

    results: List[Dict[str, Any]] = []
    worst_code = 0
    for entry in manifest:
        pdf_rel = str(entry["pdf"])
        pdf_path = _resolve_under_base(base_dir, pdf_rel)
        if "fields" in entry:
            expected_fields = entry["fields"]
        elif "expect" in entry:
            exp_path = _resolve_under_base(base_dir, str(entry["expect"]))
            expected_fields = json.loads(exp_path.read_text(encoding="utf-8"))
        else:
            expected_fields = []
        entry_zatca = bool(entry.get("zatca", zatca_xml))
        entry_qr = entry.get("qr")
        rep, code = verify_single_pdf(pdf_path, expected_fields, zatca_xml=entry_zatca, qr_payload=entry_qr)
        results.append(rep)
        if code == 3:
            worst_code = 3
        elif code == 2 and worst_code != 3:
            worst_code = 2

    passed_pdfs = sum(1 for r in results if r["ok"])
    failed_pdfs = len(results) - passed_pdfs
    summary = {
        "mode": "batch",
        "dir": str(base_dir),
        "total_pdfs": len(results),
        "passed_pdfs": passed_pdfs,
        "failed_pdfs": failed_pdfs,
        "ok": worst_code == 0,
        "exit_code": worst_code,
        "reports": results,
    }
    return summary, worst_code


def _esc(val: Any) -> str:
    return html.escape(str(val), quote=True)


def render_html_report(data: Dict[str, Any]) -> str:
    """Render a zero-CDN, XSS-safe bilingual (Arabic/English) HTML audit report."""
    reports = data["reports"] if data.get("mode") == "batch" else [data]
    overall_ok = bool(data.get("ok"))
    badge_cls = "pass" if overall_ok else "fail"
    badge_txt = (
        '<bdi dir="ltr">PASS</bdi> — مطابق'
        if overall_ok
        else f'<bdi dir="ltr">FAIL ({_esc(data.get("exit_code"))})</bdi> — خطأ في الفاتورة'
    )

    sections: List[str] = []
    for rep in reports:
        spoofs = rep.get("spoof_controls_detected", [])
        spoof_banner = ""
        if spoofs:
            spoof_banner = (
                f'<div class="alert">BiDi Spoof Controls Detected / تحكمات تزوير اتجاه النص: '
                f'<code>{_esc(", ".join(spoofs))}</code></div>'
            )

        rows_html: List[str] = []
        for v in rep.get("verdicts", []):
            st = v.get("status", "")
            cls = "pass" if st == "PASS" else "fail"
            rev = v.get("reversed_hit") or "—"
            rows_html.append(
                "<tr>"
                f"<td><code>{_esc(v.get('id', ''))}</code></td>"
                f"<td>{_esc(v.get('field', ''))}</td>"
                f"<td dir=\"auto\"><code>{_esc(v.get('expected', ''))}</code></td>"
                f"<td><span class=\"pill {cls}\">{_esc(st)}</span></td>"
                f"<td>{'Yes' if v.get('fitz_found') else 'No'} / {'Yes' if v.get('pdfplumber_found') else 'No'}</td>"
                f"<td><code>{_esc(rev)}</code></td>"
                f"<td>{_esc(v.get('note', ''))}</td>"
                "</tr>"
            )

        zatca_block = ""
        z = rep.get("zatca")
        if isinstance(z, dict) and z.get("enabled"):
            z_alerts = "".join(
                f'<div class="alert">{_esc(e.get("code", ""))}: {_esc(e.get("message", ""))}</div>'
                for e in z.get("errors", [])
            )
            z_rows = []
            for c in z.get("checks", []):
                cst = c.get("status", "")
                ccls = "pass" if cst == "PASS" else "fail"
                z_rows.append(
                    "<tr>"
                    f"<td><code>{_esc(c.get('source', ''))}</code></td>"
                    f"<td>{_esc(c.get('field', ''))}</td>"
                    f"<td dir=\"auto\"><code>{_esc(c.get('expected', ''))}</code></td>"
                    f"<td><span class=\"pill {ccls}\">{_esc(cst)}</span></td>"
                    f"<td>{_esc(c.get('note', ''))}</td>"
                    "</tr>"
                )
            z_table = (
                "<table><thead><tr><th>Source</th><th>ZATCA Field</th><th>Value</th><th>Status</th><th>Notes</th></tr></thead>"
                f"<tbody>{''.join(z_rows)}</tbody></table>"
                if z_rows
                else ""
            )
            zatca_block = (
                "<div class=\"zatca\">"
                f"<h3>ZATCA Phase 2 Cross-Check / فحص مطابقة فاتورة (XML / TLV QR) "
                f"<span class=\"pill {'pass' if z.get('ok') else 'fail'}\">{'PASS' if z.get('ok') else 'FAIL'}</span></h3>"
                f"{z_alerts}{z_table}</div>"
            )

        fields_table = (
            "<table><thead><tr>"
            "<th>ID</th><th>Field / الحقل</th><th>Expected / المتوقع</th>"
            "<th>Status / الحالة</th><th>PyMuPDF / pdfplumber</th>"
            "<th>Reversed Hit</th><th>Notes / ملاحظات</th>"
            "</tr></thead><tbody>"
            + "".join(rows_html)
            + "</tbody></table>"
            if rows_html
            else ""
        )

        sections.append(
            "<section class=\"card\">"
            f"<h2>{_esc(Path(rep.get('pdf', '')).name)} "
            f"<span class=\"pill {'pass' if rep.get('ok') else 'fail'}\">{_esc(rep.get('status', ''))}</span></h2>"
            f"<p class=\"meta\">Passed: {rep.get('passed_fields', 0)}/{rep.get('total_fields', 0)} · "
            f"CMap Alias Applied: {'Yes' if rep.get('cmap_alias_applied') else 'No'} · "
            f"Presentation Forms: {'Yes' if rep.get('has_presentation_forms') else 'No'} · "
            f"/ActualText: {'Yes' if rep.get('has_actual_text') else 'No'}</p>"
            f"{spoof_banner}{fields_table}{zatca_block}</section>"
        )

    return (
        "<!DOCTYPE html>\n"
        "<html lang=\"en\">\n<head>\n<meta charset=\"utf-8\">\n"
        "<title>Bayan Verify — Arabic Invoice PDF Audit Report</title>\n"
        "<style>\n"
        "body{font-family:system-ui,-apple-system,Segoe UI,Tahoma,sans-serif;background:#0f172a;color:#e2e8f0;margin:0;padding:24px;line-height:1.5}\n"
        "header{display:flex;justify-content:space-between;align-items:center;border-bottom:1px solid #334155;padding-bottom:16px;margin-bottom:24px}\n"
        "h1{margin:0;font-size:20px} h3{margin:16px 0 8px;font-size:15px} .sub{color:#94a3b8;font-size:13px}\n"
        ".card{background:#1e293b;border:1px solid #334155;border-radius:10px;padding:18px;margin-bottom:18px}\n"
        ".meta{color:#94a3b8;font-size:13px;margin:6px 0 12px}\n"
        ".alert{background:#450a0a;border:1px solid #dc2626;color:#fecaca;padding:10px 12px;border-radius:6px;margin-bottom:12px;font-weight:600}\n"
        ".pill{display:inline-block;padding:2px 8px;border-radius:999px;font-size:12px;font-weight:600}\n"
        ".pill.pass{background:#064e3b;color:#6ee7b7} .pill.fail{background:#7f1d1d;color:#fca5a5}\n"
        ".zatca{margin-top:14px;padding-top:10px;border-top:1px dashed #334155}\n"
        "table{width:100%;border-collapse:collapse;font-size:13px}\n"
        "th,td{border-bottom:1px solid #334155;padding:8px 10px;text-align:left;vertical-align:top}\n"
        "th{color:#94a3b8;font-weight:600} code{background:#0f172a;padding:2px 5px;border-radius:4px}\n"
        "</style>\n</head>\n<body>\n"
        "<header><div><h1>Bayan Verify — تقرير فحص الفواتير العربية</h1>"
        "<div class=\"sub\">Offline 2-Extractor Audit (PyMuPDF + pdfplumber) · ZATCA Phase 2 · Zero External Assets</div></div>"
        f"<span class=\"pill {badge_cls}\">{badge_txt}</span></header>\n"
        + "".join(sections)
        + "\n</body>\n</html>\n"
    )


def _load_qr_arg(qr_arg: Optional[str]) -> Optional[str]:
    if qr_arg is None:
        return None
    p = Path(qr_arg)
    if p.exists() and p.is_file():
        return p.read_text(encoding="utf-8").strip()
    return qr_arg


def main(argv: Optional[List[str]] = None) -> int:
    p = argparse.ArgumentParser(
        prog="bayan-verify",
        description="Offline 2-extractor Arabic PDF / Saudi ZATCA Phase 2 invoice verifier (zero network calls).",
    )
    p.add_argument("pdf_pos", nargs="?", type=Path, help="Path to single invoice PDF")
    p.add_argument("--pdf", type=Path, default=None, help="Alias for single invoice PDF path")
    p.add_argument("--expect", "--expected", dest="expect", type=Path, default=None, help="Expected fields JSON array")
    p.add_argument("--zatca", action="store_true", help="Enable ZATCA Phase 2 PDF/A-3 embedded UBL 2.1 XML cross-check")
    p.add_argument("--qr", dest="qr", type=str, default=None, help="ZATCA TLV Base64 QR string or path to file containing it")
    p.add_argument("--dir", dest="batch_dir", type=Path, default=None, help="Batch mode: folder containing PDFs")
    p.add_argument("--manifest", type=Path, default=None, help="Batch mode: JSON manifest [{pdf, expect|fields, zatca?, qr?}]")
    p.add_argument("--json", "--out-json", dest="out_json", type=Path, default=None, help="Write JSON report to path")
    p.add_argument("--html", dest="out_html", type=Path, default=None, help="Write zero-CDN HTML audit report to path")
    args = p.parse_args(argv)

    try:
        qr_payload = _load_qr_arg(args.qr)
        if args.batch_dir is not None:
            if args.manifest is None or not args.batch_dir.is_dir() or not args.manifest.exists():
                print("error: batch mode requires valid --dir and --manifest", file=sys.stderr)
                return 1
            report, code = verify_batch(args.batch_dir, args.manifest, zatca_xml=args.zatca)
        else:
            pdf_path = args.pdf or args.pdf_pos
            if pdf_path is None:
                print("error: provide <invoice.pdf> with --expect and/or --zatca/--qr (or --dir + --manifest)", file=sys.stderr)
                return 1
            if args.expect is None and not args.zatca and qr_payload is None:
                print("error: provide --expect <fields.json>, --zatca, or --qr", file=sys.stderr)
                return 1
            if not pdf_path.exists():
                print(f"error: pdf not found: {pdf_path}", file=sys.stderr)
                return 1
            expected_fields: List[Dict[str, Any]] = []
            if args.expect is not None:
                if not args.expect.exists():
                    print(f"error: expected JSON not found: {args.expect}", file=sys.stderr)
                    return 1
                expected_fields = json.loads(args.expect.read_text(encoding="utf-8"))
            report, code = verify_single_pdf(
                pdf_path, expected_fields, zatca_xml=args.zatca, qr_payload=qr_payload
            )
    except Exception as exc:
        print(f"error: {exc}", file=sys.stderr)
        return 1

    encoded = json.dumps(report, ensure_ascii=False, indent=2) + "\n"
    if args.out_json:
        args.out_json.write_text(encoded, encoding="utf-8")
    else:
        print(encoded, end="")

    if args.out_html:
        args.out_html.write_text(render_html_report(report), encoding="utf-8")

    return code


if __name__ == "__main__":
    raise SystemExit(main())
