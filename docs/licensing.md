# License and provenance boundaries

| Material | SPDX identifier | Scope and attribution |
|---|---|---|
| Original Go, native helpers, browser code, scripts, tests, API contract, packaging and automation | [Apache-2.0](../LICENSE) | LiteScholar contributors. Preserve the [NOTICE](../NOTICE) file. Explicit fixture exceptions follow. |
| Original prose, diagrams, interface captures and project artwork | [CC-BY-4.0](../LICENSES/CC-BY-4.0.txt) | Credit LiteScholar contributors, link to the [repository](https://github.com/sezeryavuz/lite-scholar) and [license](https://creativecommons.org/licenses/by/4.0/), and identify changes. |
| Authored example records and fictional review names, synthetic responses and generated benchmark and document data | [CC0-1.0](../LICENSES/CC0-1.0.txt) | Dedicated by the LiteScholar project. Includes the explicitly marked example, fixture and sample PDF source files, the frozen JSON files under testdata/bench and generated fictional examples. The generator programs retain their software license unless explicitly marked. |
| Imported, discovered or externally linked content | No project grant | Rights remain with each rights holder. Record and enforce permission separately by operation and edition. |

The [Apache text](https://www.apache.org/licenses/LICENSE-2.0.txt),
[attribution terms](https://creativecommons.org/licenses/by/4.0/legalcode.txt)
and [dedication](https://creativecommons.org/publicdomain/zero/1.0/legalcode.txt)
are reproduced with a single final line break. Third-party notices and license texts retain
their original terms. No logos, professional endorsements or external fonts
are included. The visual examples use the browser's system font stack and
authored shapes. The PDF fixture uses a standard font reference. Any optional
OCR test font is supplied by the local operator and must remain outside the
distribution unless separately cleared.

## Distribution inventory

- The Go runtime uses the [Go license](../LICENSES/Go-BSD-3-Clause.txt).
  Embedded timezone rules come from the toolchain. Track the precise compiler,
  platform and C libraries for each artifact.
- The SQLite driver has the MIT license reproduced in NOTICE. Its embedded
  SQLite amalgamation is [public domain](https://sqlite.org/copyright.html).
- PDFium is obtained separately by archive digest. Package the matching
  original PDFium license and complete native notice tree with its helper.
  JavaScript and XFA must remain disabled. Review the actual components and
  security status again before distributing binaries.
- The optional OCR engine, trained data and codec dependencies have separate
  notices. The source tree carries no language packs or model weights. No
  semantic model is approved for distribution.
- Playwright and its core package are development tools under Apache-2.0.
  The system browser and the developer's toolchain are separate inputs.
  Inspect the base image separately for source and notice obligations.

## Reading the three inventories

Each inventory uses [CycloneDX 1.6 JSON](https://cyclonedx.org/docs/1.6/json/).
Check the subject before using it. The three reports describe different
builds and deliberately retain an incomplete composition.

- **Native archive.** Match the coordinator, reader and PDFium hashes to the
  unpacked files. The Go dependency comes from the compiled program and
  verified module cache. Check the SQLite source ID and embedded timezone
  archive. Direct system imports identify libraries the host supplies.
  Their versions depend on the host. The [publisher archive](https://github.com/bblanchon/pdfium-binaries/releases/tag/chromium%2F8206)
  carries a separate MIT tooling license and 18 original attribution files.
  A notice for a codec cannot establish which version was compiled.
- **Container.** Verify the complete base layer before reading its Debian
  [package records](https://www.debian.org/doc/debian-policy/ch-controlfields.html).
  The report pairs installed versions with the source package, source
  version and a hash of each [copyright file](https://www.debian.org/doc/debian-policy/ch-docs.html).
  Some packages from the same source use one shared attribution file.
  For HTTPS, the container copies the public CA bundle from the pinned
  builder with its Debian attribution (CA-COPYRIGHT) and MPL-2.0 text.
  See the [Debian sources](https://sources.debian.org/src/ca-certificates/)
  and [Mozilla certificate data](https://searchfox.org/mozilla-central/source/security/nss/lib/ckfw/builtins).
  The runtime inventory hashes these files separately. No private trust
  material from the checkout or developer machine enters the image.
  Inspect the actual terms, corresponding sources, patches and license
  obligations before considering redistribution.
- **Development tools.** Go checker modules and Playwright bundles are
  development inputs. The report identifies module licenses, including
  the additional MIT notice for ported YAML code. It lists the npm
  versions declared in the JavaScript sidecars. Review those notices
  and the separate WebP and Emscripten terms in the locked installation.
  The two codec versions are unspecified. The compiler, system browser,
  optional OCR tools and runner environment still need their own review.

The local archive comes with an unsigned [in-toto statement](https://github.com/in-toto/attestation/blob/main/spec/v1/statement.md)
using the [SLSA build provenance format](https://slsa.dev/spec/v1.2/build-provenance).
It binds the archive and inventory digests to a local build record.
Anyone controlling the build directory can replace all three.
Authenticate the builder, sources, signature and distribution independently.

Repository source files and generated license inventories are evidence for
review. They do not clear a particular binary, native codec, feed, host or
user-supplied document for redistribution.
