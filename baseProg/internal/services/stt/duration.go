package stt

import "encoding/binary"

// Trustworthy duration measurement (LAW-BASEPROG-STT-06/07, round 2
// after checkpoint 100 REJECT): the quota basis must never come from
// a header a caller can lie in. WAV duration is counted from sample
// bytes only after every fmt field is cross-checked for consistency
// (byteRate == sampleRate*blockAlign, blockAlign ==
// channels*bits/8), so a forged byteRate is rejected, not believed.
// Compressed formats are measured from the packets/frames a decoder
// would actually decode: Opus packet TOC durations inside CRC-valid
// Ogg pages, and MP3 frame headers. Anything whose real duration
// cannot be read this way fails closed as invalid_audio; there is no
// byte-rate floor estimate and no settle below the declared valid
// duration.

// measuredDurationMS returns the real duration of the audio or an
// invalid_audio error. The caller charges max(declared, measured).
func measuredDurationMS(format string, audio []byte) (int64, error) {
	switch format {
	case "wav":
		return wavDurationMS(audio)
	case "ogg", "opus":
		return oggOpusDurationMS(audio)
	case "mp3":
		return mp3DurationMS(audio)
	}
	return 0, coded(CodeUnsupportedFormat, 400)
}

func invalidAudio() error { return coded(CodeInvalidAudio, 400) }

// wavDurationMS strictly parses RIFF/WAVE PCM (or IEEE float) and
// counts samples: dataBytes/blockAlign/sampleRate. Every header
// field must agree with the others and with the actual byte count;
// a truncated or padded data chunk, an inconsistent byteRate, or a
// fmt chunk after data is rejected.
func wavDurationMS(audio []byte) (int64, error) {
	if len(audio) < 44 || string(audio[0:4]) != "RIFF" || string(audio[8:12]) != "WAVE" {
		return 0, invalidAudio()
	}
	riffSize := int64(binary.LittleEndian.Uint32(audio[4:8]))
	if riffSize+8 > int64(len(audio)) || riffSize < 36 {
		return 0, invalidAudio()
	}
	var (
		haveFmt    bool
		channels   int64
		sampleRate int64
		blockAlign int64
		dataBytes  int64 = -1
	)
	for off := int64(12); off+8 <= riffSize+8; {
		id := string(audio[off : off+4])
		size := int64(binary.LittleEndian.Uint32(audio[off+4 : off+8]))
		body := off + 8
		if body+size > riffSize+8 {
			return 0, invalidAudio()
		}
		switch id {
		case "fmt ":
			if haveFmt || size < 16 {
				return 0, invalidAudio()
			}
			haveFmt = true
			audioFormat := binary.LittleEndian.Uint16(audio[body:])
			channels = int64(binary.LittleEndian.Uint16(audio[body+2:]))
			sampleRate = int64(binary.LittleEndian.Uint32(audio[body+4:]))
			byteRate := int64(binary.LittleEndian.Uint32(audio[body+8:]))
			blockAlign = int64(binary.LittleEndian.Uint16(audio[body+12:]))
			bits := int64(binary.LittleEndian.Uint16(audio[body+14:]))
			if audioFormat != 1 && audioFormat != 3 {
				return 0, invalidAudio()
			}
			if channels < 1 || channels > 2 || sampleRate < 8000 || sampleRate > 48000 {
				return 0, invalidAudio()
			}
			if bits != 8 && bits != 16 && bits != 24 && bits != 32 {
				return 0, invalidAudio()
			}
			if blockAlign != channels*bits/8 || byteRate != sampleRate*blockAlign {
				return 0, invalidAudio()
			}
		case "data":
			if !haveFmt || dataBytes >= 0 {
				return 0, invalidAudio()
			}
			dataBytes = size
		}
		off = body + size
		if size%2 == 1 {
			off++
		}
	}
	if !haveFmt || dataBytes <= 0 || dataBytes%blockAlign != 0 {
		return 0, invalidAudio()
	}
	samples := dataBytes / blockAlign
	// Ceiling: a partial millisecond of real audio still charges.
	return (samples*1000 + sampleRate - 1) / sampleRate, nil
}

// --- Ogg Opus ---

var oggCRCTable [256]uint32

func init() {
	for i := 0; i < 256; i++ {
		r := uint32(i) << 24
		for j := 0; j < 8; j++ {
			if r&0x80000000 != 0 {
				r = (r << 1) ^ 0x04c11db7
			} else {
				r <<= 1
			}
		}
		oggCRCTable[i] = r
	}
}

func oggCRC(page []byte) uint32 {
	var crc uint32
	for i, b := range page {
		if i >= 22 && i < 26 {
			b = 0
		}
		crc = (crc << 8) ^ oggCRCTable[byte(crc>>24)^b]
	}
	return crc
}

