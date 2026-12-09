module github.com/skudra-go/ant-examples/dialect-parts

go 1.27

require (
	github.com/google/uuid v1.6.0
	github.com/skudra-go/ant v0.0.0
	modernc.org/sqlite v1.64.0
)

require (
	github.com/dustin/go-humanize v1.1.0 // indirect
	github.com/mattn/go-isatty v0.0.24 // indirect
	github.com/ncruces/go-strftime v1.1.0 // indirect
	github.com/remyoudompheng/bigfft v0.0.0-20230129092748-24d4a6f8daec // indirect
	golang.org/x/sys v0.49.0 // indirect
	modernc.org/libc v1.80.1 // indirect
	modernc.org/mathutil v1.7.1 // indirect
	modernc.org/memory v1.12.1 // indirect
)

// This example needs migration support made of parts, which is not released
// yet, so it builds against a checkout beside this repository. Once ant is
// tagged with it, delete this line and require the tag.
replace github.com/skudra-go/ant => ../../../ant
