// Copyright 2026 Daniela Petruzalek
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//     http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

package rom

import (
	"encoding/binary"
	"fmt"
	"sort"
	"strings"
)

// ISO-9660 Mode 1 (2048-byte sector) layout constants.
const (
	ISOSectorSize        = 2048
	ISOSystemAreaSectors = 16
	ISOSystemAreaBytes   = ISOSystemAreaSectors * ISOSectorSize
	ISOPVDSector         = 16
	ISOTermSector        = 17
	ISOLPathTableSector  = 18
	ISOMPathTableSector  = 19
	ISORootDirSector     = 20

	isoVDTypePrimary    = 0x01
	isoVDTypeTerminator = 0xFF
	isoVDStandardID     = "CD001"
	isoVDVersion        = 0x01

	isoFlagDirectory = 0x02

	isoDefaultSystemID = "SEGA SEGACD"
	isoDefaultVolumeID = "CHIBITEN"
)

// ISOFile represents a single file stored in the ISO-9660 root directory.
type ISOFile struct {
	Name string
	Data []byte
}

// ISOFileExtent records the resolved sector location and byte size of a file.
type ISOFileExtent struct {
	Name string
	LBA  uint32
	Size uint32
}

// ISOConfig configures a pure-Go ISO-9660 Mode 1 Level 1 disc image.
type ISOConfig struct {
	SystemArea    []byte
	SystemID      string
	VolumeID      string
	PublisherID   string
	PreparerID    string
	ApplicationID string
	Files         []ISOFile
}

// ISOImage holds a built ISO-9660 Mode 1 image and its resolved layout metadata.
type ISOImage struct {
	Data          []byte
	VolumeSectors uint32
	RootDirLBA    uint32
	RootDirSize   uint32
	Files         map[string]ISOFileExtent
}

// ParsedISO holds metadata and file extents parsed from an ISO-9660 Mode 1 image.
type ParsedISO struct {
	SystemID      string
	VolumeID      string
	VolumeSectors uint32
	RootDirLBA    uint32
	RootDirSize   uint32
	Files         map[string]ISOFileExtent
	raw           []byte
}

// ReadFile returns a copy of the named file's contents from the parsed ISO image.
func (p *ParsedISO) ReadFile(name string) ([]byte, error) {
	norm, err := NormalizeISO9660Name(name)
	if err != nil {
		return nil, err
	}
	ext, ok := p.Files[norm]
	if !ok {
		return nil, fmt.Errorf("iso9660: file %q not found", norm)
	}
	start := uint64(ext.LBA) * ISOSectorSize
	end := start + uint64(ext.Size)
	if end > uint64(len(p.raw)) {
		return nil, fmt.Errorf("iso9660: file %q extent [%d:%d] out of bounds (image len %d)", norm, start, end, len(p.raw))
	}
	out := make([]byte, ext.Size)
	copy(out, p.raw[start:end])
	return out, nil
}

// NormalizeISO9660Name validates and normalizes an ISO-9660 Level 1 8.3 filename
// (uppercase A-Z, 0-9, '_' with 1..8 base characters and optional 1..3 extension).
// Any trailing ";1" version suffix is stripped.
func NormalizeISO9660Name(name string) (string, error) {
	s := strings.TrimSpace(strings.ToUpper(name))
	if idx := strings.IndexByte(s, ';'); idx >= 0 {
		s = s[:idx]
	}
	if s == "" {
		return "", fmt.Errorf("iso9660: empty filename")
	}
	if strings.ContainsAny(s, "/\\") {
		return "", fmt.Errorf("iso9660: subdirectories are not supported in filename %q", name)
	}
	base := s
	ext := ""
	if dot := strings.IndexByte(s, '.'); dot >= 0 {
		if strings.IndexByte(s[dot+1:], '.') >= 0 {
			return "", fmt.Errorf("iso9660: multiple dots in filename %q", name)
		}
		base = s[:dot]
		ext = s[dot+1:]
	}
	if len(base) == 0 || len(base) > 8 {
		return "", fmt.Errorf("iso9660: filename %q base length must be 1..8", name)
	}
	if len(ext) > 3 {
		return "", fmt.Errorf("iso9660: filename %q extension length must be <= 3", name)
	}
	if !isISODChars(base) || !isISODChars(ext) {
		return "", fmt.Errorf("iso9660: filename %q contains invalid Level 1 characters (allowed: A-Z, 0-9, '_')", name)
	}
	if ext == "" {
		return base, nil
	}
	return base + "." + ext, nil
}

func isISODChars(s string) bool {
	for i := 0; i < len(s); i++ {
		c := s[i]
		if (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9') || c == '_' {
			continue
		}
		return false
	}
	return true
}

type normalizedISOFile struct {
	name string
	data []byte
}

