#!/usr/bin/env python3
"""Verify OCR pilot ZIP contents, ELF machine type, load alignment, and NDK API imports."""
import hashlib
import pathlib
import re
import subprocess
import sys
import tempfile
import zipfile

apk, ndk = map(pathlib.Path, sys.argv[1:3])
toolchain = next((ndk/"toolchains/llvm/prebuilt").glob("*"))
readelf = toolchain/"bin/llvm-readelf"
abis = {
    "arm64-v8a": ("aarch64-linux-android", "AArch64"),
    "x86_64": ("x86_64-linux-android", "Advanced Micro Devices X86-64"),
    "armeabi-v7a": ("arm-linux-androideabi", "ARM"),
    "x86": ("i686-linux-android", "Intel 80386"),
}
libraries = ("libjpeg.so", "libleptonica.so", "libpngx.so", "libtesseract.so")
licenses = ("Tesseract4Android.txt", "Tesseract.txt", "TessdataFast.txt", "Leptonica.txt", "Libpng.txt", "Libjpeg-IJG-README.txt")
models = {
    "eng": "7d4322bd2a7749724879683fc3912cb542f19906c83bcc1a52132556427170b2",
    "hin": "4c73ffc59d497c186b19d1e90f5d721d678ea6b2e277b719bee4e2af12271825",
}
source = pathlib.Path(__file__).resolve().parent

def check(ok, detail):
    if not ok:
        raise SystemExit(detail)

def elf(args, file):
    return subprocess.check_output([readelf, *args, file], text=True)

def dyn_symbols(file):
    raw = elf(["--dyn-syms", "--wide"], file)
    # UND WEAK references are optional under the Android ELF linker.
    wanted, exported = set(), set()
    for line in raw.splitlines():
        fields=line.split()
        if len(fields)<8 or not fields[0][:-1].isdigit():
            continue
        bind, visibility, section, name = fields[4:8]
        if section=="UND" and bind=="GLOBAL":
            wanted.add(name)
        elif section!="UND" and visibility in ("DEFAULT", "PROTECTED") and bind in ("GLOBAL", "WEAK"):
            exported.add(name.replace("@@", "@"))
            if "@@" in name:
                exported.add(name.split("@",1)[0])
    return wanted, exported

with zipfile.ZipFile(apk) as az, tempfile.TemporaryDirectory(prefix="dot-ocr-abi-") as temp:
    names=az.namelist()
    check(len(names)==len(set(names)), "Duplicate APK ZIP entry")
    for lang, digest in models.items():
        check(hashlib.sha256(az.read(f"assets/ocr/{lang}.traineddata")).hexdigest()==digest, f"Wrong {lang} model")
    check(az.read("assets/ocr/NOTICE.txt")== (source/"ocr-notices.txt").read_bytes(), "Notice mismatch")
    for lic in licenses:
        check(az.read(f"assets/ocr/licenses/{lic}")== (source/"ocr_licenses"/lic).read_bytes(), f"License mismatch: {lic}")
    present={x.split("/")[1] for x in names if x.startswith("lib/") and x.endswith("/libgio.so")}
    check(present and present<=abis.keys(), f"Unsupported ABI set: {present}")
    for abi in sorted(present):
        triple,machine=abis[abi]
        root=pathlib.Path(temp)/abi
        root.mkdir()
        own={}
        deps=set()
        required,exports=set(),set()
        for name in ("libgio.so",*libraries):
            lib=root/name
            lib.write_bytes(az.read(f"lib/{abi}/{name}"))
            own[name]=lib
            check(machine in elf(["--file-header"], lib), f"{abi}: machine type mismatch for {name}")
            segments=re.findall(r"^\s*LOAD\s+(\w+)\s+(\w+).*?\s(0x[0-9a-fA-F]+)\s*$",elf(["--program-headers","--wide"],lib),re.M)
            check(bool(segments), f"{abi}: no ELF load segments for {name}")
            page = 16384 if abi in ("arm64-v8a","x86_64") else 4096
            check(all(int(align,16)>=page and (int(o,16)-int(v,16))%page==0 for o,v,align in segments),f"{abi}: bad {page}-byte ELF load alignment in {name}")
            if name=="libgio.so":
                continue
            deps.update(re.findall(r"NEEDED.*\[([^]]+)\]",elf(["--dynamic"],lib)))
            req,exp=dyn_symbols(lib)
            required.update(req)
            exports.update(exp)
        ndkstubs=toolchain/"sysroot/usr/lib"/triple/"28"
        for lib in sorted(deps-own.keys()):
            path=ndkstubs/lib
            check(path.exists(),f"{abi}: library unavailable in NDK API 28: {lib}")
            exports.update(dyn_symbols(path)[1])
        check(required<=exports, f"{abi}: OCR required symbols missing at API 28: {required-exports}")
        print(f"{abi}: OCR libraries, ABI, page alignment, and all required imports verified against API 28")
print("OCR model hashes and exact packaged notices verified")
