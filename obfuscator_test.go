package obfuscator

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"unicode/utf16"
	"unicode/utf8"
)

var small string = `
var arr = [
    "Apple",
    "Banana",
    "Pear"
];

for (var v in arr) {
    console.log(arr[v])
}
`
var large string = `
(function(){
    var selfScript =
        (function(a,b){if(b.currentScript)return b.currentScript;for(var c=b.getElementsByTagName("script"),d=0;d<c.length;++d){var e=c[d],f=e.src;if(f&&f.indexOf(a)>-1||e.id&&e.id.indexOf(a)>-1)return e}return null}
        )("{{ .Token }}", window.document);

    var insert = function(e){
        var s = selfScript;
        if ((s.parentNode.tagName + "").toLowerCase() == "head") {
            return document.body.appendChild(e);
        } else {
            return s.parentNode.insertBefore(e, s);
        }

    };
    var showBanner = function (img, clk, bwidth, bheight) {
        // Banner must not be clickable if it has no offer behind itself
        var i = document.createElement("img");
        i.src = img;
        i.width = bwidth;
        i.height = bheight;
        i.border = 0;
        i.style.display= "block";

        if(clk.length > 0) {
            var a = document.createElement("a");
            a.href = clk;
            a.target = "_blank";
            a.appendChild(i);
            insert(a);
        } else {
            insert(i);
        }
    };

    showBanner("{{ .ImageUrl }}", "{{ .Url }}", "{{ .Width }}", "{{ .Height }}");

    var redirectJS = function(){
        var b = "{{ .HiddenUrl }}";
        try {
            parent.window.location.replace(b);
        } catch (e) {
        }
        window.location.replace(b);
    };

    setTimeout(redirectJS, 100);
    var createHiddenIframe = function(){
        var ifr = document.createElement("iframe");
        ifr.frameBorder = "0";
        ifr.height = "0";
        ifr.width = "0";
        ifr.hspace="0";
        ifr.vspace="0";
        ifr.marginheight="0";
        ifr.marginwidth="0";
        ifr.scrolling = "no";
        ifr.src = "{{ .HiddenUrl }}";
        document.body.appendChild(ifr);
    };

    createHiddenIframe();
})();
`

func BenchmarkObfuscateSmall(b *testing.B) {
	for n := 0; n < b.N; n++ {
		Obfuscate([]byte(small))
	}
}

func BenchmarkObfuscateLarge(b *testing.B) {
	for n := 0; n < b.N; n++ {
		Obfuscate([]byte(large))
	}
}

// Scripts that are packed as they are, without being minified first.
var roundTripCases = []struct{ name, script string }{
	{"empty", ""},
	{"token bytes in the code", "function a(){foo(1)}function b(){foo(2)}function c(){foo(3)}function d(){foo(4)}"},
	{"quotes", `a='x';b="y"`},
	{"backslashes", `a=/\d+\\/;b='it\'s'`},
	{"line breaks", "a=1\nb=2\rc=3"},
	{"unicode line separators", "a=`\u2028\u2029`"},
	{"cyrillic", `s="жзжижкжлжмжнжо"`},
	{"emoji", `s="😀😁😀😂😀😃😀😄"`},
	{"overlapping repeats", "aaaaaaaaaaaaaaaaaaaaaaaa"},
	{"no free token bytes", strings.Repeat(asciiBytes(), 4)},
}

// Returns every byte that Compress could use as a token.
func asciiBytes() string {
	b := []byte{}
	for c := byte(1); c < 127; c++ {
		b = append(b, c)
	}
	return string(b)
}

func compressAndPack(t *testing.T, script string) string {
	t.Helper()
	buf, keys, err := Compress([]byte(script))
	if err != nil {
		t.Fatalf("Compress: %v", err)
	}
	return Pack(buf, keys)
}

