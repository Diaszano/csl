// Package share turns a TOML config into a copy-pasteable design string and back.
package share

import (
	"bytes"
	"compress/flate"
	"encoding/base64"
	"encoding/binary"
	"errors"
	"hash/crc32"
	"io"
	"strings"

	"github.com/Diaszano/gocore/errorsx"
)

const (
	sharePrefix  = "csl2:"   // base64url of: CRC-32 (IEEE, big endian) of the TOML, then its DEFLATE stream
	legacyPrefix = "csl1:"   // the DEFLATE stream alone, no integrity check
	maxDesign    = 256 << 10 // a decompressed design larger than this is refused
)

var errDamaged = errors.New("the string is damaged or incomplete (copy the whole design again)")

// Encode turns a TOML config into a copy-pasteable string.
func Encode(toml []byte) string {
	b := bytes.NewBuffer(binary.BigEndian.AppendUint32(nil, crc32.ChecksumIEEE(toml)))
	w, _ := flate.NewWriter(b, flate.BestCompression)
	w.Write(toml)
	w.Close()
	return sharePrefix + base64.RawURLEncoding.EncodeToString(b.Bytes())
}

// Decode reverses Encode and still reads csl1 strings. Whitespace (line wraps from chat apps) is ignored.
func Decode(s string) ([]byte, error) {
	s = strings.Join(strings.Fields(s), "")
	rest, checked := strings.CutPrefix(s, sharePrefix)
	if !checked {
		var ok bool
		if rest, ok = strings.CutPrefix(s, legacyPrefix); !ok {
			return nil, errorsx.New("not a csl design (it must start with " + sharePrefix + ")")
		}
	}
	raw, err := base64.RawURLEncoding.DecodeString(rest)
	if err != nil || checked && len(raw) < 4 {
		return nil, errorsx.Wrap(errDamaged)
	}
	var sum uint32
	if checked {
		sum, raw = binary.BigEndian.Uint32(raw), raw[4:]
	}
	out, err := io.ReadAll(io.LimitReader(flate.NewReader(bytes.NewReader(raw)), maxDesign+1))
	if len(out) > maxDesign {
		return nil, errorsx.New("design is too large")
	}
	if err != nil || checked && crc32.ChecksumIEEE(out) != sum {
		return nil, errorsx.Wrap(errDamaged)
	}
	return out, nil
}
