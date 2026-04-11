#!/usr/bin/env python3
"""Extract factory Musubi HMC files into MP3 + CDG pairs.

Usage: extract_hmc.py <source-dir> <output-dir>
  <source-dir>  e.g. /mnt/musubi/SONG
  <output-dir>  e.g. /mnt/aaron/musubi_backups  (English/ and Spanish/ will be created)
"""
import os
import re
import struct
import sys
from concurrent.futures import ThreadPoolExecutor, as_completed
from pathlib import Path
from threading import Lock


def _load_cdg_key() -> bytes:
    raw = os.environ.get("MUSUBI_CDG_KEY", "").strip()
    if not raw:
        sys.exit("MUSUBI_CDG_KEY is not set; see README for configuration")
    try:
        k = bytes.fromhex(raw)
    except ValueError as e:
        sys.exit(f"MUSUBI_CDG_KEY is not valid hex: {e}")
    if not k:
        sys.exit("MUSUBI_CDG_KEY decodes to zero bytes")
    return k


CDG_KEY = _load_cdg_key()
MP3_START = 0x800
ENGLISH_MAX_SONGNO = 1331
WORKERS = 6

# Filesystem-unsafe characters on vfat/ntfs/ext4 mixed-use scenarios
_BAD = re.compile(r'[<>:"/\\|?*\x00-\x1f]')

def sanitize(name: str) -> str:
    name = name.strip().replace('\u0000', '')
    name = _BAD.sub('_', name)
    name = name.rstrip('. ')   # Windows disallows trailing dot/space
    return name or 'Untitled'

def parse_header(buf: bytes):
    song_no = struct.unpack('>I', buf[0x000:0x004])[0]
    title   = buf[0x00C:0x04C].decode('utf-16-le', errors='replace').rstrip('\x00').strip()
    artist  = buf[0x04C:0x08C].decode('utf-16-le', errors='replace').rstrip('\x00').strip()
    cdg_start = struct.unpack('>I', buf[0x7F4:0x7F8])[0]
    return song_no, title, artist, cdg_start

def xor_cdg(data: bytes) -> bytes:
    key = CDG_KEY
    klen = len(key)
    out = bytearray(data)
    for i in range(len(out)):
        out[i] ^= key[i % klen]
    return bytes(out)

# File-name collision registry, per output directory
_reserved = {}  # basename -> count
_reserved_lock = Lock()

def reserve_basename(target_dir: Path, base: str) -> str:
    """Return a base filename that doesn't collide. Thread-safe."""
    key = (str(target_dir), base)
    with _reserved_lock:
        n = _reserved.get(key, 0)
        candidate = base if n == 0 else f"{base} ({n})"
        while (target_dir / f"{candidate}.mp3").exists() or (target_dir / f"{candidate}.cdg").exists():
            n += 1
            candidate = f"{base} ({n})"
        _reserved[key] = n + 1
        return candidate

def extract_one(hmc_path: Path, english_dir: Path, spanish_dir: Path, skip_existing: bool):
    try:
        data = hmc_path.read_bytes()
        if len(data) < 0x800:
            return (hmc_path, 'too-small', None)
        song_no, title, artist, cdg_start = parse_header(data)
        if not title:
            title = f"Song {song_no:06d}"
        if not artist:
            artist = 'Unknown'
        target_dir = english_dir if song_no <= ENGLISH_MAX_SONGNO else spanish_dir
        base = f"{sanitize(title)}-{sanitize(artist)}"

        # If non-collision fast path file already exists with matching-ish size, skip
        if skip_existing:
            existing_mp3 = target_dir / f"{base}.mp3"
            if existing_mp3.exists():
                return (hmc_path, 'skip-exists', base)

        if cdg_start <= MP3_START or cdg_start >= len(data):
            return (hmc_path, f'bad-cdg-offset:{cdg_start}', base)

        mp3 = data[MP3_START:cdg_start]
        cdg = xor_cdg(data[cdg_start:])

        target_dir.mkdir(parents=True, exist_ok=True)
        final_base = reserve_basename(target_dir, base)
        (target_dir / f"{final_base}.mp3").write_bytes(mp3)
        (target_dir / f"{final_base}.cdg").write_bytes(cdg)
        return (hmc_path, 'ok', final_base)
    except Exception as e:
        return (hmc_path, f'error:{type(e).__name__}:{e}', None)

def main():
    if len(sys.argv) != 3:
        sys.exit(__doc__)
    src = Path(sys.argv[1])
    out = Path(sys.argv[2])
    english = out / 'English'
    spanish = out / 'Spanish'
    english.mkdir(parents=True, exist_ok=True)
    spanish.mkdir(parents=True, exist_ok=True)

    hmc_files = sorted(src.rglob('*.HMC')) + sorted(src.rglob('*.hmc'))
    # de-dupe if both patterns hit the same file on case-insensitive FS
    hmc_files = sorted(set(hmc_files))
    total = len(hmc_files)
    print(f"found {total} HMC files under {src}", flush=True)
    if total == 0:
        sys.exit(1)

    done = 0
    ok = 0
    skipped = 0
    errors = []

    with ThreadPoolExecutor(max_workers=WORKERS) as ex:
        futs = {ex.submit(extract_one, p, english, spanish, True): p for p in hmc_files}
        for fut in as_completed(futs):
            path, status, base = fut.result()
            done += 1
            if status == 'ok':
                ok += 1
            elif status == 'skip-exists':
                skipped += 1
            else:
                errors.append((path, status))
            if done % 50 == 0 or done == total:
                print(f"[{done}/{total}] ok={ok} skipped={skipped} errors={len(errors)}", flush=True)

    print(f"\n=== DONE ===")
    print(f"ok:        {ok}")
    print(f"skipped:   {skipped}")
    print(f"errors:    {len(errors)}")
    if errors:
        print("\nfirst 20 errors:")
        for p, s in errors[:20]:
            print(f"  {p}: {s}")

if __name__ == '__main__':
    main()
