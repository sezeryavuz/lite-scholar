"""CC0-1.0. Author a deterministic ten-page PDF with a labeled result and table."""
import sys
from pathlib import Path


def fixture(index=0, continued=False):
    objects = [
        b"<< /Type /Catalog /Pages 2 0 R /PageLabels << /Nums [0 << /P (Cover) >> 1 << /S /D /St 1 >>] >> >>",
        b"<< /Type /Pages /Count 10 /Kids [" + b" ".join(f"{5+i*2} 0 R".encode() for i in range(10)) + b"] >>",
        b"<< /Type /Font /Subtype /Type1 /BaseFont /Helvetica /Encoding /WinAnsiEncoding >>",
        b"<< /Type /Font /Subtype /Type1 /BaseFont /Symbol >>",
    ]
    page = 2 + (index + 2) % 9
    for n in range(1, 11):
        objects.append(f"<< /Type /Page /Parent 2 0 R /MediaBox [0 0 612 792] /Contents {6+(n-1)*2} 0 R /Resources << /Font << /F 3 0 R /S 4 0 R >> >> >>".encode())
        lines = []
        def show(x, y, size, text, font='F'):
            text = text.replace('(', r'\(').replace(')', r'\)')
            lines.append(f"BT /{font} {size} Tf {x} {y} Td ({text}) Tj ET")
        lines.append('0.10 0.23 0.20 rg')
        show(52, 740, 12, f"FIELD NOTES     /     SYNTHETIC STUDY {index+1:02d}     /     EDITION 2")
        show(536, 740, 12, str(n-1) if n > 1 else 'Cover')
        if n == page or (continued and n in (page+1, page+2)):
            show(52, 670, 30, "Results")
            if n == page:
                show(52, 620, 16, "Shade reduced noon canopy temperature by 2 C in plot A.")
            else:
                show(52, 620, 16, "Additional plots from the same field study.")
            show(52, 548, 16, "Table 1. Noon measurements, shade minus control")
            lines.append("0.3 0.45 0.36 RG 52 518 m 555 518 l S 52 474 m 555 474 l S 52 416 m 555 416 l S")
            show(64, 490, 14, "Site")
            show(313, 490, 14, "Noon difference (C)")
            plot = "Plot A" if index < 30 else "Plot "+chr(65+index-30)
            show(64, 438, 18, ("Plot A", "Plot B", "Plot C")[n-page] if continued else plot)
            show(350, 438, 20, "-", "S")
            value = "2" if index < 30 else str(index-29)
            show(361, 438, 20, ("2", "1", "3")[n-page] if continued else value)
            show(52, 376, 13, "Negative values indicate cooling. No yield measurements were taken.")
        else:
            show(52, 670, 26, "Plot observations")
            show(52, 610, 16, "Illustrative page. Outdoor measurements at noon.")
        content = '\n'.join(lines).encode()
        objects.append(f"<< /Length {len(content)} >>\nstream\n".encode()+content+b"\nendstream")
    buf = b"%PDF-1.7\n%\xe2\xe3\xcf\xd3\n"
    offsets = []
    for i, obj in enumerate(objects):
        offsets.append(len(buf))
        buf += f"{i+1} 0 obj\n".encode()+obj+b"\nendobj\n"
    pointer = len(buf)
    buf += f"xref\n0 {len(objects)+1}\n0000000000 65535 f \n".encode()
    for offset in offsets:
        buf += f"{offset:010d} 00000 n \n".encode()
    return buf + f"trailer\n<< /Size {len(objects)+1} /Root 1 0 R >>\nstartxref\n{pointer}\n%%EOF\n".encode()


if __name__ == '__main__':
    Path(sys.argv[1]).write_bytes(fixture(int(sys.argv[2]) if len(sys.argv)>2 else 0, "--continued" in sys.argv[3:]))
