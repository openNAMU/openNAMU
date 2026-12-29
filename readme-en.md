[(en-US)](./readme-en.md) | [(ko-KR)](./readme.md)

# openNAMU
[![Go 1.27+](https://img.shields.io/badge/go-%3E%3D1.27-blue.svg)](https://go.dev/)
[![LICENSE](https://img.shields.io/badge/license-BSD%203--Clause-lightgrey.svg)](./LICENSE)

![](https://raw.githubusercontent.com/openNAMU/openNAMU/beta/.github/logo.png)

openNAMU is a Go-based wiki engine.

## Getting Started

Download the binary for your operating system and architecture from the [Releases page](https://github.com/openNAMU/openNAMU/releases).

| Operating system | Binary |
| --- | --- |
| Linux amd64 | main.amd64.bin |
| Linux arm64 | main.arm64.bin |
| Windows amd64 | main.amd64.exe |
| Windows arm64 | main.arm64.exe |
| macOS arm64 | main.mac.arm64.bin |

### Linux

```bash
./main.amd64.bin
```

### Docker Hub

The image publishes `linux/amd64` and `linux/arm64` builds. The `latest` tag follows regular releases; use a version tag to pin a release.

```sh
docker run -d --name opennamu --restart unless-stopped \
  -p 3000:3000 \
  -v opennamu-data:/data \
  opennamu/opennamu:latest
```

The `/data` volume stores the database, `data/set.json`, uploaded files, and other runtime data. Keep it when replacing the container with a newer image. The image runs as UID/GID `10001`; named Docker volumes are ready to use, while a bind-mounted directory must be writable by that ID. Container upgrades should use a new image rather than enabling openNAMU's in-place binary updater.

### Alpine Linux

The prebuilt Linux binaries require glibc-compatible runtime libraries. Alpine Linux uses musl libc, so additional compatibility packages are required.

For SQLite:

```sh
apk add --no-cache gcompat
```

For To use PostgreSQL, set `db_type` to `postgres` and put the connection details in `data/postgres.json`. When the database does not exist the server creates it on startup, so the role needs `CREATEDB`.

```json
{"db_type":"postgres","db":"openNAMU"}
```

```json
{"host":"127.0.0.1","port":"5432","user":"opennamu","password":"password","sslmode":"disable"}
```

SQLite/MySQL syntax such as `?` placeholders, `limit ?, ?`, `collate nocase` and `id + 0` is translated automatically for PostgreSQL. Case-insensitive comparisons use a non-deterministic ICU collation (`opennamu_ci`), so PostgreSQL 12 or newer is required. Automatic backup (`back_up`) only works for local file databases.

Turso:

```sh
apk add --no-cache gcompat libgcc
```

After installing the required packages, run the standard Linux binary normally.

These instructions were verified on Alpine Linux 3.19 (amd64). Other Alpine versions and arm64 have not yet been verified.

### Windows

```powershell
.\main.amd64.exe
```

The default port is `3000`. It can be changed with the first argument.

```bash
./main.amd64.bin 3000
```

Add `--localhost` when the server should only be accessible from the same computer.

```bash
./main.amd64.bin --localhost
./main.amd64.bin 3000 --localhost
```

If the server cannot start normally, run the emergency tool mode.

```bash
./main.amd64.bin em
```

## For developers

Use this section when modifying the source code or building the project yourself.

### Clone

You can clone this repository by entering the following command at the terminal or command prompt:

- Regular: `git clone -b beta https://github.com/openNAMU/openNAMU.git`

### Build and test

Go 1.27 or later is required to build from source.

```bash
./linux.sh linux_amd64
```

On Windows, use the following commands:

```powershell
.\windows.ps1 windows_amd64
```

You can also build the server directly:

```bash
go build -o main .
./main
```

Run the following checks before submitting changes:

```bash
go test ./...
go vet ./...
```

### Skin SCSS (optional)

If a skin has `.scss` (or `.sass`) next to the CSS path and no `.css` file exists, the server compiles it with a pure-Go Sass compiler at startup and when the source or an import changes.

- `@use`/`@import` is restricted to the skin's own directory.
- An existing `.css` file takes precedence.
- Skins using `.cache_vN` should bump the version when SCSS changes.
- Built-in skins embedded in the binary ship compiled CSS and are not targeted by this feature.

### Docker Hub publishing (maintainers)

The tag release workflow publishes a multi-platform image after the binary release succeeds. To enable it, set the GitHub Actions repository variable `DOCKERHUB_PUBLISH` to `true`, add the `DOCKERHUB_USERNAME` and `DOCKERHUB_TOKEN` secrets (use a Docker Hub access token), and, if needed, set `DOCKERHUB_IMAGE` to the lowercase `namespace/repository` image name. The default image is `opennamu/opennamu`. Version tags are published as-is; `latest` is only moved by tags without a prerelease suffix.

## Database configuration

The default database configuration is stored in `data/set.json`.

```json
{"db_type":"sqlite","db":"data"}
```

With this setting, SQLite uses `data.db` in the working directory. If no configuration exists, SQLite `data.db` is used by default.

To use MySQL, set `data/set.json` as follows and put the connection details in `data/mysql.json`.

```json
{"db_type":"mysql","db":"openNAMU"}
```

```json
{"user":"username","password":"password","host":"127.0.0.1","port":"3306"}
```

To use the Turso engine (local file), set `db_type` to `turso`. The file name is interpreted the same way as SQLite, and `data.db` is opened with the Turso embedded driver without any server or network connection.

```json
{"db_type":"turso","db":"data"}
```

Selecting `turso` enables the MVCC journal mode (`journal_mode = mvcc`) by default, which reduces concurrent write conflicts. However, MVCC is still an experimental feature, so back up important wiki data regularly. The automatic backup (`back_up`) supports both SQLite and Turso; Turso backup files can only be opened with the Turso driver. Limitations:

- After writing data with Turso, you must run a checkpoint before switching `db_type` back to `sqlite`, otherwise the changes are not visible.
- Do not open the database file with another process (e.g. the sqlite3 CLI) while the server is running.
- turso cannot be selected on windows/arm64 binaries (no prebuilt library).

Always back up the database and configuration files before migrating an existing installation.

## File storage

Uploaded files can be stored in the `database` or on `local disk`, selected in the admin setting `File storage`.

- New installations default to `database`. Existing installations keep `local disk` unless the setting is changed.
- Changing the storage mode does not migrate existing files, but files stored in the previous mode remain readable.
- Database storage increases size by about 33% due to base64 encoding, growing the database and its backups. When the SQLite/Turso automatic backup (`back_up`) is enabled, uploaded files are included in the backup.
- Wikis with large media (e.g. videos) should use `local disk`.

## Current status

openNAMU uses the `beta` channel as its regular release channel. The previous `stable` channel has been merged into `beta`.

- Runs as a single Go server.
- Supports SQLite, MySQL, and Turso (embedded).
- The default skins and language data are embedded in the binary.
- The NamuMark compatibility renderer is still being improved.
- Edit requests and section editing are currently unavailable.

## Reverse proxy / IP identification

openNAMU obtains the client address from the direct TCP connection or from a
forwarded header, chosen by the **Header to get IP** setting. The **Trusted
proxies** field (comma- or newline-separated IP addresses / CIDR networks) limits
which forwarded IPs are believed: a `X-Real-IP` or `CF-Connecting-IP` header is
honored only when the direct connecting peer is listed. List your reverse proxy
(not end clients). An empty list means no proxy is trusted and the direct peer is
always used. The catch-all `0.0.0.0/0` / `::/0` is rejected.

- **nginx**: add the nginx host IP to *Trusted proxies* and set *Header to get IP*
  to `HTTP_X_REAL_IP` (with `proxy_set_header X-Real-IP $remote_addr;`) to see the
  real client address. Without a trusted proxy, openNAMU sees the nginx IP.
- **Apache**: add the Apache host IP to *Trusted proxies* and set *Header to get IP*
  to `HTTP_X_REAL_IP`. In the virtual host use `ProxyPreserveHost On`,
  `RequestHeader set X-Real-IP "%{REMOTE_ADDR}s"`,
  `ProxyPass / http://127.0.0.1:3000/`, and
  `ProxyPassReverse / http://127.0.0.1:3000/` (requires `mod_proxy`,
  `mod_proxy_http`, and `mod_headers`). When Apache and openNAMU run on the same
  host, the trusted proxy is `127.0.0.1` (or `::1` for IPv6).
- **Cloudflare**: set *Header to get IP* to `HTTP_CF_CONNECTING_IP` and add your
  Cloudflare edge IP range to *Trusted proxies*.
- **Python WSGI (`app.py`)**: the bridge replaces client-supplied IP-forwarding
  headers with the validated WSGI `REMOTE_ADDR`. If a reverse proxy is in front
  of WSGI, configure the WSGI server/proxy middleware to put the client IP in
  `REMOTE_ADDR` only after validating the immediate proxy. Otherwise, openNAMU
  sees the WSGI peer address. Trust only the exact WSGI-to-Go peer in the Go
  backend (normally `127.0.0.1`) and use a forwarding-header mode for the bridge
  address to be applied. Without that trust entry, Go ignores the bridge headers
  and uses its peer address as the identity; do not trust the whole loopback range
  or grant elevated IP permissions to the bridge address.

Restart openNAMU after changing the setting.

## Subpath deployment

The default is root deployment (`/`), which remains compatible with existing behavior. To deploy under a subpath such as `/wiki`, set the `NAMU_BASE_PATH` environment variable when starting the server.

```bash
NAMU_BASE_PATH=/wiki ./main.amd64.bin
```

- The value must start with `/` and contain only ASCII letters, digits, `/`, `-`, `_`, `.`, and `~`. `%`, spaces, non-ASCII characters, `//`, and `.` or `..` path segments are rejected. A trailing `/` is removed during normalization.
- An invalid value prevents the server from starting. Restart the server after changing the value.
- When `NAMU_BASE_PATH` is unset or empty, existing root URLs and behavior are unchanged.
- Every request must include the `NAMU_BASE_PATH` prefix. For example, `/wiki` redirects permanently to `/wiki/`.
- For Docker, pass `-e NAMU_BASE_PATH=/wiki` to `docker run`.
- The reverse proxy must forward the prefix unchanged. For example, with nginx use `location /wiki/ { proxy_pass http://127.0.0.1:3000; ... }`; do not add a trailing `/` to `proxy_pass` because that strips the prefix.
- When using OAuth, register each provider's redirect URI with the subpath, for example `https://example.com/wiki/login/github/callback`.
- Absolute URLs in RSS, sitemap, robots.txt, and IndexNow include the base path automatically. Set the domain setting to the scheme and host only.

### Custom skins

The built-in Ringo and main_css skins support subpath deployment. Custom skins can use:

- `{{ base_path }}`: template variable (for example, `/wiki`)
- `{{ "/w/Document"|url_for }}`: Pongo2 filter that prefixes a root-relative path with the base path
- `window.OpenNAMUBasePath` and `window.opennamu_url("/api/...")`: JS globals/helper injected into HTML `<head>` when a base path is configured
- Root-relative static HTML attributes such as `href`, `src`, `action`, `formaction`, `srcset`, and `<object data>` are prefixed automatically by `Get_template`.

Notes:
- `url(/...)` inside custom CSS files, inline `<style>`, or `style` attributes is not rewritten automatically; use relative URLs such as `../...`.
- Root-relative URLs in custom JavaScript (`fetch("/...")`, `location.href="/..."`, `location.pathname` comparisons) are not rewritten automatically; use `window.opennamu_url()` or `window.OpenNAMUBasePath`.
- External URLs, `//host`, `#anchor`, and URLs that already include the base path are left unchanged.

## Contribute

openNAMU may contain untested bugs. Reporting them helps improve the project. [Create an Issue](https://github.com/openNAMU/openNAMU/issues/new).

openNAMU is an open source project. You can modify the code and submit a [Pull Request](https://github.com/openNAMU/openNAMU/compare).

## License

openNAMU is licensed under the [BSD 3-Clause License](./LICENSE). Please refer to the documentation for details.

### External Projects

- [Quotes icon - Dave Gandy](http://www.flaticon.com/free-icon/quote-left_25672)
- [highlight.js](https://highlightjs.org/)
- [KaTeX](https://katex.org/)
- [Feather](https://feathericons.com/)
- [go.mod](./go.mod)

### Contributors

- [Team Croatia](https://github.com/TeamCroatia)
- Basix
- Efrit
- Others

## Supported markup

- NamuMark
- Markdown
- MacroMark
- Raw

## Etc.

- Owner rights are granted to the first registrant.
- The default port is `3000`.
- [Contributors](https://github.com/openNAMU/openNAMU/graphs/contributors)
- [Old History 1](https://github.com/openNAMU/openNAMU-Backup)
