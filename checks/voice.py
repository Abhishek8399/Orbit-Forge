"""Run with bin/studio-pack/python.exe -I -B checks/voice.py."""
from pathlib import Path
import hashlib
import runpy
import numpy as np

root = Path(__file__).resolve().parents[1]
source = root / "studio/voicestudio/finish.py"
pack = root / "bin/studio-pack/voicestudio/finish.py"
assert source.read_bytes() == pack.read_bytes()
assert hashlib.sha256(source.read_bytes()).hexdigest() in (root / "voice_finish.go").read_text()
fx = runpy.run_path(str(source))
finish = fx["finish"]
silence = bytes(96000)
assert all(finish(silence, p) == silence for p in ("studio", "warm", "clear", "raw"))
x = np.zeros(48000 * 8, dtype=np.int16)
for start, peak in [(0, 22500), (144000, 2200), (288000, 16500)]:
    x[start:start+96000] = np.rint(peak * np.sin(2 * np.pi * 173 * np.arange(96000) / 48000))
x[262143:262145] = [32767, -32768]
raw = x.astype("<i2").tobytes()
assert finish(raw, "raw") == raw
outputs = []
for p in ("studio", "warm", "clear"):
    y = np.frombuffer(finish(raw, p), dtype="<i2")
    assert len(x) == len(y)
    assert np.max(abs(y.astype(float))) <= 32767 * 10 ** (-1.5 / 20) + 1
    assert not np.any(y[100000:130000])
    rms = lambda segment: np.sqrt(np.mean(np.square(segment.astype(float))))
    assert rms(y[10000:90000]) / rms(y[150000:230000]) < 9
    outputs.append(y)
assert not np.array_equal(outputs[0], outputs[1])
assert not np.array_equal(outputs[1], outputs[2])
for payload in (b"", b"x"):
    try:
        finish(payload, "studio")
    except ValueError:
        continue
    raise AssertionError("Invalid PCM accepted")
print("Verified silence, bypass, speech-level correction, limiter ceiling, chunk edges, length and independent presets.")