// BuildISO9660 constructs a deterministic ISO-9660 Mode 1 Level 1 disc image.
func BuildISO9660(cfg ISOConfig) (*ISOImage, error) {
	if len(cfg.SystemArea) > ISOSystemAreaBytes {
		return nil, fmt.Errorf("iso9660: system area size %d exceeds %d-byte limit (LBA 0..15)", len(cfg.SystemArea), ISOSystemAreaBytes)
	}

	seen := make(map[string]struct{}, len(cfg.Files))
	files := make([]normalizedISOFile, 0, len(cfg.Files))
	for _, f := range cfg.Files {
		norm, err := NormalizeISO9660Name(f.Name)
		if err != nil {
			return nil, err
		}
		if _, dup := seen[norm]; dup {
			return nil, fmt.Errorf("iso9660: duplicate filename %q", norm)
		}
		seen[norm] = struct{}{}
		files = append(files, normalizedISOFile{name: norm, data: f.Data})
	}
	sort.Slice(files, func(i, j int) bool {
		return files[i].name < files[j].name
	})

	// First pass: measure Root Directory sectors so we know the exact LBA of file extents.
	rootDirSectors := measureRootDirSectors(files)
	rootDirSize := rootDirSectors * ISOSectorSize

	// Assign 2048-byte aligned LBAs to each file.
	nextLBA := uint32(ISORootDirSector) + rootDirSectors
	extents := make(map[string]ISOFileExtent, len(files))
	fileLBAs := make([]uint32, len(files))
	for i, f := range files {
		fileLBAs[i] = nextLBA
		extents[f.name] = ISOFileExtent{
			Name: f.name,
			LBA:  nextLBA,
			Size: uint32(len(f.data)),
		}
		sectors := (uint32(len(f.data)) + ISOSectorSize - 1) / ISOSectorSize
		nextLBA += sectors
	}
	totalSectors := nextLBA

	buf := make([]byte, int(totalSectors)*ISOSectorSize)

	// 1. System Area (LBA 0..15).
	copy(buf[:ISOSystemAreaBytes], cfg.SystemArea)

	// 2. Primary Volume Descriptor (LBA 16).
	writePVD(buf[ISOPVDSector*ISOSectorSize:(ISOPVDSector+1)*ISOSectorSize], cfg, totalSectors, ISORootDirSector, rootDirSize)

	// 3. Volume Descriptor Set Terminator (LBA 17).
	term := buf[ISOTermSector*ISOSectorSize : (ISOTermSector+1)*ISOSectorSize]
	term[0] = isoVDTypeTerminator
	copy(term[1:6], isoVDStandardID)
	term[6] = isoVDVersion

	// 4. Type-L (LE) and Type-M (BE) Path Tables (LBA 18 and LBA 19).
	writePathTable(buf[ISOLPathTableSector*ISOSectorSize:], ISORootDirSector, false)
	writePathTable(buf[ISOMPathTableSector*ISOSectorSize:], ISORootDirSector, true)

	// 5. Root Directory (LBA 20..20+rootDirSectors-1).
	rootBuf := buf[ISORootDirSector*ISOSectorSize : (ISORootDirSector+rootDirSectors)*ISOSectorSize]
	pos := 0
	pos = appendDirRecord(rootBuf, pos, []byte{0x00}, ISORootDirSector, rootDirSize, isoFlagDirectory)
	pos = appendDirRecord(rootBuf, pos, []byte{0x01}, ISORootDirSector, rootDirSize, isoFlagDirectory)
	for i, f := range files {
		id := []byte(f.name + ";1")
		pos = appendDirRecord(rootBuf, pos, id, fileLBAs[i], uint32(len(f.data)), 0x00)
	}

	// 6. File data extents (2048-byte aligned).
	for i, f := range files {
		if len(f.data) > 0 {
			copy(buf[int(fileLBAs[i])*ISOSectorSize:], f.data)
		}
	}

	return &ISOImage{
		Data:          buf,
		VolumeSectors: totalSectors,
		RootDirLBA:    ISORootDirSector,
		RootDirSize:   rootDirSize,
		Files:         extents,
	}, nil
}

