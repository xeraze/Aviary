# Third-party components

Aviary is distributed under GPL-3.0-or-later. The components below keep their
own licenses and are included in the installer or used at build time.

| Component | Version | License |
| --- | --- | --- |
| Go runtime (statically linked) | 1.26 | BSD-3-Clause |
| modernc.org/sqlite | 1.64.0 | BSD-3-Clause |
| klauspost/compress | 1.21.0 | BSD-3-Clause |
| dop251/goja | 2026-12-13 | MIT |
| golang.org/x/sys | 0.51.0 | BSD-3-Clause |
| golang.org/x/text | 0.43.0 | BSD-3-Clause |
| Microsoft Edge WebView2 SDK + Runtime | 1.0 | Microsoft license |
| NSIS (build only) | 3.x | zlib/libpng |

The remaining Go modules listed in `agent\go.mod` are indirect dependencies of
the projects above and keep their respective licenses. License texts are
available in the Go module cache and upstream repositories. The Microsoft
WebView2 Runtime is installed by Windows or supplied by Microsoft and is not
redistributed inside the Aviary installer.
