# SPDX-License-Identifier: AGPL-3.0-only
# Derived from VoiceStudio by debpalash and contributors.
# https://github.com/debpalash/VoiceStudio/blob/4b37b4c09926a29c7aadf6ba0092b45e30235863/backend/services/audio_dsp.py
# Modified for Orbit Forge on 2026-12-30. NumPy arrays replace tensors.
# Added standalone PCM interface, speech EQ and bounded finishing presets.
# Distributed without warranty. See LICENSE alongside this file.
"""Read mono 48 kHz signed 16-bit PCM on stdin and write it on stdout."""
import argparse
import sys

import numpy as np


_CHUNK_SAMPLES = 1 << 18


def _box_mean(values, width: int):
    """Centered moving average over ``width`` frames, shrinking at the edges."""

    n = values.shape[0]
    csum = np.concatenate(([0.0], np.cumsum(values)))
    lo = np.clip(np.arange(n) - width // 2, 0, n)
    hi = np.clip(np.arange(n) + width - width // 2, 0, n)
    return (csum[hi] - csum[lo]) / np.maximum(hi - lo, 1)


def level_speech(
    audio_tensor: np.ndarray,
    sample_rate: int,
    *,
    target_db: float | None = None,
    window_ms: float = 400.0,
    amount: float = 0.7,
    max_gain_db: float = 8.0,
    smooth_ms: float = 200.0,
) -> np.ndarray:
    """Even out phrase-to-phrase loudness without touching syllable dynamics.

    A slow leveler, not a compressor (#3412). Speech is told apart from pauses
    and tails with a short 50 ms gate, then each speech frame's loudness is
    the mean of the *speech* frames within ``window_ms``, so a phrase ending
    into silence is not measured as quieter. Each passage moves ``amount`` of
    the way toward the take's speech average, by at most ``max_gain_db``.
    Pauses, breaths and decay tails hold the gain of the speech before them,
    so they are never boosted toward speech level (the padded, reverberant
    sound of the old compressor). The gain is smoothed over ``smooth_ms`` in
    both directions, so it cannot follow single syllables: peaks keep their
    shape and the gain never "breathes" between words.

    Level-independent (only relative levels matter, plus the optional fixed
    ``target_db`` for the speech average), pure numpy and processed in blocks
    of ``_CHUNK_SAMPLES``. A silent clip is returned unchanged.
    """
    if audio_tensor.size == 0:
        return audio_tensor

    source = audio_tensor
    n = source.shape[-1]
    flat = source.reshape(-1, n)
    hop = max(1, int(sample_rate * 0.01))
    step = max(1, _CHUNK_SAMPLES // hop) * hop
    frames = -(-n // hop)
    frame_power = np.empty(frames)
    for start in range(0, n, step):
        power = (flat[:, start:start + step].astype(float, copy=False) ** 2).mean(axis=0)
        count = -(-power.shape[0] // hop)
        padded = np.zeros(count * hop)
        padded[:power.shape[0]] = power
        first = start // hop
        frame_power[first:first + count] = padded.reshape(count, hop).mean(axis=1)

    # Speech gate like EBU R128 on a short 50 ms window, which keeps tails and
    # pauses out of it: a floor 40 dB under the loudest moment (never below
    # -70 dBFS), then a relative gate 25 dB under the speech average. Both are
    # relative, so the result does not depend on input level. A clip that
    # never rises above the -50 dBFS silence floor shared with
    # normalize_audio is left alone.
    short_power = _box_mean(frame_power, 5)
    short_db = 10.0 * np.log10(short_power + 1e-20)
    if not short_db.max() > -50.0:
        return audio_tensor
    floor_db = max(-70.0, short_db.max() - 40.0)
    average_db = 10.0 * np.log10(short_power[short_db > floor_db].mean())
    speech = short_db > max(floor_db, average_db - 25.0)
    speech_db = 10.0 * np.log10(frame_power[speech].mean() + 1e-20)

    win = max(1, round(window_ms / 10.0))
    speech_power = _box_mean(np.where(speech, frame_power, 0.0), win)
    speech_share = _box_mean(speech.astype(float), win)
    level_db = 10.0 * np.log10(speech_power / np.maximum(speech_share, 1e-12) + 1e-20)

    gain_db = np.clip(amount * (speech_db - level_db), -max_gain_db, max_gain_db)
    if target_db is not None:
        gain_db += target_db - speech_db
    # Hold the last speech gain across pauses (leading pauses take the first).
    idx = np.where(speech, np.arange(frames), -1)
    idx = np.maximum.accumulate(idx)
    idx[idx < 0] = int(np.argmax(speech))
    gain_db = gain_db[idx]

    alpha = np.exp(-1.0 / max(1.0, smooth_ms / 10.0))
    for order in (slice(None), slice(None, None, -1)):  # zero-phase smoothing
        g = gain_db[order].copy()
        for i in range(1, frames):
            g[i] = alpha * g[i - 1] + (1.0 - alpha) * g[i]
        gain_db[order] = g

    centers = np.arange(frames) * hop + hop / 2.0
    out = np.empty_like(flat)
    for start in range(0, n, step):
        stop = min(n, start + step)
        gain = 10.0 ** (np.interp(np.arange(start, stop), centers, gain_db) / 20.0)
        out[:, start:stop] = (flat[:, start:stop].astype(float, copy=False) * gain)
    return out.reshape(source.shape)


def _window_min(values, before: int, after: int):
    """Minimum of ``values[i - before : i + after + 1]`` for every i, in O(n).

    van Herk/Gil-Werman: block-wise prefix and suffix minima, so it stays
    linear without SciPy.
    """

    width = before + after + 1
    n = values.shape[0]
    tail = (-(n + width - 1)) % width
    padded = np.pad(values, (before, after + tail), constant_values=np.inf)
    blocks = padded.reshape(-1, width)
    prefix = np.minimum.accumulate(blocks, axis=1).ravel()
    suffix = np.minimum.accumulate(blocks[:, ::-1], axis=1)[:, ::-1].ravel()
    start = np.arange(n)
    return np.minimum(suffix[start], prefix[start + width - 1])


def peak_limit(
    audio_tensor: np.ndarray,
    sample_rate: int,
    *,
    threshold_db: float = -1.0,
    lookahead_ms: float = 5.0,
    release_ms: float = 40.0,
) -> np.ndarray:
    """Look-ahead peak limiter: a ceiling, nothing else (#3412).

    pedalboard's ``Limiter`` (JUCE) is not a ceiling: it puts a fixed 4:1,
    2 ms compressor at -10 dBFS in front of the brickwall and adds makeup
    gain, so every speech peak between -10 and 0 dBFS was flattened. This one
    leaves audio below ``threshold_db`` bit-identical and only dips the gain
    around samples that would cross it: the dip starts at most
    ``lookahead_ms`` before an over and holds ``release_ms`` after it, then
    ramps back. The gain is a moving average (radius r) of a minimum taken
    over r ahead and r + hold behind, so every averaged value is at or below
    the gain each over needs and the output never exceeds the ceiling.
    Processed in overlapping blocks of ``_CHUNK_SAMPLES``; the result equals
    a single pass.
    """
    if audio_tensor.size == 0:
        return audio_tensor

    source = audio_tensor
    n = source.shape[-1]
    flat = source.reshape(-1, n)
    ceiling = 10.0 ** (threshold_db / 20.0)
    step = max(1, _CHUNK_SAMPLES)
    if not any(np.max(np.abs(flat[:, s:s + step])) > ceiling for s in range(0, n, step)):
        return audio_tensor

    ramp = max(1, int(sample_rate * lookahead_ms / 2000.0))
    hold = max(0, int(sample_rate * release_ms / 1000.0))
    before, after = 2 * ramp + hold, 2 * ramp  # samples one output depends on
    out = flat.copy()
    for start in range(0, n, step):
        stop = min(n, start + step)
        lo, hi = max(0, start - before), min(n, stop + after)
        block = flat[:, lo:hi].astype(float, copy=False)
        gain = np.minimum(1.0, ceiling / np.maximum(np.abs(block).max(axis=0), 1e-12))
        if gain.min() >= 1.0:
            continue
        held = _window_min(gain, ramp + hold, ramp)
        csum = np.concatenate(([0.0], np.cumsum(np.pad(held, ramp, mode="edge"))))
        smooth = (csum[2 * ramp + 1:] - csum[:-(2 * ramp + 1)]) / (2 * ramp + 1)
        keep = slice(start - lo, stop - lo)
        applied = np.minimum(smooth, gain)[keep]  # min() only absorbs float rounding
        out[:, start:stop] = (block[:, keep] * applied)
    return out.reshape(source.shape)


def tone(samples, preset):
    # A symmetric, windowed FIR keeps plosives and consonants in time.
    hz = [0, 42, 91, 160, 320, 650, 1700, 3300, 5100, 7400, 11000, 16000, 24000]
    gains = {
        "studio": [-42, -10, -1, .7, -.55, 0, .4, 1.35, .35, -.75, .35, 0, -3],
        "warm": [-42, -9, -.2, 1.8, .45, 0, .1, .7, 0, -1.5, -.6, -1, -4],
        "clear": [-42, -13, -2, -.2, -1.1, 0, 1, 2.1, .8, -.9, .5, .3, -3],
    }[preset]
    bins = np.fft.rfftfreq(2048, 1/48000)
    kernel = np.fft.fftshift(np.fft.irfft(10 ** (np.interp(bins, hz, gains) / 20)))
    kernel = kernel[512:1537] * np.hanning(1025)
    padded = np.pad(samples, (512, 512), mode="reflect")
    # Process overlapping windows to keep a bounded FFT working set.
    block = 32768
    fft_size = 65536
    response = np.fft.rfft(kernel, n=fft_size)
    result = np.empty_like(samples)
    for i in range(0, len(samples), block):
        window = padded[i:i + block + 1024]
        filtered = np.fft.irfft(np.fft.rfft(window, n=fft_size) * response)
        result[i:i + block] = filtered[1024:len(window)]
    return result


def finish(data, preset):
    if not data or len(data) % 2 or len(data) > 24 * 1024 * 1024:
        raise ValueError("Expected 1..12582912 samples of mono 48 kHz PCM16")
    x = np.frombuffer(data, dtype="<i2").astype(float) / 32768
    if preset == "raw" or np.max(np.abs(x)) < .003:
        return data
    shaped = tone(x, preset)
    leveled = level_speech(shaped, 48000, amount=.54, max_gain_db=5.0)
    # Use active speech for the fixed gain and bound the lift on quiet recordings.
    power = np.square(leveled)
    onset = max(1e-6, float(power.max()) * .0001)
    active = power[power > onset]
    if not active.size:
        return data
    gain = np.clip(.158 / np.sqrt(active.mean()), .48, 2.0)
    y = peak_limit(leveled * gain, 48000, threshold_db=-1.5, release_ms=54)
    if y.shape != x.shape or not np.isfinite(y).all():
        raise ValueError("Invalid voice output")
    return np.rint(y * 32767).astype("<i2").tobytes()


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("preset", choices=["raw", "studio", "warm", "clear"])
    payload = sys.stdin.buffer.read(24 * 1024 * 1024 + 1)
    sys.stdout.buffer.write(finish(payload, parser.parse_args().preset))
