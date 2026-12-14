package metadata

import (
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	mp4 "github.com/abema/go-mp4"
)

const mp4LargeHeader = 16

var errMP4MoovNotLast = errors.New("moov is not the last box")

// mp4IlstPath is the box chain that holds iTunes metadata items.
//
//nolint:gochecknoglobals // static box path
var mp4IlstPath = []string{"moov", "udta", "meta", "ilst"}

func mp4FamilyPath(absPath string) bool {
	switch strings.ToLower(filepath.Ext(absPath)) {
	case ".mp4", ".m4v", ".mov":
		return true
	default:
		return false
	}
}

// carryMP4Freeform copies iTunes freeform atoms (----) from src into dst.
// ffmpeg drops them on remux, and they hold iTunMOVI cast and crew and the
// iTunEXTC rating.
func carryMP4Freeform(src, dst string) error {
	atoms, err := readMP4FreeformAtoms(src)
	if err != nil {
		return fmt.Errorf("%w: read freeform atoms: %w", ErrFileWriteFailed, err)
	}
	if len(atoms) == 0 {
		return nil
	}

	err = insertMP4Freeform(dst, atoms)
	if err != nil {
		return fmt.Errorf("%w: keep freeform atoms: %w", ErrFileWriteFailed, err)
	}

	return nil
}

func readMP4FreeformAtoms(path string) ([]byte, error) {
	// #nosec G304 -- path is a mediafs-resolved media file.
	file, err := os.Open(path)
	if err != nil {
		return nil, fmt.Errorf("open: %w", err)
	}
	defer func() { _ = file.Close() }()

	want := append(append([]string(nil), mp4IlstPath...), "----")
	var boxes []mp4.BoxInfo
	_, err = mp4.ReadBoxStructure(file, func(handle *mp4.ReadHandle) (any, error) {
		depth := len(handle.Path) - 1
		if depth >= len(want) || handle.BoxInfo.Type != mp4.StrToBoxType(want[depth]) {
			return skipMP4Box()
		}
		if depth == len(want)-1 {
			boxes = append(boxes, handle.BoxInfo)

			return skipMP4Box()
		}
		_, expandErr := handle.Expand()
		if expandErr != nil {
			return nil, fmt.Errorf("expand mp4 box: %w", expandErr)
		}

		return skipMP4Box()
	})
	if err != nil {
		return nil, fmt.Errorf("walk: %w", err)
	}

	var atoms []byte
	for _, box := range boxes {
		if box.Size > mp4FreeformLimit {
			continue
		}
		buf := make([]byte, box.Size)
		_, err = file.ReadAt(buf, int64(box.Offset)) //nolint:gosec // box offsets come from the parsed file
		if err != nil {
			return nil, fmt.Errorf("read atom: %w", err)
		}
		atoms = append(atoms, buf...)
	}

	return atoms, nil
}

// insertMP4Freeform appends atoms to dst's ilst, creating udta/meta/ilst when
// missing. moov must be the last box so chunk offsets stay valid.
func insertMP4Freeform(dst string, atoms []byte) error {
	// #nosec G304 -- dst is the temp remux output beside a mediafs-resolved file.
	file, err := os.OpenFile(dst, os.O_RDWR, 0)
	if err != nil {
		return fmt.Errorf("open: %w", err)
	}
	defer func() { _ = file.Close() }()

	info, err := file.Stat()
	if err != nil {
		return fmt.Errorf("stat: %w", err)
	}
	chain, err := mp4IlstChain(file)
	if err != nil {
		return err
	}
	if len(chain) == 0 || int64(chain[0].Offset+chain[0].Size) != info.Size() { //nolint:gosec // box sizes fit int64
		return errMP4MoovNotLast
	}

	return writeMP4FreeformInsert(file, chain, wrapMP4Atoms(atoms, len(chain)), info.Size())
}

