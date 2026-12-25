# obfuscator
JavaScript obfuscation library for golang

It minifies a script, replaces repeated chunks with single bytes, and wraps the
result in a small unpacker that restores the minified script and runs it with `eval`.

## Install

```
go get github.com/stgleb/obfuscator
```

## Usage

```go
packed, err := obfuscator.Obfuscate([]byte(`
var arr = ["Apple", "Banana", "Pear"];
for (var v in arr) {
    console.log(arr[v])
}
`))
if err != nil {
	log.Fatal(err) // for example, the script has a syntax error
}
fmt.Println(packed)
```

This prints:

```js
for(s='v~ v,~r=["Apple","Banana","Pe~"];for(v in ~r)console.log(~r[v])~ar',i=0;j='~'[i++];)with(s.split(j))s=join(pop());eval(s)
```

`go run ./cmd` runs the same example.

## Good to know

- Small scripts get bigger, because the unpacker is added to them. The one above is
  68 bytes minified and 128 bytes packed.
- The unpacker uses `with`, so it does not run in strict mode or in a JavaScript module.
- It also uses the global variables `s`, `i` and `j`. It overwrites them if the page has its own,
  and a script that starts with something like `var s = s || {}` finds the unpacker's value there.
- The script runs inside `eval`, so its top-level `const`, `let` and `class` names are not visible
  to other scripts. `var` and `function` names are.

## Tests

```
go test ./...
go test -fuzz FuzzRoundTrip -fuzztime 30s
```

`TestRoundTripJS` unpacks scripts in a real JavaScript engine. It needs `node`, or `jsc`
on macOS, and is skipped if there is neither.
