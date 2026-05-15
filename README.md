# Musubi Matrix

> **NOTE — THEORETICAL / REFERENCE CODE**
>
> This repository contains no proprietary secrets. The routines that read or write the encrypted factory song database and CDG lyric data require two keys that are not included here:
>
> - `MUSUBI_DB_KEY` — the SQLCipher passphrase for `MusubiDevice.db`
> - `MUSUBI_CDG_KEY` — the XOR key (hex) used for CDG lyric data inside HMC files
>
> Without these environment variables set, the code will fail fast on any operation that touches the encrypted database or CDG content. Obtaining the correct values is left entirely to the reader and is outside the scope of this project. Treat this repo as a study of the file formats and workflow, not a drop-in tool.
>
> **WARNING — USE AT YOUR OWN RISK**
>
> This software directly reads and writes to the karaoke machine's hard drive, including its encrypted song database and media files. It may contain bugs that corrupt data, destroy your song library, or render the drive unreadable by the machine. **The author assumes absolutely no responsibility for any data loss, drive corruption, bricked devices, or any other damage resulting from the use of this software.**
>
> **Before using Musubi Matrix, you should create a full block-level backup of your drive** (e.g., `dd if=/dev/sdb of=musubi_backup.img bs=4M status=progress`). A block-level image captures the entire disk — partition table, filesystem, and all data — so you can restore it exactly as it was if anything goes wrong. A file-level copy is not sufficient; the encrypted database and HMC file layout must be preserved byte-for-byte. **If you don't have a backup and something breaks, you have no way to recover.**
>
> You have been warned. Proceed at your own risk.

A web-based HDD manager for the Musubi KHD1000 karaoke machine. Replaces the defunct Musubi Media "Song HDD Manager" with a modern tool that works over the network or with the drive connected locally.

Musubi Matrix can manage the entire song library: browse, search, edit metadata, add new songs (with CDG→HMC conversion), delete songs, manage user media, and create backups.

## Screenshots

![Song browser](images/songs.png)
*Song browser with search, type/genre/language badges, and pagination*

![Add new song](images/add_song.png)
*Add a new song — title and artist auto-populate from the selected filename*

![Duplicate detection](images/add_song_conflict.png)
*Duplicate detection prompts to add as new, replace existing, or cancel*

![Bulk import](images/bulk_import.png)
*Bulk import scans a folder for CDG+MP3 pairs with per-song type, genre, and language controls*

![User media](images/user_media.png)
*User media management for MP4/MP3 files*

![Backup](images/backup.png)
*Database backup, full backup, and song list export*

![System](images/system.png)
*System tab showing connection info, database statistics, and save state*

## Features

- **Factory Song Management** — Browse, search, edit all 34 metadata fields, delete, and add new songs
- **CDG to HMC Conversion** — Upload CDG+MP3 pairs and automatically convert to the machine's HMC format with encrypted lyrics
- **User Media Management** — Browse, edit, delete, and upload user MP4/MP3 files
- **Inline Song Editor** — Click any song to expand a full metadata editor (title, artist, genre, language, and all other fields)
- **Database Backup** — Full filesystem backup or database-only backup
- **Song List Export** — Export as CSV, JSON, or pipe-delimited text
- **Two Connection Modes** — ADB (network, machine stays running) or Local (USB-attached drive)

## Quick Start

### Prerequisites

- Go 1.22+ (to build)
- `adb` (for ADB mode)
- `sqlcipher` CLI (for local drive mode — installed on the machine already for ADB mode)

### Build

```bash
make build
```

### Run — ADB Mode (over the network)

Connect to the karaoke machine while it's running. You can specify the IP explicitly, or omit it and let the tool find the machine automatically:

```bash
# Explicit IP
./musubi-matrix -adb 192.168.0.29

# Autodiscovery — scans the local network for a Musubi device
./musubi-matrix
```

On first run, autodiscovery scans the subnet for a device with ADB on port 5555 and verifies it has the Musubi directory structure. The discovered IP is saved to `matrix.json` next to the binary so subsequent starts reconnect immediately.

### Run — Local Mode (USB drive)

Remove the HDD, connect it via USB enclosure, mount it, then:

```bash
./musubi-matrix -drive /mnt/musubi
```

### Access the Web UI

Open `http://localhost:8080` in any browser.

## Connection Modes

### ADB Mode

```
[Your Computer] ——— Network ———→ [Musubi KHD1000]
  Running Matrix                    Running, ADB enabled
  Port 8080                         IP: 192.168.0.29
```

- Machine stays running — manage songs live
- Database decryption happens on the device (using its built-in `sqlcipher`)
- File transfers via `adb pull/push`
- Changes are written back when you click "Save" or close the app

### Local Mode

```
[Your Computer] ——— USB ———→ [Musubi HDD]
  Running Matrix                Mounted at /mnt/musubi
  Port 8080                     Direct filesystem access
```

