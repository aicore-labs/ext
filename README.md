# ext

Shared Go library for the Agent Studio **extension package format**: manifest
parsing and validation, the signed `.zip` bundle, Ed25519 signatures and the
on-disk install layout.

Both the host app ([core](https://github.com/aicore-labs/core)) and the
developer CLI ([cli](https://github.com/aicore-labs/cli)) depend on this module
so that validation, packing and installing agree byte for byte.

## Packages

| Package | Responsibility |
|---|---|
| `manifest` | parse and validate `manifest.json` (schema, ranges, semver, paths) |
| `bundle` | read/write the extension `.zip`, digests, safe extraction |
| `signature` | Ed25519 key handling, signing and verification |
| `install` | inspect and install a bundle into the versioned layout |
| `registry` | in-memory/store registry of installed extension versions |

```bash
go get github.com/aicore-labs/ext
```

```go
import (
    "github.com/aicore-labs/ext/install"
    "github.com/aicore-labs/ext/manifest"
)
```

## Test

```bash
go test ./...
```

The module has no third-party dependencies.

## Protocol

The wire protocol (as-ext v1) lives with each SDK: see
[py-sdk](https://github.com/aicore-labs/py-sdk), [go-sdk](https://github.com/aicore-labs/go-sdk),
[node-sdk](https://github.com/aicore-labs/node-sdk) and [ui-sdk](https://github.com/aicore-labs/ui-sdk).
