"""Generate transient, original test patterns for optional OCR. No fonts are distributed."""
import argparse
import hashlib
import json
import math
import resource
import subprocess
import time
import tempfile
import struct
from pathlib import Path

from PIL import Image, ImageDraw, ImageFont

parser = argparse.ArgumentParser()
parser.add_argument("--font", required=True)
parser.add_argument("--exe", default="bin/lite-scholar")
args = parser.parse_args()
if not __debug__:
    raise RuntimeError("Run with assertions enabled")


def distance(a, b):
    row = list(range(len(b) + 1))
    for i, x in enumerate(a):
        last = row
        row = [i+1]
        for j, y in enumerate(b):
            row.append(min(row[-1]+1, last[j+1]+1, last[j]+(x != y)))
    return row[-1]


def check_reader(executable):
    """Use the same synthetic bytes. Never print the helper's diagnostics."""
    root = Path(executable).resolve().parent
    pack = (root / "tessdata/tur.traineddata").read_bytes()
    helper = root / "lite-ocr"
    pixels = bytes([255]) * 64
    head = pack + struct.pack("<II", 8, 8)
    for raw in (pack[:-1], head + pixels[:-1], head + pixels + b"x",
                pack + struct.pack("<II", 4097, 1)):
        result = subprocess.run([helper, "tur", "page"], input=raw, capture_output=True, timeout=30)
        assert result.returncode and not result.stdout and not result.stderr
    print("Rejected a short pack, truncation, extra bytes and excessive width without output.")


check_reader(args.exe)

times = []
ambiguous = 0
failures = 0
for language, texts in [
    ("eng", ["Shade reduced the noon temperature in plot A by two degrees.",
             "Outdoor field study with an untreated control plot.",
             "Leaf temperature increased without shade in the afternoon.",
             "The eastern row showed a decrease in surface heat."]),
    ("tur", ["Gölge altında öğle sıcaklığı iki derece düştü.",
             "Açık alanda gölgeli ve güneşli sıralar karşılaştırıldı.",
             "Ölçülen yaprak sıcaklığı öğleden sonra arttı.",
             "Doğu sırasında yüzey ısısı belirgin biçimde azaldı."]),
    ("ambiguous", ["Plot A       -2   C         12 C", "Gölge       2  C      -1  C",
                    "Unit    mg     g      -2", "Site A    Site B       2    -2"])
]:
    edits = chars = 0
    for i in range(20):
        bad = language == "ambiguous"
        lang = ("eng" if i % 2 == 0 else "tur") if bad else language
        size = (14 + i % 4) if bad else (40 + i % 5)
        font = ImageFont.truetype(args.font, size)
        reference = texts[i % len(texts)] + ("" if bad else f" {100+i}")
        image = Image.new("L", (1650, 180), 255)
        d = ImageDraw.Draw(image)
        d.text((45, 42), reference, fill=120 if bad else 0, font=font)
        if bad:
            d.line((48, 51, 250, 52), fill=200, width=2)
        raw = image.tobytes()
        start = time.monotonic()
        proc = subprocess.run([args.exe, "ocr", "--language", lang, "--page", str(i+1),
                               "--width", str(image.width), "--height", str(image.height)],
                              input=raw, capture_output=True, timeout=32, check=True)
        times.append(time.monotonic()-start)
        result = json.loads(proc.stdout)
        assert result["page"] == i+1 and result["language"] == lang
        assert result["source_sha256"] == hashlib.sha256(raw).hexdigest()
        assert result["schema"] == "ocr/2" and len(result["reading_sha256"]) == 64
        assert result["engine"] == "Tesseract 5.5.5" and len(result["model_sha256"]) == 64
        assert result["crop"] == [0, 0, image.width, image.height]
        assert result["dpi"] == 300 and result["orientation"] == 0
        assert "verified" not in result and result["review"] == "visual review required"
        if i == 0 and not bad:
            with tempfile.NamedTemporaryFile() as file:
                file.write(reference.encode())
                file.flush()
                command = proc.args + ["--reviewer", "fixture", "--transcript", file.name, "--compared"]
                negative = subprocess.run(command + ["0"*64], input=raw, capture_output=True)
                assert negative.returncode and not negative.stdout
                for option in ("--check", "--transcript", "--reading", "--compared", "--reviewer"):
                    negative = subprocess.run(proc.args + [option, ""], input=raw, capture_output=True, timeout=32)
                    assert negative.returncode and not negative.stdout
                pixel_only = command + [result["source_sha256"]]
                negative = subprocess.run(pixel_only, input=raw, capture_output=True)
                assert negative.returncode and not negative.stdout
                comparison = pixel_only + ["--reading", result["reading_sha256"]]
                for flag, value in [("--page", "2"), ("--language", "tur" if lang == "eng" else "eng"),
                                    ("--width", "825")]:
                    changed = comparison.copy()
                    changed[changed.index(flag)+1] = value
                    if flag == "--width":
                        changed[changed.index("--height")+1] = "360"
                    negative = subprocess.run(changed, input=raw, capture_output=True, timeout=32)
                    assert negative.returncode and not negative.stdout
                checked = subprocess.run(comparison, input=raw, capture_output=True, timeout=32, check=True)
                review = json.loads(checked.stdout)
                assert review["corrected"] == reference
                assert review["words"] == result["words"] and review["reading_sha256"] == result["reading_sha256"]
                assert len(review["review_sha256"]) == 64
                with tempfile.NamedTemporaryFile() as sidecar:
                    replay = proc.args + ["--check", sidecar.name]
                    for content in (proc.stdout, checked.stdout):
                        sidecar.seek(0)
                        sidecar.truncate()
                        sidecar.write(content)
                        sidecar.flush()
                        receipt = subprocess.run(replay, input=raw, capture_output=True, check=True, timeout=32)
                        fields = json.loads(receipt.stdout)
                        assert fields["reading_sha256"] == result["reading_sha256"]
                        assert not {"words", "reviewer", "corrected", "source_sha256"}.intersection(fields)
                    sidecar.write(b" ")
                    sidecar.flush()
                    negative = subprocess.run(replay, input=raw, capture_output=True, timeout=32)
                    assert negative.returncode and not negative.stdout
                assert review["review"] == "visually checked transcription" and "verified" not in review
        if bad:
            ambiguous += int("suspect" in result["quality"])
        else:
            text = " ".join(x["text"] for x in result.get("words", []))
            edits += distance(reference, text)
            chars += len(reference)
            for w in result["words"]:
                assert 0 <= w["confidence"] <= 100
                l, t, r, b = w["box"]
                assert 0 <= l < r <= image.width and 0 <= t < b <= image.height
    if chars:
        print(language, "clear pages 20, edits", edits, "of", chars, "CER", edits/chars)
        failures += int(edits/chars > .05)
print("degraded review flags", ambiguous, "of 20 (all pages require visual review)")
times.sort()
print("seconds p50/p95/max", *(round(times[math.ceil(len(times)*p)-1], 4) for p in [.5, .95, 1]))
print("child maxrss (OS units)", resource.getrusage(resource.RUSAGE_CHILDREN).ru_maxrss)
assert not failures and ambiguous == 20 and times[56] <= 15
