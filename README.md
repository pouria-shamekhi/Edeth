# Edeth

<p align="center">
  <img src="https://github.com/user-attachments/assets/ed72cfa5-a32e-44da-aa4b-34abf008565a" alt="Edeth Logo" width="200">
</p>

<p align="center">
  A modern multimedia studio for AI audio enhancement, watermark removal, smart video compression, and lossless FFmpeg editing.
</p>

<p align="center">
  <a href="https://github.com/pouria-shamekhi/Edeth/stargazers">
    <img src="https://img.shields.io/github/stars/pouria-shamekhi/Edeth?style=for-the-badge" alt="GitHub Stars">
  </a>
  <img src="https://img.shields.io/badge/Go-1.25+-00ADD8?style=for-the-badge&logo=go&logoColor=white" alt="Go">
  <img src="https://img.shields.io/badge/FFmpeg-Powered-007808?style=for-the-badge&logo=ffmpeg&logoColor=white" alt="FFmpeg">
  <img src="https://img.shields.io/badge/Docker-Ready-2496ED?style=for-the-badge&logo=docker&logoColor=white" alt="Docker">
</p>

---

## 📖 Overview

**Edeth** is a self-hosted multimedia processing studio designed to make advanced audio and video editing effortless.

It provides a dark-obsidian glassmorphism web interface for **AI neural noise reduction (RNNoise)**, **LUFS loudness normalization**, **audio watermark removal**, **smart target-size video compression**, **visual timeline trimming**, **audio extraction/merging**, and **subtitle processing** — all packed into a single zero-dependency Go binary or lightweight Docker container.

## 📸 Screenshots

<p align="center">
  <img src="https://github.com/user-attachments/assets/edfa2500-533a-429c-b558-51da635daff8" alt="Edeth Screenshot" width="85%">
</p>

## ✨ Features

- **Audio Watermark Removal:** Detect and remove repeating audio watermarks using FFT cross-correlation, least-squares phase cancellation, and spectral subtraction (supports MP3, WAV, FLAC, AAC, OGG, and custom `.srm` files).
- **AI Audio Enhancer (RNNoise & LUFS):** Clean speech and reduce background noise using an embedded **RNNoise (`arnndn`)** recurrent neural network model or adaptive FFT/Non-Local Means filters, paired with EBU R128 loudness normalization (`-14 LUFS` Streaming, `-16 LUFS` Podcast, `-23 LUFS` Broadcast). Preserves video streams losslessly (`-c:v copy`).
- **Interactive A/B Player & Waveform Visualizer:** Toggle instantaneously between original and processed audio during live playback, with canvas watermark markers and on-the-fly `.srm` to WAV streaming.
- **Smart Video Compressor:** Target exact file sizes with presets for **Discord (25 MB)**, **Telegram (50 MB)**, **Web 720p/1080p**, **Ultra Compact**, or custom MB limits using H.264 or H.265/HEVC.
- **Visual Media Trimming:** Cut audio or video files using an interactive dual-handle timeline range slider synced with live media preview and stream copy speed.
- **Audio Extraction & Merging:** Extract tracks to MP3, WAV, AAC, FLAC, or OGG, and merge or loop audio into videos with custom start offsets.
- **Subtitle Processing:** Burn subtitles permanently into video (hardsub) or embed selectable subtitle streams (softsub) for SRT, ASS, SSA, and VTT.
- **Real-Time SSE Terminal & Direct Download:** Monitor live FFmpeg `stderr` logs and progress via Server-Sent Events, upload large files with O(1) RAM streaming, and download outputs directly from any browser.
- **Docker Support:** Multi-stage Alpine container with latest Go, FFmpeg, and subtitle fonts preconfigured.

## ⚡ Performance

Edeth uses FFT-based cross-correlation to detect repeating audio watermarks efficiently.

In the reported benchmark, the system achieved the following results:

| Metric | Result |
|---|---:|
| Precision | 99.2% |
| Recall | 98.8% |
| Average SNR Improvement | +18.4 dB |
| Processing Time | 1.8 seconds |

**Benchmark conditions:** A 4-minute stereo audio track at 44.1 kHz with five watermark occurrences, tested on an Intel Core i7-12700H with 16 GB RAM.

*Results are based on a specific test environment and dataset. Actual performance may vary depending on the input file and hardware.*