- Machine is off — HDD physically removed
- Requires `sqlcipher` CLI installed locally (`apt install sqlcipher` or `brew install sqlcipher`)
- Direct filesystem access — fastest for bulk operations
- Changes written directly to the drive

#### Mounting the Drive

The Musubi HDD has an MBR partition table with a FAT32 data partition (partition 5). When connected via USB enclosure, the system may or may not auto-mount it.

**Find the device:**
```bash
# List connected drives
lsblk

# Look for the Musubi drive (typically ~240GB)
# It will appear as /dev/sdb, /dev/sdc, etc.
```

**Find the partition:**
```bash
# Show partition table
sudo fdisk -l /dev/sdb

# Look for the FAT32 partition (Type: W95 FAT32)
# Note the start sector (typically 4096)
```

**Mount with write permissions:**
```bash
sudo mkdir -p /mnt/musubi

# If the system sees individual partitions (e.g., /dev/sdb5):
sudo mount -o rw,uid=$(id -u),gid=$(id -g) /dev/sdb5 /mnt/musubi

# If only the raw device is visible, use the offset:
# offset = start_sector × 512 (e.g., 4096 × 512 = 2097152)
sudo mount -o rw,offset=2097152,uid=$(id -u),gid=$(id -g) /dev/sdb /mnt/musubi
```

**Mount a disk image (backup file):**
```bash
sudo mount -o loop,rw,offset=2097152,uid=$(id -u),gid=$(id -g) /path/to/musubi_backup.img /mnt/musubi
```

**Important mount options:**
- `rw` — read-write access (required for adding/editing songs)
- `uid=$(id -u),gid=$(id -g)` — lets your user write to the FAT32 filesystem without sudo
- `offset=2097152` — skips the MBR to reach the FAT32 data partition (only needed if the OS doesn't detect partitions automatically)

**Verify the mount:**
```bash
ls /mnt/musubi/
# Should show: KARAOKE  SONG  USER  REC  LOST.DIR  SYSTEM~1
```

**Unmount when done:**
```bash
sudo umount /mnt/musubi
```

**macOS:** Use [macFUSE](https://osxfuse.github.io/) + [FUSE-ext2](https://github.com/alperakcan/fuse-ext2) or [Paragon ExtFS](https://www.paragon-software.com/home/extfs-mac/) for write access. The FAT32 partition may mount automatically — check `/Volumes/` for the drive.

**Windows:** The FAT32 partition should mount automatically in File Explorer. Note the drive letter (e.g., `E:\`) and use it as the path: `musubi-matrix -drive E:\`

## Adding Songs

### Factory Songs (CDG+MP3 → HMC)

1. Go to the **Songs** tab
2. Click **Add Song**
3. Upload the MP3 file (required) and CDG file (optional, for lyrics)
4. Fill in metadata: title, artist, genre, language
5. Click **Upload**

The tool automatically:
- Assigns the next available song number
- Encrypts the CDG lyrics with the HMC XOR key
- Builds the 2048-byte HMC header with UTF-16-LE metadata
- Creates the HMC file at the correct path on the drive
- Inserts the database entry

### Bulk Import (CDG+MP3 folder)

1. Go to the **Songs** tab
2. Click **Bulk Import**
3. Enter the path to a local folder containing MP3 files (with optional matching CDG files)
4. Click **Scan Folder** — the tool recursively finds all MP3+CDG pairs and shows a preview
5. Each song shows title/artist (parsed from filename), format badges, and per-song dropdowns for song type, genre, and language
6. Duplicate detection flags songs that already exist in the database (shown in red, unchecked by default)
7. Check/uncheck songs to include or exclude them
8. Click **Import N songs** to import the selected songs

Filename format: `Title - Artist.mp3` (with matching `Title - Artist.cdg`) or `Title-Artist.mp3`.

### User Media (MP4/MP3)

1. Go to the **User Media** tab
2. Click **Add Media**
3. Upload the file and set title/artist
4. Click **Upload**

## Project Structure

```
cmd/matrix/
  main.go                  Entry point, CLI flags, mode detection, discovery
  web/                     Embedded web frontend
internal/
  hdd/
    hdd.go                 HDD interface (abstraction layer)
    adb.go                 ADB backend (network commands)
    discover.go            Network discovery (ADB port scan + KARAOKE verify)
    local.go               Local backend (filesystem operations)
  config/
    config.go              Persistent config (last known host)
  songdb/
    songdb.go              Database operations (decrypt, query, encrypt)
    schema.go              Song/UserSong structs (all 34 fields)
  hmc/
    hmc.go                 HMC file format (read, create, extract)
    cdg.go                 CDG lyric encryption/decryption
  backup/
    backup.go              Backup and restore operations
api/                       HTTP API handlers
```

## Compatible Devices

- Musubi Media KHD1000
- Possibly other Kumyoung models using the same HMC format and database schema

## License

MIT
