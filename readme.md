[(en-US)](./readme-en.md) | [(ko-KR)](./readme.md)

# 오픈나무
[![Go 1.27 이상](https://img.shields.io/badge/go-%3E%3D1.27-blue.svg)](https://go.dev/)
[![라이선스](https://img.shields.io/badge/license-BSD%203--Clause-lightgrey.svg)](./LICENSE)

![](https://raw.githubusercontent.com/openNAMU/openNAMU/beta/.github/logo.png)

오픈나무는 Go 기반의 위키 엔진입니다.

## 시작하기

릴리즈 페이지에서 사용하는 운영체제와 아키텍처에 맞는 바이너리를 내려받아 실행할 수 있습니다.

[릴리즈 페이지](https://github.com/openNAMU/openNAMU/releases)에서 다음 파일 중 하나를 내려받으세요.

| 운영체제 | 바이너리 |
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

이미지는 `linux/amd64`, `linux/arm64`를 지원합니다. `latest`는 정식 릴리즈에만 갱신되므로 버전을 고정하려면 버전 태그를 사용하세요.

```sh
docker run -d --name opennamu --restart unless-stopped \
  -p 3000:3000 \
  -v opennamu-data:/data \
  opennamu/opennamu:latest
```

`/data` 볼륨에 DB, `data/set.json`, 업로드 파일 등 실행 중 생성되는 데이터가 저장됩니다. 새 이미지로 컨테이너를 교체할 때도 이 볼륨을 유지하세요. 이미지는 UID/GID `10001`로 실행됩니다. Docker named volume은 바로 사용할 수 있지만, 호스트 디렉터리를 bind mount할 때는 해당 UID가 쓸 수 있어야 합니다. 컨테이너에서는 openNAMU 자체 바이너리 업데이트 대신 새 이미지를 받아 교체하세요.

### Alpine Linux

정제된 Linux 바이너리는 glibc 호환 런타임 라이브러리가 필요합니다. Alpine Linux는 musl libc를 사용하므로 추가 호환 패키지가 필요합니다.

SQLite는:

```sh
apk add --no-cache gcompat
```

Turso는:

```sh
apk add --no-cache gcompat libgcc
```

필요한 패키지를 설치한 후 표준 Linux 바이너리를 보통 그대로 실행하면 됩니다.

이 지침은 Alpine Linux 3.19(amd64)에서 확인되었습니다. 다른 Alpine 버전과 arm64는 아직 확인되지 않았습니다.

### Windows

```powershell
.\main.amd64.exe
```

기본 포트는 `3000`이며, 실행 시 첫 번째 인자로 변경할 수 있습니다.

```bash
./main.amd64.bin 3000
```

외부에서 접근하지 않고 같은 컴퓨터에서만 사용할 때는 `--localhost`를 추가합니다.

```bash
./main.amd64.bin --localhost
./main.amd64.bin 3000 --localhost
```

서버가 정상적으로 시작되지 않을 때는 이머전시 툴을 실행할 수 있습니다.

```bash
./main.amd64.bin em
```

## 개발자용

소스 코드를 수정하거나 직접 빌드하려는 경우에 참고하세요.

### 클론

아래 명령을 터미널(명령 프롬프트)에 입력하여 본 리포지토리를 클론할 수 있습니다.

- 일반: `git clone -b stable https://github.com/openNAMU/openNAMU.git`
- 베타: `git clone -b beta https://github.com/openNAMU/openNAMU.git`

### 빌드 및 테스트

소스에서 빌드하려면 Go 1.27 이상이 필요합니다.

```bash
./linux.sh linux_amd64
```

Windows에서는 다음 명령을 사용할 수 있습니다.

```powershell
.\windows.ps1 windows_amd64
```

직접 빌드하려면 다음 명령을 사용할 수 있습니다.

```bash
go build -o main .
./main
```

변경 사항을 확인할 때는 다음 명령을 사용할 수 있습니다.

```bash
go test ./...
go vet ./...
```

### 스킨 SCSS (선택)

스킨의 CSS 경로와 같은 위치에 `.scss`(또는 `.sass`) 파일이 있고 `.css` 파일이 없으면, 서버 시작 시와 파일/import 변경 시 순수 Go Sass 컴파일러로 CSS를 생성해 제공합니다.

- `@use`/`@import`는 해당 스킨 디렉터리 안에서만 허용됩니다.
- 기존 `.css` 파일이 있으면 `.css`가 우선합니다.
- `.cache_vN` 캐시를 쓰는 스킨은 SCSS를 바꿀 때 버전을 올리세요.
- 바이너리에 내장된 기본 스킨은 컴파일된 CSS를 포함하므로 이 기능의 대상이 아닙니다.

### Docker Hub 이미지 게시 (관리자)

태그 릴리즈 워크플로는 바이너리 릴리즈가 성공한 뒤 멀티아키텍처 이미지를 게시합니다. 활성화하려면 GitHub Actions 저장소 변수 `DOCKERHUB_PUBLISH`를 `true`로 설정하고, Docker Hub 액세스 토큰을 `DOCKERHUB_TOKEN` 시크릿으로, 로그인 이름을 `DOCKERHUB_USERNAME` 시크릿으로 등록하세요. 필요하면 `DOCKERHUB_IMAGE` 변수에 소문자 `namespace/repository` 이름을 설정합니다. 기본 이미지는 `opennamu/opennamu`입니다. 버전 태그는 그대로 게시하고, 하이픈이 없는 정식 태그만 `latest`를 갱신합니다.

## 데이터베이스 설정

기본 설정은 `data/set.json`에서 지정합니다.

```json
{"db_type":"sqlite","db":"data"}
```

위 설정에서는 실행 디렉터리의 `data.db`를 SQLite 데이터베이스로 사용합니다. 설정이 없으면 SQLite의 `data.db`를 기본값으로 사용합니다.

MySQL을 사용하려면 `data/set.json`을 다음처럼 작성하고 `data/mysql.json`에 접속 정보를 넣습니다.

```json
{"db_type":"mysql","db":"openNAMU"}
```

```json
{"user":"username","password":"password","host":"127.0.0.1","port":"3306"}
```

PostgreSQL을 사용하려면 `db_type`을 `postgres`로 지정하고 `data/postgres.json`에 접속 정보를 넣습니다. 데이터베이스가 없으면 서버가 시작할 때 생성하므로 계정에 `CREATEDB` 권한이 필요합니다.

```json
{"db_type":"postgres","db":"openNAMU"}
```

```json
{"host":"127.0.0.1","port":"5432","user":"opennamu","password":"password","sslmode":"disable"}
```

PostgreSQL은 `?` 플레이스홀더, `limit ?, ?`, `collate nocase`, `id + 0` 같은 SQLite/MySQL 문법을 서버가 자동으로 변환해 실행합니다. 대소문자 무시 비교에는 비결정적 ICU 콜레이션(`opennamu_ci`)을 사용하므로 PostgreSQL 12 이상이 필요합니다. 자동 백업(`back_up`)은 로컬 파일 DB에서만 동작합니다.

Turso 엔진(로컬 파일)을 사용하려면 `db_type`을 `turso`로 지정합니다. 파일 이름은 SQLite와 같은 방식으로 해석되며, 서버나 네트워크 접속 없이 `data.db`를 Turso 임베디드 드라이버로 엽니다.

```json
{"db_type":"turso","db":"data"}
```

`turso`를 선택하면 MVCC 저널 모드(`journal_mode = mvcc`)가 기본 적용되어 동시 쓰기 충돌이 완화됩니다. 단, MVCC는 아직 실험적 기능이므로 중요한 위키 데이터는 정기적으로 백업하세요. 자동 백업(`back_up`)은 SQLite와 Turso 모두 지원하며, 백업 파일은 Turso 드라이버로만 열 수 있습니다. 제약 사항은 다음과 같습니다.

- Turso로 데이터를 쓴 뒤 `db_type`을 `sqlite`로 되돌리려면 먼저 체크포인트를 실행해야 변경 사항이 보입니다.
- 서버 실행 중 데이터베이스 파일을 sqlite3 CLI 등 다른 프로세스로 열지 마세요.
- windows/arm64 바이너리에서는 turso를 선택할 수 없습니다(기본 제공 라이브러리 미제공).

기존 데이터베이스를 전환하기 전에는 반드시 데이터베이스와 설정 파일을 백업하세요.

## 파일 저장 방식

업로드 파일은 `데이터베이스` 또는 `로컬 디스크`에 저장할 수 있으며, 관리자 설정의 `파일 저장 방식`에서 선택합니다.

- 신규 설치는 `데이터베이스`가 기본입니다. 기존 설치는 설정을 바꾸지 않는 한 `로컬 디스크`를 그대로 사용합니다.
- 저장 방식을 바꿔도 기존 파일은 자동으로 이전되지 않습니다. 다만 이전 방식으로 저장된 파일도 계속 읽을 수 있습니다.
- 데이터베이스 저장은 base64 인코딩으로 약 33% 크기가 늘어나 데이터베이스와 백업 파일이 커집니다. SQLite/Turso 자동 백업(`back_up`)을 켜면 업로드 파일도 함께 백업됩니다.
- 대용량 영상처럼 파일 크기가 큰 위키는 `로컬 디스크`가 적합합니다.

## 현재 상태

오픈나무는 현재 beta 단계입니다.

- Go 단일 서버로 실행합니다.
- SQLite, MySQL, Turso(임베디드)를 지원합니다.
- 기본 스킨과 언어 데이터는 바이너리에 포함됩니다.

## 역방향 프록시 / IP 식별

오픈나무는 **IP를 가져올 헤더** 설정에 따라 직접 TCP 연결 또는 전달 헤더에서
클라이언트 주소를 가져옵니다. **신뢰할 프록시** 필드는 쉼표나 줄바꿈으로 구분한
IP 주소/CIDR 네트워크이며, 직접 연결 대시(접속 원)가 여기 포함된 경우에만
`X-Real-IP` 또는 `CF-Connecting-IP` 헤더가 적용됩니다. 프록시/리버스 프록시
주소를 기재하십시오(클라이언트 주소가 아닙니다). 공백이면 신뢰할 프록시가
없어 직접 연결 주소가 사용됩니다. `0.0.0.0/0` / `::/0`은 거부됩니다.

- **nginx**: nginx 주소를 *신뢰할 프록시*에 추가하고 *IP를 가져올 헤더*를
  `HTTP_X_REAL_IP`로 설정하세요(`proxy_set_header X-Real-IP $remote_addr;`.
  신뢰할 프록시가 없으면 오픈나무는 nginx 주소를 봅니다).
- **Apache**: Apache 주소를 *신뢰할 프록시*에 추가하고 *IP를 가져올 헤더*를
  `HTTP_X_REAL_IP`로 설정하세요. 가상 호스트에 `ProxyPreserveHost On`,
  `RequestHeader set X-Real-IP "%{REMOTE_ADDR}s"`,
  `ProxyPass / http://127.0.0.1:3000/`,
  `ProxyPassReverse / http://127.0.0.1:3000/`를 추가합니다(`mod_proxy`,
  `mod_proxy_http`, `mod_headers` 필요). Apache와 오픈나무가 같은 서버라면
  신뢰할 프록시는 `127.0.0.1`(IPv6는 `::1`)입니다.
- **Cloudflare**: *IP를 가져올 헤더*를 `HTTP_CF_CONNECTING_IP`로 설정하고
  Cloudflare 엿지 IP 구간을 *신뢰할 프록시*에 추가하십시오.
- **Python WSGI (`app.py`)**: 브리지는 클라이언트가 보낸 IP 전달 헤더를
  검증된 WSGI `REMOTE_ADDR`로 대체합니다. WSGI 앞에 역방향 프록시가 있다면
  직접 연결 프록시를 검증한 뒤에만 WSGI 서버/프록시 미들웨어가 클라이언트 IP를
  `REMOTE_ADDR`에 설정하도록 구성하십시오. 그렇지 않으면 오픈나무는 WSGI 피어
  주소를 사용합니다. Go 백엔드에서는 WSGI-to-Go 피어(일반적으로 `127.0.0.1`)만
  *신뢰할 프록시*에 추가하고 전달 헤더 모드를 사용해야 해당 주소가 적용됩니다.
  이 설정이 없으면 Go는 전달 헤더를 무시하고 피어 주소를 사용자 식별자로 사용하므로
  전체 루프백 대역을 신뢰하거나 브리지 주소에 높은 IP 권한을 부여하지 마십시오.

설정을 변경한 뒤 오픈나무를 재시작하십시오.

## 하위 경로 배포

기본값은 루트(`/`) 배포이며 기존 동작과 호환됩니다. `/wiki` 같은 하위 경로에 배포하려면 서버 시작 시 환경변수 `NAMU_BASE_PATH`를 설정합니다.

```bash
NAMU_BASE_PATH=/wiki ./main.amd64.bin
```

- 값은 `/`로 시작하는 ASCII 경로여야 합니다. 허용 문자는 영문 대소문자, 숫자, `/`, `-`, `_`, `.`, `~`이며 `%`, 공백, 비ASCII 문자, `//`, `.` 또는 `..` 경로 조각은 거부됩니다. 끝의 `/`는 정규화 과정에서 제거됩니다.
- 잘못된 값이면 서버가 시작되지 않습니다. 값을 변경한 뒤에는 서버를 재시작하세요.
- `NAMU_BASE_PATH`가 설정되지 않았거나 비어 있으면 기존 루트 URL과 동작이 그대로 유지됩니다.
- 모든 요청은 `NAMU_BASE_PATH` prefix를 포함해야 합니다. 예를 들어 `/wiki`는 `/wiki/`로 영구 리다이렉트됩니다.
- Docker에서는 `docker run`에 `-e NAMU_BASE_PATH=/wiki`를 전달합니다.
- 역방향 프록시는 prefix를 제거하지 말고 그대로 전달해야 합니다. 예를 들어 nginx에서는 `location /wiki/ { proxy_pass http://127.0.0.1:3000; ... }`를 사용하며, `proxy_pass` 끝에 `/`를 붙이면 prefix가 제거되므로 주의하세요.
- OAuth를 사용하는 경우 각 provider의 리다이렉트 URI에 하위 경로를 포함해 등록하세요. 예: `https://example.com/wiki/login/github/callback`
- RSS, sitemap, robots.txt, IndexNow의 절대 URL에는 base path가 자동으로 포함됩니다. 도메인 설정에는 스킴과 호스트까지만 입력하세요.

### 커스텀 스킨

기본 제공 스킨(Ringo, main_css)은 하위 경로를 지원합니다. 커스텀 스킨에서는 다음을 사용할 수 있습니다.

- `{{ base_path }}`: 템플릿 변수 (예: `/wiki`)
- `{{ "/w/Document"|url_for }}`: 루트 기준 경로에 base path를 붙이는 Pongo2 filter
- `window.OpenNAMUBasePath`, `window.opennamu_url("/api/...")`: base path가 설정된 경우 HTML `<head>`에 자동 주입되는 JS 전역/헬퍼
- 정적 HTML의 `href`, `src`, `action`, `formaction`, `srcset`, `<object data>` 등 루트 기준 속성은 `Get_template`에서 자동으로 prefix됩니다.

주의할 점:
- 커스텀 CSS 파일의 `url(/...)`, 인라인 `<style>` 또는 `style` 속성의 `url(/...)`는 자동 변환되지 않으므로 `../` 같은 상대 경로를 사용하세요.
- 커스텀 JavaScript의 `fetch("/...")`, `location.href="/..."`, `location.pathname` 비교 등은 자동 변환되지 않으므로 `window.opennamu_url()` 또는 `window.OpenNAMUBasePath`를 사용하세요.
- 외부 URL, `//host`, `#anchor`, 이미 base path가 붙은 URL은 변환하지 않습니다.

## 기여

오픈나무에는 확인되지 않은 버그가 존재할 수 있습니다. 이를 보고해주시면 오픈나무의 발전을 도울 수 있습니다. [여기](https://github.com/openNAMU/openNAMU/issues/new)를 눌러 버그를 보고해주세요.

오픈나무는 오픈소스 프로젝트입니다. 원한다면 직접 코드를 수정하고 [Pull Request](https://github.com/openNAMU/openNAMU/compare)를 보낼 수 있습니다.

## 라이선스

오픈나무 프로젝트는 [BSD 3-Clause License](./LICENSE)를 따릅니다. 자세한 내용은 문서를 참고하세요.

### 포함된 외부 프로젝트

- [Quotes icon - Dave Gandy](http://www.flaticon.com/free-icon/quote-left_25672)
- [highlight.js](https://highlightjs.org/)
- [KaTeX](https://katex.org/)
- [Feather](https://feathericons.com/)
- [go.mod](./go.mod)

### 도움을 주신 분들

- [Team Croatia](https://github.com/TeamCroatia)
- Basix
- Efrit
- 기타 여러 사람들

## 지원 문법

- 나무마크 (NamuMark)
- 마크다운 (Markdown)
- MacroMark
- Raw

## 기타

- 첫 가입자에게 소유자 권한이 부여됩니다.
- 기본 포트는 `3000`입니다.
- [기여자 목록](https://github.com/openNAMU/openNAMU/graphs/contributors)
- [예전 히스토리 1](https://github.com/openNAMU/openNAMU-Backup)
