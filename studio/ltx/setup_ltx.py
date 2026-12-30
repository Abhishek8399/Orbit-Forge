"""Expand the pinned Lightricks source. Model weights are always installed separately."""
import argparse
import hashlib
import os
from pathlib import Path
import shutil
import subprocess
import tarfile
import tempfile

HERE = Path(__file__).resolve().parent
REV = "c3a7efb18256cba2d76cc32f5b47811d7c9ad642"
SHA256 = "bd99c12eaf47bd6e70dc7911016d4dd242ad5a8c05069989b869fcc0ed920b06"


def prepare(destination):
    if os.name == "nt" and not str(destination).startswith("\\\\"):
        destination = Path("\\\\?\\" + str(destination))
    archive = HERE / "LTX-2-source.tar.gz"
    if hashlib.sha256(archive.read_bytes()).hexdigest() != SHA256:
        raise ValueError("Lightricks archive mismatch. Get a fresh copy of the package.")
    destination.mkdir(parents=True, exist_ok=True)
    target = destination / "LTX-2"
    if target.exists():
        raise FileExistsError(f"Use a new location. {target} already exists.")
    with tempfile.TemporaryDirectory(dir=destination) as tmp:
        with tarfile.open(archive, "r:gz") as source:
            for item in source:
                if item.isdir():
                    continue
                parts = item.name.split("/")
                if (parts[0] != "LTX-2-" + REV or not item.isfile()
                        or any(p in ("", ".", "..") or ":" in p or "\\" in p for p in parts)):
                    raise ValueError(f"Unexpected upstream archive member {item.name!r}")
                path = Path(tmp).joinpath("source", *parts[1:])
                path.parent.mkdir(exist_ok=True, parents=True)
                with source.extractfile(item) as src, path.open("xb") as dst:
                    shutil.copyfileobj(src, dst)
        (Path(tmp) / "source").rename(target)
    return target


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--dest", type=Path, default=HERE)
    parser.add_argument("--install", action="store_true", help="Install the upstream locked dependencies with uv")
    args = parser.parse_args()
    checkout = prepare(args.dest.resolve())
    print("Verified Lightricks source", REV, checkout)
    if args.install:
        subprocess.run(["uv", "sync", "--frozen", "--package", "ltx-pipelines"], cwd=checkout, check=True)
    print("See the included LTX guide for separately licensed model files.")