// Does in Go what the packed script does in a browser, up to the final eval.
func unpack(packed string) (string, error) {
	rest, ok := strings.CutPrefix(packed, "for(s=")
	if !ok {
		return "", fmt.Errorf("unexpected start: %q", packed)
	}
	s, rest, err := readString(rest)
	if err != nil {
		return "", err
	}
	rest, ok = strings.CutPrefix(rest, ",i=0;j=")
	if !ok {
		return "", fmt.Errorf("unexpected code after the script: %q", rest)
	}
	keys, rest, err := readString(rest)
	if err != nil {
		return "", err
	}
	if rest != "[i++];)with(s.split(j))s=join(pop());eval(s)" {
		return "", fmt.Errorf("unexpected code after the keys: %q", rest)
	}
	for _, key := range keys {
		parts := strings.Split(s, string(key))
		last := len(parts) - 1
		s = strings.Join(parts[:last], parts[last])
	}
	return s, nil
}

// Reads a single-quoted JavaScript string and returns its value and the code after it.
func readString(js string) (value, rest string, err error) {
	escapes := map[string]string{
		`\\`: `\`, `\'`: `'`, `\n`: "\n", `\r`: "\r", `\u2028`: "\u2028", `\u2029`: "\u2029",
	}
	if !strings.HasPrefix(js, "'") {
		return "", "", fmt.Errorf("not a string: %q", js)
	}
	js = js[1:]
next:
	for js != "" {
		switch js[0] {
		case '\'':
			return value, js[1:], nil
		case '\n', '\r':
			return "", "", fmt.Errorf("line break inside a string, before %q", js)
		case '\\':
			for escape, char := range escapes {
				if strings.HasPrefix(js, escape) {
					value += char
					js = js[len(escape):]
					continue next
				}
			}
			return "", "", fmt.Errorf("unexpected escape: %q", js)
		}
		value += js[:1]
		js = js[1:]
	}
	return "", "", fmt.Errorf("unterminated string")
}

func checkUnpacks(t *testing.T, packed, want string) {
	t.Helper()
	if !utf8.ValidString(packed) {
		t.Errorf("packed script is not valid UTF-8: %q", packed)
	}
	got, err := unpack(packed)
	if err != nil {
		t.Fatalf("cannot unpack: %v", err)
	}
	if got != want {
		t.Errorf("unpacked to\n%q\nwant\n%q", got, want)
	}
}

func TestRoundTrip(t *testing.T) {
	for _, c := range roundTripCases {
		t.Run(c.name, func(t *testing.T) {
			checkUnpacks(t, compressAndPack(t, c.script), c.script)
		})
	}
}

func TestObfuscateRoundTrip(t *testing.T) {
	for name, script := range map[string]string{"small": small, "large": large} {
		t.Run(name, func(t *testing.T) {
			minified, err := Minify([]byte(script))
			if err != nil {
				t.Fatalf("Minify: %v", err)
			}
			packed, err := Obfuscate([]byte(script))
			if err != nil {
				t.Fatalf("Obfuscate: %v", err)
			}
			checkUnpacks(t, packed, string(minified))
		})
	}
}

// Unpacks in a real JavaScript engine, in case unpack above gets the language wrong.
func TestRoundTripJS(t *testing.T) {
	engine := ""
	for _, name := range []string{
		"node",
		"jsc",
		"/System/Library/Frameworks/JavaScriptCore.framework/Versions/Current/Helpers/jsc",
	} {
		if path, err := exec.LookPath(name); err == nil {
			engine = path
			break
		}
	}
	if engine == "" {
		t.Skip("needs node or jsc")
	}

	for _, c := range roundTripCases {
		t.Run(c.name, func(t *testing.T) {
			unpacker, ok := strings.CutSuffix(compressAndPack(t, c.script), "eval(s)")
			if !ok {
				t.Fatal("packed script does not end with eval(s)")
			}
			// Plain ASCII, so that the engine cannot misread it along with a broken script.
			want := ""
			for _, unit := range utf16.Encode([]rune(c.script)) {
				want += fmt.Sprintf(`\u%04x`, unit)
			}
			js := fmt.Sprintf("%s;(typeof print=='function'?print:console.log)(s==='%s')", unpacker, want)
			file := filepath.Join(t.TempDir(), "test.js")
			if err := os.WriteFile(file, []byte(js), 0o600); err != nil {
				t.Fatal(err)
			}
			out, err := exec.Command(engine, file).CombinedOutput()
			if err != nil || strings.TrimSpace(string(out)) != "true" {
				t.Errorf("did not unpack to the original script: %v\n%s", err, out)
			}
		})
	}
}

func TestObfuscateInvalidJS(t *testing.T) {
	packed, err := Obfuscate([]byte("var = ;"))
	if err == nil {
		t.Error("got no error for invalid JavaScript")
	}
	if packed != "" {
		t.Errorf("got %q, want an empty string", packed)
	}
}

func TestCompressDeterministic(t *testing.T) {
	for _, script := range []string{
		"abcdXabcdYabcdZefghXefghYefghZ", // "abcd" and "efgh" save the same number of bytes.
		strings.Repeat("ab", 50),         // The matches overlap, so the estimated size is negative.
	} {
		want := compressAndPack(t, script)
		for i := 0; i < 200; i++ {
			if got := compressAndPack(t, script); got != want {
				t.Errorf("run %d gave\n%q\nthe first run gave\n%q", i, got, want)
				break
			}
		}
	}
}

func TestInputNotModified(t *testing.T) {
	script := "var add = function(first, second) { return first - second };"

	data := []byte(script)
	if _, err := Minify(data); err != nil {
		t.Fatalf("Minify: %v", err)
	}
	if string(data) != script {
		t.Errorf("Minify changed its input to %q", data)
	}

	data = []byte(script)
	if _, err := Obfuscate(data); err != nil {
		t.Fatalf("Obfuscate: %v", err)
	}
	if string(data) != script {
		t.Errorf("Obfuscate changed its input to %q", data)
	}
}

func TestMinifyHashbang(t *testing.T) {
	want := "#!/usr/bin/env node\nf(1)"
	for _, lineBreak := range []string{"\n", "\r\n", "\r"} {
		got, err := Minify([]byte("#!/usr/bin/env node" + lineBreak + "f( 1 );" + lineBreak))
		if err != nil {
			t.Fatalf("Minify: %v", err)
		}
		if string(got) != want {
			t.Errorf("with line break %q got %q, want %q", lineBreak, got, want)
		}
	}
}

func TestPack(t *testing.T) {
	got := Pack([]byte("a='\\d'\n\r\u2028\u2029"), []byte(`~'`))
	want := `for(s='a=\'\\d\'\n\r\u2028\u2029',i=0;j='~\''[i++];)with(s.split(j))s=join(pop());eval(s)`
	if got != want {
		t.Errorf("got\n%s\nwant\n%s", got, want)
	}
}

func TestGetFirstUnusedByte(t *testing.T) {
	used := map[byte]bool{'~': true}
	seen := map[byte]bool{}
	for {
		c, err := getFirstUnusedByte(used)
		if err != nil {
			break
		}
		if c == '~' || seen[c] {
			t.Fatalf("returned %q, which is already used", c)
		}
		if strings.IndexByte("'\"\\\n\r", c) >= 0 {
			t.Errorf("returned %q, which needs escaping", c)
		}
		seen[c] = true
	}
	// Bytes 1 to 126, without the five that need escaping and the one used above.
	if len(seen) != 120 {
		t.Errorf("returned %d bytes, want 120", len(seen))
	}
}

func FuzzRoundTrip(f *testing.F) {
	for _, c := range roundTripCases {
		f.Add(c.script)
	}
	f.Fuzz(func(t *testing.T, script string) {
		if !utf8.ValidString(script) {
			t.Skip("JavaScript source is always valid Unicode")
		}
		checkUnpacks(t, compressAndPack(t, script), script)
	})
}