func writeMP4FreeformInsert(
	file *os.File,
	chain []mp4.BoxInfo,
	insert []byte,
	fileSize int64,
) error {
	last := chain[len(chain)-1]
	insertAt := int64(last.Offset + last.Size) //nolint:gosec // box sizes fit int64
	tail := make([]byte, fileSize-insertAt)
	_, err := file.ReadAt(tail, insertAt)
	if err != nil && !errors.Is(err, io.EOF) {
		return fmt.Errorf("read tail: %w", err)
	}
	for _, box := range chain {
		err = growMP4Box(file, box, uint64(len(insert)))
		if err != nil {
			return err
		}
	}
	_, err = file.WriteAt(append(insert, tail...), insertAt)
	if err != nil {
		return fmt.Errorf("write atoms: %w", err)
	}

	return nil
}

// mp4IlstChain returns moov, udta, meta, ilst as far as they exist, each
// nested in the previous one.
func mp4IlstChain(r io.ReadSeeker) ([]mp4.BoxInfo, error) {
	var chain []mp4.BoxInfo
	_, err := mp4.ReadBoxStructure(r, func(handle *mp4.ReadHandle) (any, error) {
		depth := len(handle.Path) - 1
		if depth != len(chain) || depth >= len(mp4IlstPath) ||
			handle.BoxInfo.Type != mp4.StrToBoxType(mp4IlstPath[depth]) {
			return skipMP4Box()
		}
		if depth > 0 {
			parent := chain[depth-1]
			if handle.BoxInfo.Offset < parent.Offset || handle.BoxInfo.Offset >= parent.Offset+parent.Size {
				return skipMP4Box()
			}
		}
		chain = append(chain, handle.BoxInfo)
		if depth == len(mp4IlstPath)-1 {
			return skipMP4Box()
		}
		_, expandErr := handle.Expand()
		if expandErr != nil {
			return nil, fmt.Errorf("expand mp4 box: %w", expandErr)
		}

		return skipMP4Box()
	})
	if err != nil {
		return nil, fmt.Errorf("walk: %w", err)
	}

	return chain, nil
}

// wrapMP4Atoms wraps freeform atoms in the boxes missing below the found chain depth.
func wrapMP4Atoms(atoms []byte, found int) []byte {
	out := atoms
	if found < len(mp4IlstPath) {
		out = mp4Box("ilst", out)
	}
	if found < len(mp4IlstPath)-1 {
		hdlrBody := append(make([]byte, mp4FullBoxHeader), []byte("mdirappl\x00\x00\x00\x00\x00\x00\x00\x00\x00")...)
		hdlr := mp4Box("hdlr", hdlrBody)
		metaBody := make([]byte, 0, mp4BoxHeader+len(hdlr)+len(out))
		metaBody = append(metaBody, make([]byte, mp4BoxHeader)...)
		metaBody = append(metaBody, hdlr...)
		metaBody = append(metaBody, out...)
		out = mp4Box("meta", metaBody)
	}
	if found < len(mp4IlstPath)-2 {
		out = mp4Box("udta", out)
	}

	return out
}

func mp4Box(kind string, body []byte) []byte {
	header := mp4BoxHeader + mp4BoxHeader
	out := binary.BigEndian.AppendUint32(nil, uint32(header+len(body))) //nolint:gosec // atoms are capped well below 4 GiB
	out = append(out, kind...)

	return append(out, body...)
}

func growMP4Box(file *os.File, box mp4.BoxInfo, delta uint64) error {
	var err error
	sizeOff := int64(box.Offset) //nolint:gosec // MP4 box offsets stay within the file
	if box.HeaderSize == mp4LargeHeader {
		sizeOff += mp4FullBoxHeader
		_, err = file.WriteAt(binary.BigEndian.AppendUint64(nil, box.Size+delta), sizeOff)
	} else {
		_, err = file.WriteAt(binary.BigEndian.AppendUint32(nil, uint32(box.Size+delta)), sizeOff) //nolint:gosec
	}
	if err != nil {
		return fmt.Errorf("grow %s: %w", box.Type, err)
	}

	return nil
}
