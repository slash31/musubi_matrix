package hmc

import (
	"encoding/binary"
	"fmt"
	"unicode/utf16"
)

const HeaderSize = 2048

// HMCFile represents a parsed HMC karaoke file containing MP3 audio and CDG graphics.
type HMCFile struct {
	SongNo  int
	Title   string
	Artist  string
	MP3Data []byte
	CDGData []byte // decrypted CDG
}

// Read parses an HMC file from raw bytes.
func Read(data []byte) (*HMCFile, error) {
	if len(data) < HeaderSize {
		return nil, fmt.Errorf("data too small for HMC header: %d bytes", len(data))
	}

	hmc := &HMCFile{}

	// Song number at offset 0x000, big-endian uint32
	hmc.SongNo = int(binary.BigEndian.Uint32(data[0x000:0x004]))

	// Title at offset 0x00C, UTF-16-LE, up to 64 bytes (32 chars)
	hmc.Title = readUTF16LE(data[0x00C:0x04C])

	// Artist at offset 0x04C, UTF-16-LE, up to 64 bytes (32 chars)
	hmc.Artist = readUTF16LE(data[0x04C:0x08C])

	// CDG start offset at 0x7F4, big-endian uint32
	cdgOffset := int(binary.BigEndian.Uint32(data[0x7F4:0x7F8]))

	// MP3 starts at 0x800
	mp3Start := HeaderSize

	if cdgOffset == 0 || cdgOffset >= len(data) {
		// No CDG data, all remaining data is MP3
		hmc.MP3Data = data[mp3Start:]
	} else {
		hmc.MP3Data = data[mp3Start:cdgOffset]
		cdg, err := DecryptCDG(data[cdgOffset:])
		if err != nil {
			return nil, err
		}
		hmc.CDGData = cdg
	}

	return hmc, nil
}

// Create builds an HMC file from components.
func Create(songNo int, title, artist string, mp3 []byte, cdg []byte) ([]byte, error) {
	header := make([]byte, HeaderSize)

	// Song number at 0x000, big-endian
	binary.BigEndian.PutUint32(header[0x000:0x004], uint32(songNo))

	// Title at 0x00C, UTF-16-LE
	writeUTF16LE(header[0x00C:0x04C], title)

	// Artist at 0x04C, UTF-16-LE
	writeUTF16LE(header[0x04C:0x08C], artist)

	// Calculate CDG offset: header + MP3 + 2048-byte gap
	cdgOffset := HeaderSize + len(mp3) + HeaderSize
	binary.BigEndian.PutUint32(header[0x7F4:0x7F8], uint32(cdgOffset))

	encCDG, err := EncryptCDG(cdg)
	if err != nil {
		return nil, err
	}

	// Build the file
	result := make([]byte, 0, cdgOffset+len(encCDG))
	result = append(result, header...)
	result = append(result, mp3...)
	result = append(result, make([]byte, HeaderSize)...) // 2048-byte zero gap
	result = append(result, encCDG...)

	return result, nil
}

// ExtractMP3 extracts just the MP3 data from an HMC file.
func ExtractMP3(data []byte) ([]byte, error) {
	if len(data) < HeaderSize {
		return nil, fmt.Errorf("data too small for HMC header: %d bytes", len(data))
	}

	cdgOffset := int(binary.BigEndian.Uint32(data[0x7F4:0x7F8]))
	mp3Start := HeaderSize

	if cdgOffset == 0 || cdgOffset >= len(data) {
		return data[mp3Start:], nil
	}
	return data[mp3Start:cdgOffset], nil
}

// ExtractCDG extracts and decrypts the CDG data from an HMC file.
func ExtractCDG(data []byte) ([]byte, error) {
	if len(data) < HeaderSize {
		return nil, fmt.Errorf("data too small for HMC header: %d bytes", len(data))
	}

	cdgOffset := int(binary.BigEndian.Uint32(data[0x7F4:0x7F8]))
	if cdgOffset == 0 || cdgOffset >= len(data) {
		return nil, fmt.Errorf("no CDG data found in HMC file")
	}

	return DecryptCDG(data[cdgOffset:])
}

// readUTF16LE reads a null-terminated UTF-16-LE string from a byte slice.
func readUTF16LE(b []byte) string {
	if len(b) < 2 {
		return ""
	}
	var u16 []uint16
	for i := 0; i+1 < len(b); i += 2 {
		ch := binary.LittleEndian.Uint16(b[i : i+2])
		if ch == 0 {
			break
		}
		u16 = append(u16, ch)
	}
	return string(utf16.Decode(u16))
}

// writeUTF16LE writes a string as UTF-16-LE into a fixed-size byte slice.
func writeUTF16LE(dst []byte, s string) {
	encoded := utf16.Encode([]rune(s))
	for i, ch := range encoded {
		offset := i * 2
		if offset+1 >= len(dst) {
			break
		}
		binary.LittleEndian.PutUint16(dst[offset:offset+2], ch)
	}
}
