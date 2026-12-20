# Fingertip

**Note:** This project is experimental use at your own risk.

This is a community fork of [Fingertip](https://github.com/imperviousinc/fingertip) by [Buffrr](https://github.com/buffrr), maintained by [AcoSmrkas](https://github.com/AcoSmrkas). It isn't affiliated with or endorsed by Impervious. [CHANGELOG.md](CHANGELOG.md) lists what is different.

Fingertip is a menubar app that runs a [lightweight decentralized resolver](https://github.com/handshake-org/hnsd) to resolve names from the [Handshake](https://handshake.org) root zone. It can also resolve names from external namespaces such as the Ethereum Name System. Fingertip integrates with [letsdane](https://github.com/buffrr/letsdane) to provide TLS support without relying on a centralized certificate authority. 


<img width="600" src="https://user-images.githubusercontent.com/41967894/127166063-fedf072c-fa5e-45e3-acac-bfb46f256831.png" />

## Install

You can use a pre-built binary from [releases](https://github.com/AcoSmrkas/fingertip/releases) or build your own from source.

### MacOS

For Apple silicon, macOS 13 or later. Open the `.dmg` and drag Fingertip to Applications.

The app isn't signed with an Apple Developer ID, so macOS blocks it the first time you open it. Close the warning, go to System Settings > Privacy & Security, scroll down and click "Open Anyway". On macOS 14 and earlier you can also Control-click the app and choose Open.

Safari can't load Handshake sites over HTTPS, because Apple limits how many domains a certificate can exclude. Use Firefox instead.

### Linux

For x86-64 with glibc 2.35 or later, such as Ubuntu 22.04. Make the `.AppImage` executable and run it. If it complains about FUSE, install `libfuse2` or run it with `--appimage-extract-and-run`. A page opens that shows how to set up your browser.

### Windows

This fork has no Windows build yet.

## Opening a site

Type the name with a slash at the end, such as `mew.erg/` or `listed/`. Without the slash, most browsers search for it instead.

## Configuration
You can set these as environment variables prefixed with `FINGERTIP_` or store it in the app config directory as `fingertip.env`

```
# letsdane proxy address
PROXY_ADDRESS=127.0.0.1:9590
# hnsd root server address
ROOT_ADDRESS=127.0.0.1:9591
# hnsd recursive resolver address
RECURSIVE_ADDRESS=127.0.0.1:9592
# Connect your own Ethereum full node/or blockchain provider such as Infura
#ETHEREUM_ENDPOINT=/home/user/.ethereum/geth.ipc or
#ETHEREUM_ENDPOINT=https://mainnet.infura.io/v3/YOUR-PROJECT-ID
```

## Build from source

Go 1.26+ is required. Build hnsd from its current master branch: the v2.0.0 release can no longer resolve many regular domains, such as .com.

```
$ git clone https://github.com/AcoSmrkas/fingertip
```

### MacOS

```
$ brew install git automake autoconf libtool
$ git clone https://github.com/AcoSmrkas/fingertip
$ cd fingertip && ./builds/macos/build.sh
```

This also builds hnsd, Unbound and OpenSSL from source. Use `./builds/macos/build.sh dmg` to package the app as well.

For development, you can run fingertip from the following path:
```
$ ./builds/macos/Fingertip.app/Contents/MacOS/fingertip
```
        
Configure your IDE to output to this directory or continue to use `build.sh` when making changes (it will only build hnsd once).

### Windows

Follow [hnsd](https://github.com/handshake-org/hnsd) build instructions for windows. Copy hnsd.exe binary and its dependencies (libcrypto, libssl and libunbound dlls) into the `fingertip/builds/windows` directory.
You no longer need to use MSYS shell.

```
$ choco install mingw
$ go build -trimpath -o ./builds/windows/  -ldflags "-H windowsgui"
```

### Linux

Follow [hnsd](https://github.com/handshake-org/hnsd) build instructions for Linux. Copy hnsd binary into the `fingertip/builds/linux/appdir/usr/bin` directory.

```
$ go build -trimpath -o ./builds/linux/appdir/usr/bin/
```


## Credits

Fingertip was created by [Buffrr](https://github.com/buffrr) and released by [Impervious](https://github.com/imperviousinc). These people contributed to it:

- [Rithvik Vibhu](https://github.com/rithvikvibhu): Linux AppImage and automated builds
- [apbigcod](https://github.com/apbigcod): names in other scripts (punycode)
- Hasan Adams: reviewing and merging contributions
- [AcoSmrkas](https://github.com/AcoSmrkas): this fork

Fingertip uses [hnsd](https://github.com/handshake-org/hnsd) a lightweight Handshake resolver, [letsdane](https://github.com/buffrr/letsdane) for TLS support and [go-ethereum](https://github.com/ethereum/go-ethereum) for .eth and Ethereum [HIP-5](https://github.com/handshake-org/HIPs/blob/master/HIP-0005.md) lookups.

- hnsd is by Christopher Jeffrey and contributors. It uses [Unbound](https://nlnetlabs.nl/projects/unbound/) by NLnet Labs, [OpenSSL](https://www.openssl.org), [libuv](https://libuv.org) and [libsecp256k1](https://github.com/bitcoin-core/secp256k1).
- letsdane is by Buffrr, [yagikota](https://github.com/yagikota), [Anunayj](https://github.com/Anunayj) and [rafork](https://github.com/rafork). This repository has a [changed copy](third_party/letsdane).

The name "fingertip" was stolen from [@pinheadmz](https://github.com/pinheadmz)

## License

Fingertip is licensed under the [Apache License 2.0](LICENSE). The apps include the licenses of everything they are built from, in `Contents/Resources/Licenses` on macOS and `usr/share/doc` on Linux. go-ethereum's library is under the LGPL 3.0; the source and build scripts for the whole app are in this repository.