// ParseISO9660 validates and parses an ISO-9660 Mode 1 image.
func ParseISO9660(iso []byte) (*ParsedISO, error) {
	if len(iso) < (ISOTermSector+1)*ISOSectorSize {
		return nil, fmt.Errorf("iso9660: image too small (%d bytes)", len(iso))
	}
	if len(iso)%ISOSectorSize != 0 {
		return nil, fmt.Errorf("iso9660: image size %d is not a multiple of %d", len(iso), ISOSectorSize)
	}

	pvd := iso[ISOPVDSector*ISOSectorSize : (ISOPVDSector+1)*ISOSectorSize]
	if pvd[0] != isoVDTypePrimary || string(pvd[1:6]) != isoVDStandardID || pvd[6] != isoVDVersion {
		return nil, fmt.Errorf("iso9660: invalid Primary Volume Descriptor at LBA %d", ISOPVDSector)
	}

	term := iso[ISOTermSector*ISOSectorSize : (ISOTermSector+1)*ISOSectorSize]
	if term[0] != isoVDTypeTerminator || string(term[1:6]) != isoVDStandardID {
		return nil, fmt.Errorf("iso9660: missing Volume Descriptor Set Terminator at LBA %d", ISOTermSector)
	}

	volSectorsLE := binary.LittleEndian.Uint32(pvd[80:84])
	volSectorsBE := binary.BigEndian.Uint32(pvd[84:88])
	if volSectorsLE != volSectorsBE {
		return nil, fmt.Errorf("iso9660: mismatched volume space size LE=%d BE=%d", volSectorsLE, volSectorsBE)
	}
	blockSizeLE := binary.LittleEndian.Uint16(pvd[128:130])
	blockSizeBE := binary.BigEndian.Uint16(pvd[130:132])
	if blockSizeLE != ISOSectorSize || blockSizeBE != ISOSectorSize {
		return nil, fmt.Errorf("iso9660: unsupported logical block size LE=%d BE=%d", blockSizeLE, blockSizeBE)
	}

	rootRec := pvd[156 : 156+34]
	if rootRec[0] < 34 {
		return nil, fmt.Errorf("iso9660: invalid root directory record length %d", rootRec[0])
	}
	rootLBA := binary.BigEndian.Uint32(rootRec[6:10])
	rootSize := binary.BigEndian.Uint32(rootRec[14:18])
	rootStart := uint64(rootLBA) * ISOSectorSize
	rootEnd := rootStart + uint64(rootSize)
	if rootEnd > uint64(len(iso)) {
		return nil, fmt.Errorf("iso9660: root directory [%d:%d] out of bounds", rootStart, rootEnd)
	}

	files := make(map[string]ISOFileExtent)
	dirBytes := iso[rootStart:rootEnd]
	for secOff := 0; secOff < len(dirBytes); secOff += ISOSectorSize {
		secEnd := secOff + ISOSectorSize
		if secEnd > len(dirBytes) {
			secEnd = len(dirBytes)
		}
		pos := secOff
		for pos < secEnd {
			recLen := int(dirBytes[pos])
			if recLen == 0 {
				break
			}
			if recLen < 33 || pos+recLen > secEnd {
				return nil, fmt.Errorf("iso9660: corrupt directory record length %d at offset %d", recLen, pos)
			}
			rec := dirBytes[pos : pos+recLen]
			flags := rec[25]
			idLen := int(rec[32])
			if 33+idLen > recLen {
				return nil, fmt.Errorf("iso9660: directory record idLen %d exceeds record len %d", idLen, recLen)
			}
			id := rec[33 : 33+idLen]
			if flags&isoFlagDirectory == 0 && !(idLen == 1 && (id[0] == 0x00 || id[0] == 0x01)) {
				lbaLE := binary.LittleEndian.Uint32(rec[2:6])
				lbaBE := binary.BigEndian.Uint32(rec[6:10])
				sizeLE := binary.LittleEndian.Uint32(rec[10:14])
				sizeBE := binary.BigEndian.Uint32(rec[14:18])
				if lbaLE != lbaBE || sizeLE != sizeBE {
					return nil, fmt.Errorf("iso9660: mismatched both-endian fields for %q", string(id))
				}
				clean := string(id)
				if idx := strings.IndexByte(clean, ';'); idx >= 0 {
					clean = clean[:idx]
				}
				files[clean] = ISOFileExtent{
					Name: clean,
					LBA:  lbaBE,
					Size: sizeBE,
				}
			}
			pos += recLen
		}
	}

	return &ParsedISO{
		SystemID:      strings.TrimRight(string(pvd[8:40]), " "),
		VolumeID:      strings.TrimRight(string(pvd[40:72]), " "),
		VolumeSectors: volSectorsBE,
		RootDirLBA:    rootLBA,
		RootDirSize:   rootSize,
		Files:         files,
		raw:           iso,
	}, nil
}

func measureRootDirSectors(files []normalizedISOFile) uint32 {
	pos := 0
	advance := func(idLen int) {
		recLen := dirRecordLen(idLen)
		if pos%ISOSectorSize+recLen > ISOSectorSize {
			pos = ((pos / ISOSectorSize) + 1) * ISOSectorSize
		}
		pos += recLen
	}
	advance(1) // "."
	advance(1) // ".."
	for _, f := range files {
		advance(len(f.name) + 2) // ";1"
	}
	if pos == 0 {
		return 1
	}
	return uint32((pos + ISOSectorSize - 1) / ISOSectorSize)
}

