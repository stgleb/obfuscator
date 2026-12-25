package obfuscator

import (
	"bytes"
	"errors"
	"fmt"
	"math"
	"strings"
	"unicode/utf8"

	"github.com/tdewolff/minify/v2"
	"github.com/tdewolff/minify/v2/js"
)

const LowWord = 2
const HiWord = 5

type Script struct {
	Buf []byte
}

// TODO(stgleb): Use better pattern matching algorithm
// Creates a dictionary of the given word length and counts occurrences.
func dict(buf []byte, wlen int) map[string]int {

	dict := map[string]int{}

	l := len(buf)

	for i := 0; i+wlen < l; i++ {
		s := string(buf[i : i+wlen])
		// Skip chunks that would split a multi-byte character.
		if !utf8.ValidString(s) {
			continue
		}
		if _, ok := dict[s]; ok == false {
			dict[s] = 0
		} else {
			dict[s] = dict[s] + 1
		}
	}

	return dict
}

// Returns the first unused byte, we need it to store a chunk.
func getFirstUnusedByte(used map[byte]bool) (byte, error) {
	var c byte
	for i := byte(126); i > byte(0); i-- {
		switch i {
		case
			// Non-printable bytes.
			byte(10),
			byte(13),
			byte(34),
			byte(39),
			byte(92):
		default:
			c = i
			if !used[c] {
				used[c] = true
				return c, nil
			}
		}
	}
	return byte(0), errors.New("No more unused bytes\n")
}

// Compresses a buffer into a chunk and chunk keys.
func Compress(buf []byte) ([]byte, []byte, error) {
	used := make(map[byte]bool)
	for _, c := range buf {
		used[c] = true
	}
	keys := []byte{}
	mv := math.MaxInt

	for {
		t, err := getFirstUnusedByte(used)

		if err != nil {
			break
		}

		mk := ""

		for i := LowWord; i < HiWord; i++ {
			d := dict(buf, i)

			for k, v := range d {
				if v > 1 {
					// Calculating length.
					tlen := len(buf) - v*len(k) + v
					slen := tlen + len(k) + len(keys) + 2

					// Map order is random, so ties go to the first chunk alphabetically.
					if slen < mv || slen == mv && mk != "" && k < mk {
						if tlen < len(buf) {
							mk = k
							mv = slen
						}
					}
				}
			}
		}

		if mk != "" {
			buf = bytes.Replace(buf, []byte(mk), []byte{t}, -1)
			buf = append(buf, t)
			buf = append(buf, []byte(mk)...)
			keys = append([]byte{t}, keys...)
		} else {
			break
		}
	}

	return buf, keys, nil
}

// Escapes the characters that cannot appear as they are in a single-quoted JavaScript string.
var jsEscaper = strings.NewReplacer(
	`\`, `\\`,
	`'`, `\'`,
	"\n", `\n`,
	"\r", `\r`,
	"\u2028", `\u2028`,
	"\u2029", `\u2029`,
)

// Uses buf and key to create the javascript decompressor.
func Pack(buf []byte, keys []byte) string {
	return fmt.Sprintf("for(s='%s',i=0;j='%s'[i++];)with(s.split(j))s=join(pop());eval(s)", jsEscaper.Replace(string(buf)), jsEscaper.Replace(string(keys)))
}

func Minify(data []byte) ([]byte, error) {
	m := minify.New()
	m.AddFunc("text/javascript", js.Minify)

	// The minifier modifies its input, so give it a copy.
	src := bytes.Clone(data)

	// It also drops the line break after a "#!" line, which would comment out the
	// whole script. Hide that line from it as a "//" comment and put it back after.
	var hashbang []byte
	if bytes.HasPrefix(data, []byte("#!")) {
		line := data
		if i := bytes.IndexAny(data, "\r\n"); i >= 0 {
			line = data[:i]
		}
		hashbang = append(bytes.Clone(line), '\n')
		copy(src, "//")
	}

	b, err := m.Bytes("text/javascript", src)
	if err != nil {
		return nil, err
	}

	return append(hashbang, b...), nil
}

func Obfuscate(data []byte) (string, error) {
	buf, err := Minify(data)
	if err != nil {
		return "", err
	}

	t, k, err := Compress(buf)

	if err != nil {
		return "", err
	}

	return Pack(t, k), nil
}
