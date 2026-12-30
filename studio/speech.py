"""Isolated Kokoro inference worker. One process and model session per batch."""
import ctypes as c
import json
from pathlib import Path
import re
import sys
import wave

import espeakng_loader
import numpy as np
import onnxruntime as ort

root = Path(sys.executable).parent
vocab = json.loads((root / "config.json").read_text(encoding="utf8"))["vocab"]
styles = np.load(root / "voices-v1.0.bin", allow_pickle=False)
options = ort.SessionOptions()
options.intra_op_num_threads = 4
options.inter_op_num_threads = 1
session = ort.InferenceSession(str(root / "kokoro-v1.0.int8.onnx"), options,
                               providers=["CPUExecutionProvider"])
lib = c.CDLL(espeakng_loader.get_library_path())
lib.espeak_TextToPhonemes.restype = c.c_char_p
lib.espeak_TextToPhonemes.argtypes = [c.POINTER(c.c_char_p), c.c_int, c.c_int]
if lib.espeak_Initialize(2, 0, espeakng_loader.get_data_path().encode(), 0) < 0:
    raise RuntimeError("Could not initialize eSpeak NG")


def phonemes(text, lang):
    if lib.espeak_SetVoiceByName(lang.encode()) != 0:
        raise ValueError(f"Missing language {lang}")
    data = text.encode()
    ptr = c.c_char_p(data)
    clauses = []
    while ptr.value:
        previous = ptr.value
        part = lib.espeak_TextToPhonemes(c.byref(ptr), 1, 2)
        if part is None or ptr.value == previous:
            raise ValueError("Phonemization failed")
        clauses.append(part.decode())
    return re.sub(r"\([a-z-]+\)", "", " ".join(clauses))


def say(job):
    words = job["Spoken"]
    lang = job["Language"]
    voice = styles[job["Voice"]]
    clips = []
    for clause, stop in re.findall(r"([^.,!?;:।…]+)([.,!?;:।…]*)", words):
        if not clause.strip():
            continue
        parts = []
        # Switch languages at word boundaries for acronyms and English inserts.
        for segment in re.split(r"([A-Za-z][A-Za-z'\-]*(?: +[A-Za-z][A-Za-z'\-]*)*)", clause):
            if segment.strip():
                code = "hi" if re.search(r"[\u0900-\u097f]", segment) else (
                    "English (Great Britain)" if job["Voice"].startswith("b") else "en-us") if re.search("[A-Za-z]", segment) else lang
                parts.append(phonemes(segment.strip(), code))
        ipa = " ".join(parts) + stop.replace("।", ".").replace("…", ".")
        tokens = [vocab[p] for p in ipa if p in vocab]
        if not 1 <= len(tokens) <= 509:
            raise ValueError("Use one short, pronounceable clause at a time (1..509 phonemes)")
        samples = session.run(None, {"tokens": np.array([[0, *tokens, 0]], dtype=np.int64),
                                     "style": voice[len(tokens)].reshape(1, -1).astype(np.float32),
                                     "speed": np.array([job["Pace"]], dtype=np.float32)})[0].ravel()
        if not np.isfinite(samples).all():
            raise ValueError("Model output contains non-finite samples")
        indices = np.flatnonzero(np.abs(samples) > 0.005)
        if len(indices) < 80:
            raise ValueError("No speech detected")
        x = samples[max(0, indices[0]-600):indices[-1]+960].copy()
        n = min(180, len(x)//2)
        ramp = np.linspace(0, 1, n)
        x[:n] *= ramp
        x[-n:] *= ramp[::-1]
        clips.append(x)
        pause = 0.29 if "…" in stop else 0.18 if any(p in stop for p in ".!?।") else 0.09
        clips.append(np.zeros(round(24000 * pause)))
    if not clips:
        raise ValueError("The line has no speakable text")
    raw = np.concatenate(clips)
    # Character pitch trim also affects duration. The editor measures the WAV
    # after this step. Do not infer mouth timing from character counts.
    step = (2 ** (job["Pitch"] / 12)) / 2
    audio = np.interp(np.arange(0, len(raw), step), np.arange(len(raw)), raw)
    rms = np.sqrt(np.mean(audio ** 2))
    audio *= min(0.87 / max(0.001, np.max(np.abs(audio))), 0.127 / max(rms, 0.001))
    with wave.open(job["File"], "wb") as out:
        out.setparams((1, 2, 48000, 0, "NONE", ""))
        out.writeframes(np.rint(audio * 32767).astype("<i2").tobytes())


for request in json.load(sys.stdin):
    say(request)
