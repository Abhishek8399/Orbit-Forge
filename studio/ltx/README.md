# Local video generation with Lightricks

Orbit Forge Studio includes the unmodified [Lightricks LTX-2 source archive](https://github.com/Lightricks/LTX-2/tree/c3a7efb18256cba2d76cc32f5b47811d7c9ad642) at revision `c3a7efb18256cba2d76cc32f5b47811d7c9ad642` under [Apache 2.0](LICENSE). The archive SHA-256 is `bd99c12eaf47bd6e70dc7911016d4dd242ad5a8c05069989b869fcc0ed920b06`. The installer verifies it before extracting under LTX-2. This optional engine is separate from the local 3D renderer. The video is an additional editable MP4, without generated 3D geometry or a skeleton.

## Before installing

The five LTX-2.5 model files require roughly 66 GiB in addition to Python, PyTorch, temporary space and any detailing model. Review [model access and terms](https://huggingface.co/Lightricks/LTX-2.5) and the [LTX-2.x Community License](LICENSE-2_x) before downloading. The package ships no weights or account information. On Windows, use a suitable CUDA-capable workstation for practical inference. The pinned pipeline chooses CUDA, MPS or CPU. Intel Iris Xe does not provide CUDA. CPU or disk offload moves weights and does not guarantee a fast or feasible render.

## Optional setup on Windows x64

Use a short writable location such as `C:\Orbit-Forge`. Open PowerShell in the folder with orbitforge.exe. Python 3.12, uv and the Hugging Face CLI are only required for this optional installation. The installer uses the upstream frozen dependency lock in a private virtual environment. It never installs packages into Orbit Forge's speech or graphics runtime.

```powershell
python .\ltx\setup_ltx.py --install
```

If you have already extracted the source, run `uv sync --frozen --package ltx-pipelines` from `ltx\LTX-2` to finish installation. Return to the application folder. Authenticate with the model provider through its own CLI if required, never by pasting a credential into a prompt or a film. Download the permitted files into this exact folder structure.

```powershell
hf download Lightricks/LTX-2.5 diffusion_models/ltx-2.5-22b-distilled-transformer-bf16.safetensors text_encoders/gemma4-12b-with-proj-ltx-2.5-bf16.safetensors vae/ltx-2.5-video-vae-bf16.safetensors vae/ltx-2.5-audio-vae-bf16.safetensors latent_upscale_models/ltx-2.5-latent-spatial-upscaler-x2-bf16-1.0.safetensors --local-dir .\ltx\models\ltx-2.5
```

To enable the optional DFR detailing pass, also review the [detailing model](https://huggingface.co/Lightricks/LTX-2.5-22b-IC-LoRA-Pixel-Spatial-Upscaler) before using this command.

```powershell
hf download Lightricks/LTX-2.5-22b-IC-LoRA-Pixel-Spatial-Upscaler ltx-2.5-22b-ic-lora-pixel-spatial-upscaler-x2-1.0.safetensors --local-dir .\ltx\models\ltx-2.5\loras
```

## Make a shot

1. Start **Open-Studio.cmd**, select **Edit → LTX**, and check the installation status. File presence alone cannot verify GPU support or checkpoint compatibility.
2. Choose prompt-only or the current rendered frame. A starting frame includes the visible grade, titles and overlays. Remove anything you do not want baked into the generation. Use a matching aspect ratio.
3. Describe the subject, motion, camera, light and desired ambient sound. Start with 49 frames and Distilled. Keep the seed when comparing prompts. Larger frames, longer clips and DFR use more resources.
4. Choose **Generate and append**. Studio runs the pinned Python entry point locally with model downloads disabled. It checks MP4 timing before adding the take. Cancel stops the job. The timeline is unchanged on error.
5. Review the sound and continuity. Turn down the clip volume if using your own dialogue. Select **Collect project** to retain generated media and the cut. Keep native 3D shots for pose and camera edits.

The application caps a single generation at four hours. Unsupported drivers, missing packages, insufficient RAM or GPU memory can stop a job. The extraction, arguments and missing-engine behavior were tested here. A real weight-backed generation still needs hardware validation.
