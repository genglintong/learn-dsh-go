package main

import (
	"bytes"
	"encoding/binary"
	"errors"
	"io"
	"sync"

	"dsh-lesson/harness"
	"github.com/klauspost/compress/zstd"
)

const nativeZstdMagic = 0xfd2fb528

var nativeZstdWriter = sync.OnceValues(func() (*zstd.Encoder, error) {
	return zstd.NewWriter(nil, zstd.WithEncoderCRC(true), zstd.WithEncoderConcurrency(1))
})

func encodeNativeZstd(data []byte) ([]byte, error) {
	writer, err := nativeZstdWriter()
	if err != nil {
		return nil, harness.Code("session_io")
	}
	return writer.EncodeAll(data, nil), nil
}

type nativeZstdScan struct {
	ends       []int
	partialRaw []byte
}

func scanNativeZstd(data []byte, limit int) (nativeZstdScan, error) {
	var scan nativeZstdScan
	bad := harness.Code("session_corrupt")
	for offset := 0; offset < len(data); {
		if len(data)-offset < 5 {
			if len(data)-offset == 4 && binary.LittleEndian.Uint32(data[offset:]) != nativeZstdMagic {
				return scan, bad
			}
			return scan, nil
		}
		if binary.LittleEndian.Uint32(data[offset:]) != nativeZstdMagic {
			return scan, bad
		}
		descriptor := data[offset+4]
		if descriptor&0x18 != 0 {
			return scan, bad
		}
		offset += 5
		single := descriptor&0x20 != 0
		dictionarySize := int(descriptor & 3)
		if dictionarySize == 3 {
			dictionarySize = 4
		}
		headerSize := dictionarySize
		if !single {
			headerSize++
		}
		if size := descriptor >> 6; size != 0 {
			headerSize += 1 << size
		} else if single {
			headerSize++
		}
		if len(data)-offset < headerSize {
			return scan, nil
		}
		offset += headerSize

		for {
			if len(data)-offset < 3 {
				return scan, nil
			}
			block := uint32(data[offset]) | uint32(data[offset+1])<<8 | uint32(data[offset+2])<<16
			offset += 3
			blockType := (block >> 1) & 3
			blockSize := int(block >> 3)
			switch blockType {
			case 1:
				blockSize = 1
			case 3:
				return scan, bad
			}
			if len(data)-offset < blockSize {
				if blockType == 0 {
					scan.partialRaw = data[offset:]
				}
				return scan, nil
			}
			offset += blockSize
			if block&1 != 0 {
				break
			}
		}
		if descriptor&4 != 0 {
			if len(data)-offset < 4 {
				return scan, nil
			}
			offset += 4
		}
		scan.ends = append(scan.ends, offset)
		if limit > 0 && len(scan.ends) >= limit {
			break
		}
	}
	return scan, nil
}

func decodeNativeZstd(data []byte) (plaintext, recovered []byte, committed int, err error) {
	bad := harness.Code("session_corrupt")
	scan, err := scanNativeZstd(data, 0)
	if err != nil || len(scan.ends) == 0 {
		return nil, nil, 0, bad
	}
	reader, err := zstd.NewReader(nil, zstd.WithDecoderConcurrency(1))
	if err != nil {
		return nil, nil, 0, bad
	}
	defer reader.Close()
	for i, end := range scan.ends {
		frame, decodeErr := reader.DecodeAll(data[committed:end], nil)
		if decodeErr != nil || i == 0 && (len(frame) == 0 || frame[len(frame)-1] != '\n' || bytes.Count(frame, []byte{'\n'}) != 1) {
			return nil, nil, 0, bad
		}
		plaintext = append(plaintext, frame...)
		committed = end
	}
	if plaintext[len(plaintext)-1] != '\n' {
		return nil, nil, 0, bad
	}
	if committed < len(data) {
		prefix, decodeErr := reader.DecodeAll(data[committed:], nil)
		if decodeErr == nil || errors.Is(decodeErr, io.ErrUnexpectedEOF) {
			// A complete raw byte can be emitted before the raw block closes.
			// The one-shot decoder returns only complete blocks.
			prefix = append(prefix, scan.partialRaw...)
			recovered = prefix[:bytes.LastIndexByte(prefix, '\n')+1]
			plaintext = append(plaintext, recovered...)
		}
	}
	return plaintext, recovered, committed, nil
}
