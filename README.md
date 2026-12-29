# PocketBase Dash

`pbdash`는 여러 PocketBase 인스턴스를 별칭 기반으로 관리하고, 컬렉션/레코드를 읽기 전용으로 조회하는 로컬 CLI 도구입니다.

## 설치

### Homebrew (공식)

```bash
brew tap jiseop121/pbdash https://github.com/jiseop121/homebrew-pbdash
brew install jiseop121/pbdash/pbdash
```

### 소스에서 설치 (보조)

사전 조건: Go 1.25+

```bash
go build -o pbdash ./cmd/pbdash
./pbdash -c "version"
```

또는 `go install`을 사용할 수 있습니다.

```bash
go install ./cmd/pbdash
pbdash -c "version"
```

## 빠른 시작

### 한 번 설정하고 조회하기

다음 예시는 이 브랜치에서 빌드한 바이너리를 사용합니다. `setup`이 비밀번호를 숨겨서 입력받고
로컬에 기본 대상을 저장합니다. 실제 인증은 처음 조회할 때 이루어집니다.

```bash
pbdash setup --db local --url http://127.0.0.1:8090 --email root@example.com --default
pbdash api collections
pbdash api records --collection posts --fields id,title --page 1 --per-page 20
```

URL에 포트를 지정할 때는 1~65535 범위를 사용하세요. 프록시를 쓰면 리디렉션 없이 접근할 수 있는 API 기본 주소를 지정하세요.
기본 계정 별칭은 `root`입니다. 같은 설정을 반복해도 파일을 다시 쓰지 않습니다.
`db update`와 `superuser update`도 저장할 내용이 같으면 JSON에 `changed: false`를 반환하고 기존 세션을 유지합니다.
별칭이 기존 설정과 충돌하면 종료 코드 2를 반환합니다. 변경할 값만 지정해 수정하세요.

```bash
pbdash db update --alias local --new-alias dev
pbdash superuser update --db dev --alias root --new-alias ops
pbdash context save --db dev --superuser ops
```

계정이 연결된 DB를 다른 서버로 바꿀 때는 `--reuse-credentials`가 필요합니다.
새 서버에 기존 비밀번호를 보내도 되는지 확인하세요. 새 계정을 쓸 서버에는 별도 DB 별칭을 등록하세요.

### 자동화와 AI 에이전트

