# letsdane, with a change for Fingertip

This is [letsdane](https://github.com/buffrr/letsdane) v0.6.1 without its command and tests, under its own [license](LICENSE). `go.mod` in the root of this repository points here with a `replace` line.

`dialer.go` is changed: when a site has several addresses and one of them sends a certificate that doesn't match the published key, the others are tried too. Upstream stops at the first mismatch. Every connection must still match the published key.
