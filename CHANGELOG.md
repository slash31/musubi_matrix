# Changelog

All notable changes to this project will be documented in this file.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.1.0/),
and this project adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## [0.0.2] - 2026-05-14

### Added
- Automatic device discovery — running `musubi-matrix` with no flags scans the local network for a Musubi device on ADB port 5555 and connects automatically
- Last-known host persistence in `matrix.json` next to the binary — subsequent starts reconnect immediately without scanning

## [0.0.1] - 2026-04-11

### Added
- Initial release of Musubi Matrix
- Web-based HDD manager for Musubi KHD1000 karaoke machines
- Two connection modes: ADB (network) and Local (USB-attached drive)
- Factory song management: list, search, view all 34 metadata fields, edit, delete, add new songs
- User media management: list, search, edit, delete, upload
- CDG+MP3 to HMC conversion for adding factory songs (with CDG lyric encryption)
- Bulk import: scan a folder of CDG+MP3 files with per-song type, genre, and language controls
- Duplicate detection on add — prompts to add as new, replace existing, or cancel
- Auto-populate title and artist from selected filename
- HMC file format parser and builder
- Database backup (DB-only and full filesystem)
- Song list export (CSV, JSON, pipe-delimited text)
- Dark theme web UI with inline song editor
- SQLCipher database decryption via device-side or local CLI (key supplied by user via `MUSUBI_DB_KEY`)
- Cross-platform release builds via `make release`

### Technical
- Pure Go with no CGo dependencies (uses sqlcipher CLI for encryption)
- HDD abstraction layer supporting both ADB and local filesystem backends
- Encrypted factory DB decrypted on-device (ADB mode) or locally (drive mode)
- CDG XOR encryption using a user-supplied key (`MUSUBI_CDG_KEY`)
- HMC header construction with UTF-16-LE metadata encoding