## 🚀 Getting Started

### Prerequisites

Before running Edeth natively, make sure you have:

- Go 1.25 or later (tested on Go 1.27)
- FFmpeg 6.0 or later (tested on FFmpeg 9.0)
- Git

### Installation

Clone the repository:

```bash
git clone https://github.com/pouria-shamekhi/Edeth.git
cd Edeth
```

### Run with Docker (Recommended)

Build and start the application without installing Go or FFmpeg locally:

```bash
docker compose up --build -d
```

### Run Locally

Make sure Go and FFmpeg are installed, then run:

```bash
go run .
```

Once the application starts, open your browser and visit:

```text
http://localhost:8420
```

## ⚙️ How It Works

Edeth combines native Go signal processing, embedded neural models, and FFmpeg pipelines:

1. **Watermark Removal:**
   - **Signal Analysis:** Decodes audio (including planar float32 `.srm` files) and detects repeating watermark patterns via FFT cross-correlation.
   - **Phase Cancellation & Spectral Subtraction:** Computes optimal gain/alignment and subtracts the watermark while preserving underlying music.
2. **AI Audio Enhancement:**
   - Extracts the embedded `sh.rnnn` RNNoise model and processes audio at 48 kHz through FFmpeg's `arnndn` neural network filter, followed by EBU R128 `loudnorm`.
3. **Video & Container Operations:**
   - Streams uploads directly to disk with O(1) RAM, executes FFmpeg with live `stderr` parsing, and serves media via HTTP Range requests (`/api/stream`) and direct downloads (`/api/download`).

## 🔌 API Endpoints

Edeth provides a REST API for file management and multimedia processing.

### File Management

| Method | Endpoint | Description |
|---|---|---|
| `POST` | `/api/upload` | Stream-upload a media file directly to disk (O(1) RAM) |
| `GET` | `/api/browse` | Browse files and directories |
| `GET` | `/api/drives` | Get available drives and quick-access locations |
| `GET` | `/api/media-info` | Retrieve media file metadata and duration |
| `GET` | `/api/stream` | Stream media files with HTTP Range support & on-the-fly `.srm` to WAV decoding |
| `GET` | `/api/download` | Download processed output files directly (`Content-Disposition: attachment`) |

### Media Processing

| Method | Endpoint | Description |
|---|---|---|
| `POST` | `/api/watermark/remove` | Remove audio watermarks |
| `POST` | `/api/audio/enhance` | AI RNNoise neural denoise, FFT/NLM denoise & LUFS loudness normalization |
| `POST` | `/api/subtitle/add` | Add or burn subtitles into videos |
| `POST` | `/api/trim` | Trim audio or video files |
| `POST` | `/api/audio/extract` | Extract audio from video files |
| `POST` | `/api/audio/merge` | Merge or mix audio with video |
| `POST` | `/api/video/compress` | Compress videos with target size presets or CRF settings |

### Task Progress

| Method | Endpoint | Description |
|---|---|---|
| `GET` | `/api/progress/{taskId}` | Receive real-time progress and live `stderr` logs using Server-Sent Events (SSE) |

**Note:** Media processing endpoints return a task ID that can be used to monitor the operation through the progress endpoint.

## 🛠️ Built With

<p>
  <img src="https://img.shields.io/badge/Go-00ADD8?style=flat-square&logo=go&logoColor=white" alt="Go">
  <img src="https://img.shields.io/badge/FFmpeg-007808?style=flat-square&logo=ffmpeg&logoColor=white" alt="FFmpeg">
  <img src="https://img.shields.io/badge/Docker-2496ED?style=flat-square&logo=docker&logoColor=white" alt="Docker">
  <img src="https://img.shields.io/badge/JavaScript-F7DF1E?style=flat-square&logo=javascript&logoColor=black" alt="JavaScript">
</p>

- **Go (1.25+ / 1.27):** Zero-dependency backend, DSP watermark engine, and embedded assets
- **FFmpeg & RNNoise:** Audio/video processing and embedded neural noise reduction (`arnndn`)
- **JavaScript, HTML & CSS:** Dark obsidian glassmorphism UI with canvas waveform & A/B player
- **Docker:** Multi-stage Alpine containerization and deployment

---

<p align="center">
  Made with Go and FFmpeg.
</p>
