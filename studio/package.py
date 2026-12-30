"""Assemble Windows release artifacts from the tested build, preserving old outputs."""
from pathlib import Path
import argparse
import hashlib
import json
import shutil
import zipfile

ROOT = Path(__file__).resolve().parents[1]
PACK = ROOT / "bin/studio-pack"
BINARY = ROOT / "bin/orbitforge-studio.exe"


def file_hash(path):
    h = hashlib.sha256()
    with path.open("rb") as source:
        for part in iter(lambda: source.read(1024*1024), b""):
            h.update(part)
    return h.hexdigest()


def entries(folder):
    return [p for p in sorted(folder.rglob("*")) if p.is_file() and not p.is_symlink()
            and not any(part.startswith(".") or part in ("__pycache__", "node_modules") for part in p.relative_to(folder).parts)]


def put(z, path, name):
    if not path.is_file() or path.is_symlink():
        raise ValueError(f"Missing or unsafe release input {path}")
    if name in z.namelist():
        raise ValueError(f"Duplicate entry {name}")
    z.write(path, name)


def runtime(z, prefix, assets):
    put(z, BINARY, prefix+"orbitforge.exe")
    put(z, assets/"preview-mastered.mp4", prefix+"first-rain.mp4")
    for p in entries(PACK):
        if p.name == "NOTICES.md":
            continue
        put(z, p, prefix+"studio-pack/"+p.relative_to(PACK).as_posix())
    put(z, ROOT/"studio/NOTICES.md", prefix+"studio-pack/NOTICES.md")
    for p in entries(ROOT/"studio/licenses"):
        put(z, p, prefix+"studio-pack/licenses/"+p.name)


def bridge(dest, assets):
    manifest = ROOT/"studio/manifest.json"
    if json.loads(manifest.read_text(encoding="utf8"))["server"]["entry_point"] != "server/orbitforge.exe":
        raise ValueError("Connector entry point differs from the packaged executable")
    with zipfile.ZipFile(dest/"Orbit-Forge.mcpb", "x", compression=zipfile.ZIP_DEFLATED, compresslevel=3) as z:
        put(z, manifest, "manifest.json")
        runtime(z, "server/", assets)


def windows_guide(z, name):
    # Resolve source-tree links against the portable layout, reusing the HD media.
    guide = (ROOT / name).read_text(encoding="utf8")
    for source, packaged in {
        "studio/ltx/README.md": "ltx/README.md",
        "studio/voicestudio/README.md": "studio-pack/voicestudio/README.md",
        "gallery/cut-room.png": "Cut-Room.png",
        "gallery/scene.png": "Scene.png",
        "gallery/first-rain.mp4": "First-Rain-HD.mp4",
        "gallery/portrait.mp4": "Hindi-Portrait.mp4",
    }.items():
        guide = guide.replace(f"]({source})", f"]({packaged})")
    z.writestr("Orbit-Forge/" + name, guide)


def release(dest, assets):
    media = {"First-Rain-HD.mp4":"first-rain.mp4", "First-Rain-HD.srt":"first-rain.srt",
             "Hindi-Portrait.mp4":"portrait-mastered.mp4", "Sky-Harbor-QHD.mp4":"sky-harbor.mp4",
             "Sky-Harbor.glb":"sky-harbor.glb", "Hindi-Studio.wav":"hindi-studio.wav",
             "Cut-Room.png":"out/final-editor.png", "Scene.png":"out/shot-ui.png",
             "Mixer.png":"out/mixer-ui.png","Wide.png":"out/wide-ui.png"}
    for name,source in media.items():
        with (assets/source).open("rb") as f, (dest/name).open("xb") as o:
            shutil.copyfileobj(f,o)
    with zipfile.ZipFile(dest/"Orbit-Forge-Source.zip","x",compression=zipfile.ZIP_DEFLATED,compresslevel=5) as z:
        paths = [p for p in ROOT.iterdir() if p.is_file() and (p.suffix in (".go",".md",".mod",".txt") or p.name in (".gitattributes",".gitignore"))]
        for name in ["editor","films","studio","checks","examples","gallery"]:
            paths.extend(entries(ROOT/name))
        for p in sorted(paths):
            put(z,p,"orbitforge/"+p.relative_to(ROOT).as_posix())
    with zipfile.ZipFile(dest/"Orbit-Forge-Studio-Windows.zip","x",compression=zipfile.ZIP_DEFLATED,compresslevel=3) as z:
        runtime(z, "Orbit-Forge/", assets)
        for p in entries(ROOT/"studio/ltx"):
            put(z,p,"Orbit-Forge/ltx/"+p.name)
        put(z,ROOT/"studio/Open-Studio.cmd","Orbit-Forge/Open-Studio.cmd")
        for name in ["Orbit-Studio.html","Orbit-Forge.mcpb",*media]:
            put(z,dest/name,"Orbit-Forge/"+name)
        put(z,ROOT/"out/hindi-01.wav","Orbit-Forge/Hindi-Raw.wav")
        for name in ["README.md","STUDIO.md","START-HERE.txt","CLAUDE.md","SCENE.md","VALIDATION.md"]:
            windows_guide(z, name)
        for name in ["hello.mp4", "launch-short.mp4", "hello.glb", "tavi.png", "aurora.png"]:
            put(z, ROOT/"gallery"/name, "Orbit-Forge/gallery/"+name)
        for name in ["examples","films"]:
            for p in entries(ROOT/name):
                put(z,p,"Orbit-Forge/"+p.relative_to(ROOT).as_posix())
        for p,name in [("out/portrait.glb","portrait.glb"),(assets/"hindi-studio.wav","hindi.wav"),
                       ("out/voices12/takes/voice.wav","Voice-audition.wav"),("out/voices12/takes/dialogue.srt","Voice-audition.srt"),
                       ("out/voices12/key.csv","Voice-audition-key.csv"),("out/listen120/score.csv","Listening/score.csv"),
                       ("out/listen120/key.csv","Listening/key.csv"),("out/listen120/listening.json","Listening/listening.json")]:
            put(z,ROOT/p,"Orbit-Forge/"+name)
    with (dest/"SHA256SUMS.txt").open("x",encoding="utf8",newline="\n") as file:
        for p in sorted(dest.iterdir()):
            if p.name!="SHA256SUMS.txt" and p.is_file():
                print(f"{file_hash(p)}  {p.name}",file=file)


if __name__ == "__main__":
    parser=argparse.ArgumentParser()
    parser.add_argument("stage",choices=("bridge","release"))
    parser.add_argument("dest",type=Path)
    parser.add_argument("--assets",type=Path,default=ROOT/"out/fidelity")
    args=parser.parse_args()
    args.dest.mkdir(exist_ok=True,parents=True)
    (bridge if args.stage=="bridge" else release)(args.dest.resolve(),args.assets.resolve())
    for path in args.dest.iterdir():
        if path.is_file():
            print(path.name,path.stat().st_size)
