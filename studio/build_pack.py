"""Build a local Windows x64 pack from pinned upstream artifacts, never from a film."""
import argparse
from concurrent.futures import ThreadPoolExecutor
import hashlib
import json
from pathlib import Path
import shutil
import tempfile
import urllib.request
import zipfile

HERE = Path(__file__).resolve().parent
LOCK = json.loads((HERE / "pack.lock.json").read_text(encoding="utf-8"))


def acquire(item, cache):
    key, spec = item
    name = spec["url"].rsplit("/", 1)[1] if spec["url"].endswith(".whl") else key
    dest = cache / name
    if not dest.exists():
        with urllib.request.urlopen(spec["url"], timeout=120) as source, dest.open("xb") as target:
            shutil.copyfileobj(source, target)
    if hashlib.sha256(dest.read_bytes()).hexdigest() != spec["sha256"]:
        raise ValueError(f"Digest mismatch for {name}. Check the cache and upstream release.")
    return dest


def build(folder, cache):
    if folder.exists():
        raise FileExistsError(f"Select a new pack folder. {folder} already exists")
    cache.mkdir(parents=True, exist_ok=True)
    folder.parent.mkdir(parents=True, exist_ok=True)
    with ThreadPoolExecutor(max_workers=4) as pool:
        files = list(pool.map(lambda item: acquire(item, cache), LOCK.items()))
    with tempfile.TemporaryDirectory(dir=folder.parent) as temp:
        stage = Path(temp) / "stage"
        stage.mkdir()
        for path in files:
            if path.suffix in (".zip", ".whl"):
                with zipfile.ZipFile(path) as archive:
                    for name in archive.namelist():
                        if not (stage / name).resolve().is_relative_to(stage.resolve()):
                            raise ValueError(f"Unsafe archive entry {name!r}")
                    archive.extractall(stage)
            else:
                shutil.copy2(path, stage)
        shutil.copy2(HERE / "pack.lock.json", stage)
        shutil.copy2(HERE / "NOTICES.md", stage)
        shutil.copytree(HERE / "voicestudio", stage / "voicestudio", ignore=shutil.ignore_patterns("__pycache__", "*.pyc"))
        stage.rename(folder)
    print(f"Verified {len(files)} downloads. Pack ready in {folder}")


if __name__ == "__main__":
    parser = argparse.ArgumentParser()
    parser.add_argument("--dest", type=Path, default=HERE.parent / "bin/studio-pack")
    parser.add_argument("--cache", type=Path, default=HERE.parent / "out/downloads")
    args = parser.parse_args()
    build(args.dest.resolve(), args.cache.resolve())
