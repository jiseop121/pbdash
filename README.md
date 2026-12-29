# pbdash

여러 PocketBase 서버를 별칭으로 등록하고 터미널에서 컬렉션과 레코드를 조회하는 도구입니다.
사람은 표와 TUI로 탐색하고, 스크립트와 AI 에이전트는 같은 명령의 JSON 결과를 사용합니다.
서버에는 인증과 조회 요청만 보냅니다. 설정 변경과 파일 내보내기는 로컬에서 처리합니다.

## 설치

배포된 버전은 Homebrew로 설치합니다.

```sh
brew tap jiseop121/pbdash https://github.com/jiseop121/homebrew-pbdash
brew install jiseop121/pbdash/pbdash
pbdash version
```

아래 예시는 이 브랜치 기준입니다. 설치한 버전의 `pbdash help`에 `setup`이 없으면
저장소 루트에서 Go 1.25.4 이상으로 빌드하세요. 로컬 빌드는 버전을 `dev`로 표시합니다.

```sh
go build -o pbdash ./cmd/pbdash
./pbdash help
```

로컬 빌드를 사용할 때는 아래 명령의 `pbdash`를 `./pbdash`로 바꾸세요.

## 첫 조회

실행 중인 서버의 기본 주소와 관리자 이메일을 입력하세요. `setup`은 비밀번호를 화면에
표시하지 않고 입력받습니다. 계정 별칭은 기본적으로 `root`입니다.

```sh
pbdash setup --db local --url http://127.0.0.1:8090 --email root@example.com --default
pbdash api collections
```

첫 명령은 로컬 설정만 저장합니다. 두 번째 명령에서 인증하고 컬렉션 목록을 가져옵니다.
`--default`로 저장한 대상은 다음 실행에도 사용합니다. 같은 설정을 다시 등록해도 파일을 다시 쓰지 않습니다.

다음 예시의 `posts`와 `title`을 실제 컬렉션과 필드 이름으로 바꾸세요.

```sh
pbdash api records --collection posts --fields id,title --per-page 20
pbdash --json api records --collection posts --fields id,title --page 2 --per-page 20
```

여러 서버를 사용하면 `--db`와 `--superuser`로 이번 조회의 대상을 명시할 수 있습니다.
자동화에서는 `pbdash --json help`로 명령과 옵션을 확인하세요. 결과를 로그에 남길 때는
`--fields`로 필요한 필드만 선택하세요.

## 사용 목적별 문서

| 하고 싶은 일 | 문서 |
| --- | --- |
| 어떤 작업을 맡길 수 있는지 확인 | [도구의 목적과 범위](docs/specs/overview.md) |
| 서버와 계정 등록, 기본 대상 변경, 설정 복구 | [설정과 자격증명](docs/specs/configuration.md) |
| 조회, 필터, 정렬, CSV·Markdown 저장, TUI 사용 | [CLI 사용법](docs/specs/cli-core-implementation-spec.md) |
| CI와 에이전트에서 결과 파싱, 일괄 실행, 오류 처리 | [JSON과 JSONL](docs/specs/automation.md) |
| 요청 흐름, 잠금, 중복 제거와 성능 확인 | [내부 설계](docs/specs/architecture.md) |
| 신·구 PocketBase 인증 방식과 응답 차이 확인 | [PocketBase 호환성](docs/development/dependencies/pocketbase-client.md) |
| 빌드, 테스트, 실제 서버 검증과 롤백 | [개발 가이드](docs/development/development-guide.md) |
| 의존성 변경 또는 배포 | [의존성](docs/development/dependencies/README.md) · [릴리스](docs/development/release-guide.md) |

버그와 제안은 [GitHub Issues](https://github.com/jiseop121/pbdash/issues)에서 받습니다.
공개 이슈에는 토큰, 비밀번호, 설정 파일, 실제 레코드를 올리지 마세요.
