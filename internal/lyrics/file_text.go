package lyrics

import (
	"bytes"
	"unicode/utf8"

	"golang.org/x/text/encoding/simplifiedchinese"
	textunicode "golang.org/x/text/encoding/unicode"
)

// DecodeFileText reads UTF-8, BOM-marked UTF-16 and legacy Chinese LRC files.
func DecodeFileText(data []byte) ([]byte, error) {
	if bytes.HasPrefix(data, []byte{0xff, 0xfe}) || bytes.HasPrefix(data, []byte{0xfe, 0xff}) {
		return textunicode.UTF16(textunicode.LittleEndian, textunicode.ExpectBOM).NewDecoder().Bytes(data)
	}
	if utf8.Valid(data) {
		return bytes.TrimPrefix(data, []byte{0xef, 0xbb, 0xbf}), nil
	}
	return simplifiedchinese.GB18030.NewDecoder().Bytes(data)
}

// FromFileText reads lyric lines from the encodings used by local files.
func FromFileText(data []byte) []Line {
	text, err := DecodeFileText(data)
	if err != nil {
		return nil
	}
	return FromText(string(text))
}
