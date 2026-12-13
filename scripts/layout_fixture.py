# SPDX-License-Identifier: Apache-2.0
"""Generated fixture data dedicated under CC0-1.0. Original page-layout fixtures. No external text or embedded fonts."""
from pathlib import Path
import sys


def document(index):
    if not 0 <= index < 30:
        raise ValueError("fixture index")
    style, variant = divmod(index, 5)
    site = chr(65 + variant)
    result = (2, 4, 3, 5, 2)[variant]
    table = (5, 2, 4, 3, 3)[variant]
    width, height, left, bottom, w, h, angle = (
        (612, 792, 0, 0, 612, 792, 0),
        (720, 880, 55, 83, 600, 760, 0),
        (842, 595, 0, 0, 842, 595, 0),
        (612, 792, 0, 0, 612, 792, 90),
        (612, 792, 0, 0, 612, 792, 180),
        (612, 792, 0, 0, 612, 792, 270),
    )[style]
    objects = [
        b"<< /Type /Catalog /Pages 2 0 R /PageLabels << /Nums [0 << /P (Front) >> 1 << /S /D /P (M-) /St 1 >>] >> >>",
        b"<< /Type /Pages /Count 5 /Kids [6 0 R 8 0 R 10 0 R 12 0 R 14 0 R] >>",
        b"<< /Type /Font /Subtype /Type1 /BaseFont /Courier /Encoding /WinAnsiEncoding >>",
        b"<< /Type /Font /Subtype /Type1 /BaseFont /Symbol >>",
        b"<< /Type /Font /Subtype /Type1 /BaseFont /Helvetica-Bold /Encoding /WinAnsiEncoding >>",
    ]
    for page in range(1, 6):
        objects.append((
            f"<< /Type /Page /Parent 2 0 R /MediaBox [0 0 {width} {height}] "
            f"/CropBox [{left} {bottom} {left+w} {bottom+h}] /Rotate {angle} "
            f"/Contents {5+2*page} 0 R /Resources << /Font << /F 3 0 R /S 4 0 R /H 5 0 R >> >> >>"
        ).encode())
        lines = ["0.1 0.24 0.22 rg"]

        def label(x, y, text, size=12, face="F"):
            value = text.replace("\\", "\\\\").replace("(", "\\(").replace(")", "\\)")
            lines.append(f"BT /{face} {size} Tf {x+left} {y+bottom} Td ({value}) Tj ET")

        def rule(x, y, dx, dy):
            lines.append(f"0.08 0.27 0.23 RG {x+left} {y+bottom} m {x+left+dx} {y+bottom+dy} l S")

        label(42, h-42, f"EXPERIMENTAL STATION   /   LOG {index+1:02d}   /   SYNTHETIC", 11, "H")
        label(w-95, h-42, "Front" if page == 1 else f"M-{page-1}")
        rule(42, h-60, w-84, 0)
        if page == result:
            x = (338, 55, 452, 78, 78, 78)[style]
            if style in (0, 2):
                rule(w//2, h-94, 0, -232)
                label(45, h-140, "Comparison", 21, "H")
                label(45, h-200, f"Plot {site} warmed by {variant+1} C.")
                label(45, h-220, "An indoor simulation.")
            label(x, h-140, "Results", 21, "H")
            label(x, h-200, f"Plot {site} cooled by {variant+1} C.")
            label(x, h-220, "Outdoor reading at noon.")
            label(x, h-260, "The interval was one hour.")
        elif page == table:
            x = (361, 350, 530, 361, 361, 361)[style]
            label(50, h-140, "Observations", 21, "H")
            label(50, h-274, "Table 4. Hourly changes at noon", 15, "H")
            for y in (h-302, h-352, h-398, h-450):
                rule(50, y, w-100, 0)
            label(65, h-333, "Station")
            label(x-15, h-333, "Change (C)")
            label(65, h-380, "Control")
            label(x, h-380, "0", 16)
            label(65, h-424, "Plot " + site)
            label(x, h-424, "-", 16, "S")
            label(x+9, h-424, str(variant+1), 16)
            label(50, h-488, "A negative change indicates cooling.", 11)
        else:
            label(42, h-120, "Context", 21, "H")
            label(42, h-174, "This station kept an outdoor log.")
            label(42, h-194, "Read the complete observation before quoting.")
        stream = "\n".join(lines).encode()
        objects.append(f"<< /Length {len(stream)} >>\nstream\n".encode()+stream+b"\nendstream")
    buf = bytearray(b"%PDF-1.7\n%\xe2\xe3\xcf\xd3\n")
    offsets = []
    for i, obj in enumerate(objects):
        offsets.append(len(buf))
        buf.extend(f"{i+1} 0 obj\n".encode()+obj+b"\nendobj\n")
    start = len(buf)
    buf.extend(f"xref\n0 {len(objects)+1}\n0000000000 65535 f \n".encode())
    for offset in offsets:
        buf.extend(f"{offset:010d} 00000 n \n".encode())
    buf.extend(f"trailer\n<< /Size {len(objects)+1} /Root 1 0 R >>\nstartxref\n{start}\n%%EOF\n".encode())
    return bytes(buf)


if __name__ == "__main__":
    Path(sys.argv[1]).write_bytes(document(int(sys.argv[2])))