// opusFrameDurationUS is the frame duration of an Opus TOC config
// (RFC 6716 section 3.1), in microseconds.
func opusFrameDurationUS(config byte) int64 {
	switch {
	case config < 12: // SILK NB/MB/WB: 10/20/40/60 ms
		return []int64{10000, 20000, 40000, 60000}[config%4]
	case config < 16: // Hybrid SWB/FB: 10/20 ms
		return []int64{10000, 20000}[config%2]
	default: // CELT NB/WB/SWB/FB: 2.5/5/10/20 ms
		return []int64{2500, 5000, 10000, 20000}[config%4]
	}
}

// opusPacketDurationUS counts the frames one Opus packet carries
// from its TOC byte (RFC 6716 section 3.2). A packet over 120 ms is
// invalid and rejected.
func opusPacketDurationUS(packet []byte) (int64, error) {
	if len(packet) == 0 {
		return 0, invalidAudio()
	}
	toc := packet[0]
	frameUS := opusFrameDurationUS(toc >> 3)
	var frames int64
	switch toc & 0x03 {
	case 0:
		frames = 1
	case 1, 2:
		frames = 2
	case 3:
		if len(packet) < 2 {
			return 0, invalidAudio()
		}
		frames = int64(packet[1] & 0x3f)
		if frames == 0 {
			return 0, invalidAudio()
		}
	}
	total := frames * frameUS
	if total > 120000 {
		return 0, invalidAudio()
	}
	return total, nil
}

// oggOpusDurationMS parses a single-stream Ogg Opus file (the
// Telegram voice shape): every page must carry a valid Ogg CRC, one
// serial, and consecutive sequence numbers; the first packet must be
// OpusHead and the second OpusTags. Duration is the sum of audio
// packet durations minus the OpusHead pre-skip, cross-checked
// against the final granule position so neither can understate it.
// Non-Opus Ogg (e.g. Vorbis) fails closed: its duration is not
// counted here and is never estimated from bytes.
func oggOpusDurationMS(audio []byte) (int64, error) {
	var (
		serial    uint32
		seq       uint32
		packets   [][]byte
		partial   []byte
		lastGran  int64 = -1
		seenBOS   bool
		seenEOS   bool
		pageCount int
	)
	for off := 0; off < len(audio); {
		if len(audio)-off < 27 || string(audio[off:off+4]) != "OggS" || audio[off+4] != 0 {
			return 0, invalidAudio()
		}
		headerType := audio[off+5]
		granule := int64(binary.LittleEndian.Uint64(audio[off+6:]))
		pageSerial := binary.LittleEndian.Uint32(audio[off+14:])
		pageSeq := binary.LittleEndian.Uint32(audio[off+18:])
		storedCRC := binary.LittleEndian.Uint32(audio[off+22:])
		nSeg := int(audio[off+26])
		if len(audio)-off < 27+nSeg {
			return 0, invalidAudio()
		}
		bodyLen := 0
		for _, s := range audio[off+27 : off+27+nSeg] {
			bodyLen += int(s)
		}
		pageLen := 27 + nSeg + bodyLen
		if off+pageLen > len(audio) {
			return 0, invalidAudio()
		}
		page := audio[off : off+pageLen]
		if oggCRC(page) != storedCRC {
			return 0, invalidAudio()
		}
		if pageCount == 0 {
			if headerType&0x02 == 0 { // BOS required first
				return 0, invalidAudio()
			}
			seenBOS = true
			serial = pageSerial
		} else {
			if pageSerial != serial || pageSeq != seq {
				return 0, invalidAudio()
			}
		}
		seq = pageSeq + 1
		pageCount++
		if headerType&0x04 != 0 {
			seenEOS = true
		}
		if granule >= 0 {
			lastGran = granule
		}
		body := page[27+nSeg:]
		pos := 0
		for _, s := range page[27 : 27+nSeg] {
			partial = append(partial, body[pos:pos+int(s)]...)
			pos += int(s)
			if s < 255 {
				packets = append(packets, partial)
				partial = nil
			}
		}
		off += pageLen
	}
	if !seenBOS || !seenEOS || len(partial) != 0 || len(packets) < 3 {
		return 0, invalidAudio()
	}
	head := packets[0]
	if len(head) < 19 || string(head[0:8]) != "OpusHead" {
		return 0, invalidAudio()
	}
	channels := head[9]
	if channels < 1 || channels > 2 {
		return 0, invalidAudio()
	}
	preSkip := int64(binary.LittleEndian.Uint16(head[10:12]))
	if len(packets[1]) < 8 || string(packets[1][0:8]) != "OpusTags" {
		return 0, invalidAudio()
	}
	var totalUS int64
	for _, packet := range packets[2:] {
		us, err := opusPacketDurationUS(packet)
		if err != nil {
			return 0, err
		}
		totalUS += us
	}
	if totalUS == 0 {
		return 0, invalidAudio()
	}
	// Pre-skip is in 48 kHz samples; subtract it, never below zero.
	totalUS -= preSkip * 1000 / 48
	if totalUS < 0 {
		totalUS = 0
	}
	ms := (totalUS + 999) / 1000
	// The granule position (48 kHz samples) may only raise the
	// charge, never lower it below the packet count.
	if lastGran > 0 {
		if granMS := (lastGran*1000 + 47999) / 48000; granMS > ms {
			ms = granMS
		}
	}
	if ms <= 0 {
		return 0, invalidAudio()
	}
	return ms, nil
}