func dirRecordLen(idLen int) int {
	n := 33 + idLen
	if n%2 != 0 {
		n++
	}
	return n
}

func appendDirRecord(dst []byte, pos int, id []byte, lba, size uint32, flags byte) int {
	recLen := dirRecordLen(len(id))
	if pos%ISOSectorSize+recLen > ISOSectorSize {
		pos = ((pos / ISOSectorSize) + 1) * ISOSectorSize
	}
	writeDirRecord(dst[pos:pos+recLen], id, lba, size, flags)
	return pos + recLen
}

func writeDirRecord(rec []byte, id []byte, lba, size uint32, flags byte) {
	rec[0] = byte(len(rec))
	rec[1] = 0 // Extended attribute record length
	putBoth32(rec[2:10], lba)
	putBoth32(rec[10:18], size)
	// Recording date/time: 2026-12-03 00:00:00 UTC
	rec[18] = 2026 - 1900
	rec[19] = 12
	rec[20] = 3
	rec[21] = 0
	rec[22] = 0
	rec[23] = 0
	rec[24] = 0
	rec[25] = flags
	rec[26] = 0 // File unit size
	rec[27] = 0 // Interleave gap size
	putBoth16(rec[28:32], 1)
	rec[32] = byte(len(id))
	copy(rec[33:], id)
}

func writePVD(pvd []byte, cfg ISOConfig, totalSectors, rootLBA, rootSize uint32) {
	pvd[0] = isoVDTypePrimary
	copy(pvd[1:6], isoVDStandardID)
	pvd[6] = isoVDVersion
	pvd[7] = 0x00

	fillSpaces(pvd[8:40], firstNonEmpty(strings.ToUpper(cfg.SystemID), isoDefaultSystemID))
	fillSpaces(pvd[40:72], firstNonEmpty(strings.ToUpper(cfg.VolumeID), isoDefaultVolumeID))
	putBoth32(pvd[80:88], totalSectors)
	putBoth16(pvd[120:124], 1) // Volume Set Size
	putBoth16(pvd[124:128], 1) // Volume Sequence Number
	putBoth16(pvd[128:132], ISOSectorSize)
	putBoth32(pvd[132:140], 10) // Path Table Size (single root entry)
	binary.LittleEndian.PutUint32(pvd[140:144], ISOLPathTableSector)
	binary.BigEndian.PutUint32(pvd[148:152], ISOMPathTableSector)

	// Root Directory Record at offset 156..189 (34 bytes).
	writeDirRecord(pvd[156:190], []byte{0x00}, rootLBA, rootSize, isoFlagDirectory)

	fillSpaces(pvd[190:318], "")
	fillSpaces(pvd[318:446], strings.ToUpper(cfg.PublisherID))
	fillSpaces(pvd[446:574], strings.ToUpper(cfg.PreparerID))
	fillSpaces(pvd[574:702], strings.ToUpper(cfg.ApplicationID))
	fillSpaces(pvd[702:739], "")
	fillSpaces(pvd[739:776], "")
	fillSpaces(pvd[776:813], "")

	const isoDateNow = "2026120300000000\x00"
	const isoDateZero = "0000000000000000\x00"
	copy(pvd[813:830], isoDateNow)
	copy(pvd[830:847], isoDateNow)
	copy(pvd[847:864], isoDateZero)
	copy(pvd[864:881], isoDateZero)
	pvd[881] = isoVDVersion
}

func writePathTable(dst []byte, rootLBA uint32, bigEndian bool) {
	dst[0] = 1 // Directory Identifier Length
	dst[1] = 0 // Extended Attribute Record Length
	if bigEndian {
		binary.BigEndian.PutUint32(dst[2:6], rootLBA)
		binary.BigEndian.PutUint16(dst[6:8], 1)
	} else {
		binary.LittleEndian.PutUint32(dst[2:6], rootLBA)
		binary.LittleEndian.PutUint16(dst[6:8], 1)
	}
	dst[8] = 0x00 // Root directory identifier
	dst[9] = 0x00 // Pad byte
}

func putBoth16(dst []byte, v uint16) {
	binary.LittleEndian.PutUint16(dst[0:2], v)
	binary.BigEndian.PutUint16(dst[2:4], v)
}

func putBoth32(dst []byte, v uint32) {
	binary.LittleEndian.PutUint32(dst[0:4], v)
	binary.BigEndian.PutUint32(dst[4:8], v)
}

func fillSpaces(dst []byte, s string) {
	for i := range dst {
		dst[i] = ' '
	}
	copy(dst, s)
}
