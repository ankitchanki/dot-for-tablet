#!/usr/bin/env python3
"""Fetch and assemble pinned data for the optional offline OCR APK build."""
import hashlib
import pathlib
import sys
import urllib.request
import zipfile

DEST = pathlib.Path(sys.argv[1])
DEST.mkdir(parents=True, exist_ok=True)
TESS = "https://raw.githubusercontent.com/tesseract-ocr/tessdata_fast/4.1.0/"
FILES = {
    "tess.aar": ("https://jitpack.io/cz/adaptech/tesseract4android/tesseract4android/4.9.0/tesseract4android-4.9.0.aar", "bce5d6413a1a5ae3d7240033fbbc851ba3217d0a08d9769400e17a077f42cb2a"),
    "eng.traineddata": (TESS+"eng.traineddata", "7d4322bd2a7749724879683fc3912cb542f19906c83bcc1a52132556427170b2"),
    "hin.traineddata": (TESS+"hin.traineddata", "4c73ffc59d497c186b19d1e90f5d721d678ea6b2e277b719bee4e2af12271825"),
}
for name, (url,digest) in FILES.items():
    found=DEST/name
    if not found.is_file():
        with urllib.request.urlopen(url,timeout=45) as response:
            data=response.read(24*1024*1024)
        if hashlib.sha256(data).hexdigest()!=digest:
            raise SystemExit(f"SHA-256 mismatch: {name}")
        found.write_bytes(data)
    if hashlib.sha256(found.read_bytes()).hexdigest()!=digest:
        raise SystemExit(f"SHA-256 mismatch: {found}")
with zipfile.ZipFile(DEST/"tess.aar") as archive:
    (DEST/"tess.jar").write_bytes(archive.read("classes.jar"))
    for platform in ("arm64-v8a","armeabi-v7a","x86","x86_64"):
        for lib in ("libjpeg.so","libleptonica.so","libpngx.so","libtesseract.so"):
            item=f"jni/{platform}/{lib}"
            target=DEST/item
            target.parent.mkdir(parents=True,exist_ok=True)
            target.write_bytes(archive.read(item))