// --- MP3 ---

var mp3BitratesV1 = [3][15]int{ // MPEG1 Layer I/II/III, kbit/s
	{0, 32, 64, 96, 128, 160, 192, 224, 256, 288, 320, 352, 384, 416, 448},
	{0, 32, 48, 56, 64, 80, 96, 112, 128, 160, 192, 224, 256, 320, 384},
	{0, 32, 40, 48, 56, 64, 80, 96, 112, 128, 160, 192, 224, 256, 320},
}
var mp3BitratesV2 = [3][15]int{ // MPEG2/2.5 Layer I/II/III, kbit/s
	{0, 32, 48, 56, 64, 80, 96, 112, 128, 144, 160, 176, 192, 224, 256},
	{0, 8, 16, 24, 32, 40, 48, 56, 64, 80, 96, 112, 128, 144, 160},
	{0, 8, 16, 24, 32, 40, 48, 56, 64, 80, 96, 112, 128, 144, 160},
}
var mp3SampleRates = [4][3]int{ // version bits 0=2.5, 2=2, 3=1
	{11025, 12000, 8000},
	{0, 0, 0},
	{22050, 24000, 16000},
	{44100, 48000, 32000},
}

// mp3DurationMS walks every MPEG audio frame and sums the samples a
// decoder would produce. Free-format, reserved, truncated, or
// trailing-garbage files fail closed instead of being estimated.
func mp3DurationMS(audio []byte) (int64, error) {
	off := 0
	if len(audio) >= 10 && string(audio[0:3]) == "ID3" {
		size := 0
		for _, b := range audio[6:10] {
			if b&0x80 != 0 {
				return 0, invalidAudio()
			}
			size = size<<7 | int(b)
		}
		off = 10 + size
		if audio[5]&0x10 != 0 { // footer present
			off += 10
		}
		if off > len(audio) {
			return 0, invalidAudio()
		}
	}
	end := len(audio)
	if end-off >= 128 && string(audio[end-128:end-125]) == "TAG" {
		end -= 128 // ID3v1 trailer
	}
	var totalSamples, sampleRate int64
	frames := 0
	for off < end {
		if end-off < 4 {
			return 0, invalidAudio()
		}
		h := binary.BigEndian.Uint32(audio[off:])
		if h>>21 != 0x7ff {
			return 0, invalidAudio()
		}
		version := (h >> 19) & 0x03
		layerBits := (h >> 17) & 0x03
		bitrateIdx := (h >> 12) & 0x0f
		rateIdx := (h >> 10) & 0x03
		padding := int64((h >> 9) & 0x01)
		if version == 1 || layerBits == 0 || bitrateIdx == 0 || bitrateIdx == 15 || rateIdx == 3 {
			return 0, invalidAudio()
		}
		layer := 3 - int(layerBits) // 0=Layer I, 1=Layer II, 2=Layer III
		rate := int64(mp3SampleRates[version][rateIdx])
		if rate == 0 {
			return 0, invalidAudio()
		}
		if sampleRate == 0 {
			sampleRate = rate
		} else if rate != sampleRate {
			return 0, invalidAudio()
		}
		var bitrate int64
		if version == 3 {
			bitrate = int64(mp3BitratesV1[layer][bitrateIdx]) * 1000
		} else {
			bitrate = int64(mp3BitratesV2[layer][bitrateIdx]) * 1000
		}
		var frameLen, samples int64
		switch layer {
		case 0:
			frameLen = (12*bitrate/rate + padding) * 4
			samples = 384
		case 1:
			frameLen = 144*bitrate/rate + padding
			samples = 1152
		default:
			if version == 3 {
				frameLen = 144*bitrate/rate + padding
				samples = 1152
			} else {
				frameLen = 72*bitrate/rate + padding
				samples = 576
			}
		}
		if frameLen < 4 || off+int(frameLen) > end {
			return 0, invalidAudio()
		}
		totalSamples += samples
		frames++
		off += int(frameLen)
	}
	if frames == 0 || totalSamples == 0 {
		return 0, invalidAudio()
	}
	return (totalSamples*1000 + sampleRate - 1) / sampleRate, nil
}