`pbdash --json help`에서 명령별 옵션과 실행 조건을 확인할 수 있습니다.
자동화에서는 기본값이 `null`인 옵션을 생략하세요. `--format`을 생략하면 JSON을 반환합니다.
파일로 내보낼 때만 `csv` 또는 `markdown`과 `--out`을 지정하세요.
[옵션 조건 해석 방법](docs/reference/specs/cli-core.md#자동화-도움말-읽기)에서 `requiredWhen`과 `conflicts` 규칙을 확인할 수 있습니다.
아래 예시에서 `PB_PASSWORD_FILE`은 호출자가 준비한 비밀번호 파일 경로입니다.
`--password-stdin`은 첫 줄의 앞뒤 공백을 보존합니다.

```bash
pbdash --json setup --db ci --url https://pb.example.com --email bot@example.com \
  --password-stdin < "$PB_PASSWORD_FILE" > /dev/null &&
pbdash --json api records --db ci --superuser root --collection posts \
  --filter "status = 'open'" --sort=-created --fields id,title
```

성공하면 stdout에 JSON 객체 하나를, 실패하면 stderr에 오류 객체 하나를 씁니다.
종료 코드는 성공 0, 로컬 파일·키 오류 1, 잘못된 인자·대상 2, 인증·통신·서버 오류 3입니다.

여러 페이지를 읽을 때는 명령을 UTF-8 파일에 넣고 `--jsonl`로 실행하세요.
한 프로세스에서 인증을 재사용하며, 각 줄의 조회는 서버에 새로 요청합니다.

```bash
cat > pages.txt <<'COMMANDS'
context use --db ci --superuser root
api records --collection posts --fields id,title --page 1 --per-page 20
api records --collection posts --fields id,title --page 2 --per-page 20
COMMANDS
pbdash --jsonl pages.txt
```

각 명령 결과에는 원본 줄 번호 `line`이 있습니다. 첫 오류도 stdout에 기록하고 즉시 중단합니다.
파일 자체를 읽거나 출력하지 못하면 stderr에 오류를 씁니다. 비밀번호 입력과 TUI는 일괄 실행에서 사용할 수 없습니다.
조회 결과에 민감한 필드가 있을 수 있으므로 `--fields`로 필요한 최상위 키만 선택하세요.

### TUI와 기존 명령

기본 실행은 전면 TUI다.
탐색 흐름은 `DB 목록 -> (필요 시 superuser 선택) -> collections -> records table -> record detail` 순서다.
기본 탐색은 `j/k` 또는 화살표키로 이동한다.
`q`는 종료, `Esc`/`Backspace`는 이전 화면으로 돌아간다.
records 화면에서는 `Enter`로 별도 `record detail` 화면으로 들어간다.
`record detail` 화면에서는 `y`로 현재 레코드 JSON을 clipboard에 복사할 수 있다.
컬럼 선택 모달(`c`)에서는 `Space`로 컬럼을 토글하고 `Enter`로 적용, `Esc`로 취소한다.
필터 모달(`/`)에서는 `Enter`로 적용하고 `Esc`로 취소한다.

```bash
pbdash
```

기존 REPL이 필요하면 `-repl`로 연다.

```bash
pbdash -repl
pbdash> context use --db local --superuser root
pbdash> context save
pbdash> api records --collection posts
```

기존 `-c`, `-repl`, `pbdash <script-file>`, `help`, `version` 호출도 유지됩니다.
일반 스크립트와 REPL은 오류가 나도 계속 실행하고 마지막 오류의 종료 코드를 반환합니다.
예약된 웹 UI 옵션 `-ui`는 종료 코드 2를 반환합니다.

## 출력과 내보내기

직접 실행한 `api records`는 터미널에서도 기본적으로 표를 출력합니다.
기존 `-c`·REPL·일반 스크립트의 `--view auto`는 TTY에서 표를 선택하면 TUI를 엽니다.
`--view table`로 표를 고정하거나 TTY에서 `--view tui`로 화면을 열 수 있습니다.

```bash
pbdash api records --collection posts --fields id,title --format csv --out posts.csv
pbdash --json api records --collection posts --format markdown --out posts.md
```

CSV·Markdown은 `--out`이 필요합니다. 파일을 완성한 뒤 교체하며 JSON에는 경로·형식·행 수를 반환합니다.
`--json`과 `--format table` 또는 `--view tui`는 함께 사용할 수 없습니다.

## 설정 보호와 복구

설정 위치는 `PBDASH_HOME` 또는 `~/.pbdash`입니다. 목록과 자동완성은 키 없이 사용할 수 있습니다.
인증과 계정 파일 변경에는 올바른 키가 필요합니다. `PBDASH_SUPERUSER_KEY_B64`가 설정돼 있으면 파일 키보다 우선합니다.
중복 옵션, 불필요한 인자와 빈 필수값은 종료 코드 2로 거절합니다.

홈별 잠금을 사용하므로 구버전과 같은 홈에서 동시에 실행하지 마세요.
`config.pending`이 남으면 모든 프로세스를 종료하고 해당 홈을 보존하세요.
DB·계정 파일이 비어 있거나 DB 없이 해당 별칭의 계정만 남은 경우에도 `config_recovery_required`로 중단합니다.
기존 계정이 다른 서버로 전송되지 않도록 해당 별칭으로 재등록하거나 이름을 변경할 수 없습니다.
같은 시점에 백업한 DB·계정·기본값과 키를 별도 홈에 복원하고 인증을 확인한 뒤 전환하세요.
백업이 없으면 빈 홈에 다시 등록하세요. 표시 파일만 지워서 계속 사용하면 설정이 서로 맞지 않을 수 있습니다.

## 개발 및 검증

- [CLI 명령과 출력 계약](docs/reference/specs/cli-core.md)
- [개발 환경과 실서버 테스트](docs/reference/development/setup.md)
- [인증과 SDK 사용 방식](docs/reference/dependencies/pocketbase-client.md)
- [릴리스 절차](docs/reference/development/release.md)

버그와 제안은 GitHub Issues로, 보안 문제는 비공개 채널로 알려주세요.
