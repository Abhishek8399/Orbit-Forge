# Local studio pack

The optional Windows x64 pack is assembled for local use from the exact upstream downloads and SHA-256 digests in [pack.lock.json](pack.lock.json). Keep the supplied licenses and notices. Review the individual terms and corresponding source obligations before redistributing a built pack. The Go engine does not download, install or upload anything during rendering.

- [CPython embeddable distribution](https://www.python.org/downloads/release/python-31210/) includes its PSF license.
- [Kokoro-82M](https://huggingface.co/hexgrad/Kokoro-82M) weights, vocabulary and voice data, Apache 2.0. The quantized conversion and style archive come from [kokoro-onnx model files v1.0](https://github.com/thewh1teagle/kokoro-onnx/releases/tag/model-files-v1.0). [Voice documentation](https://huggingface.co/hexgrad/Kokoro-82M/blob/main/VOICES.md) includes the training quality notes. No reference recordings or voice cloning.
- [eSpeak NG](https://github.com/espeak-ng/espeak-ng) and its language data are subject to GPL terms. [espeakng-loader](https://pypi.org/project/espeakng-loader/0.2.4/) supplies a prebuilt library. Keep this optional runtime separate. Obtain corresponding source for your build and satisfy all applicable notices and distribution requirements before sharing binaries.
- [ONNX Runtime](https://github.com/microsoft/onnxruntime), [NumPy](https://numpy.org/), [ModernGL](https://github.com/moderngl/moderngl), [glcontext](https://github.com/moderngl/glcontext), packaging, flatbuffers and protobuf retain their own licenses in the extracted wheels. This is an isolated runtime for the included workers, not a general Python installation.

Use only trusted packs you build or independently verify. A pack contains executable code. Never set its path from a film or an untrusted project.
