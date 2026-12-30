# 개발과 검증

Go 버전은 [go.mod](../../go.mod)를 따른다. 현재 최소 버전은 1.27.5다.
저장소 루트에서 실행한다. 로컬 빌드와 배포 버전의 차이는 [릴리스 가이드](release-guide.md)에 정리했다.

```sh
go build -o pbdash ./cmd/pbdash
./pbdash --json help
```

## 로컬 테스트

```bash
gofmt -l cmd internal e2e
go vet ./...
go test ./...
go test -race ./...
```

## 로컬 E2E (실제 PocketBase)

임시 디렉터리와 포트에서 PocketBase를 실행한다. 테스트 준비 코드만 관리자와 일반 컬렉션 `posts` 및 고정 레코드를 만든다.
pbdash가 보내는 요청은 인증 POST와 조회 GET으로 한정한다. 0.22.27은 `admin` 명령을 사용한다.

다음 명령으로 신·구 인증 경계, 이전 기본 버전과 현재 기본 버전(0.40.6)을 각각 검증한다.

```bash
for v in 0.22.27 0.23.0 0.36.6 0.40.6; do
  make e2e POCKETBASE_VERSION="$v" || exit 1
done
```

기존 명령과 스크립트, `setup` 재실행, 네 가지 조회, 정렬·필터·페이지·필드 제한, 빈 목록, CSV·Markdown, JSONL 오류 중단, 인증 실패를 검증한다.

바이너리를 선택할 때 다음 규칙을 적용한다.
- `make e2e` 기본값으로 PocketBase CLI 없으면 `.tmp/tools/pocketbase/<version>/pocketbase`에 자동 다운로드
- 자동 다운로드 zip은 PocketBase release `checksums.txt`와 SHA-256 대조 후 사용
- 다른 바이너리를 쓰려면 `POCKETBASE_BIN` 환경변수로 지정

```bash
make e2e
POCKETBASE_BIN=/absolute/path/to/pocketbase make e2e
make pocketbase-bin   # 바이너리만 먼저 받을 때
```

## 디버깅용 로컬 서버

이 명령은 로컬 테스트 데이터를 만든다. 기본 예시 비밀번호는 격리한 테스트에서만 사용한다.
기존 홈에 연결하지 않는다. 자동 E2E를 실행할 때는 생략한다.

```bash
make pocketbase-superuser PB_SUPERUSER_EMAIL=root@example.com PB_SUPERUSER_PASSWORD=pass123456
make pocketbase-serve PB_HTTP=127.0.0.1:8090
# 짧은 별칭
make pb-su PB_SUPERUSER_EMAIL=root@example.com PB_SUPERUSER_PASSWORD=pass123456
make pb-serve PB_HTTP=127.0.0.1:8090
```

## 기존 CLI와 출력 비교

저장소 루트에서 `scripts/test_compat.sh -v`를 실행한다. 기본 기준 커밋은 `503dcaf`이며
`PBDASH_BASE_REF`로 다른 로컬 Git 참조를 지정할 수 있다. 두 바이너리를 임시 경로에서 빌드한 뒤
동일한 로컬 테스트 서버와 초기화한 설정 홈으로 종료 코드, stdout, stderr와 CSV·Markdown 바이트를 비교한다.
기존 호출 45건을 비교한다. 도움말은 제목을 비교하고 단위 테스트에서 필수 문구를 검사한다.
삭제된 웹 UI 예약 옵션 호출 2건은 종료 코드 2, 빈 stdout과 알 수 없는 옵션 진단을 별도로 검사한다. 기준 커밋까지의 Git 이력이 필요하다.

`POCKETBASE_BIN=/absolute/path/to/pocketbase scripts/test_compat.sh -v`로 실서버 E2E와 롤백까지 검사한다.
신규 CLI로 등록한 홈에서 프로세스가 종료된 뒤 구버전으로 별칭과 계정을 읽고 실제 인증과 레코드 단건 조회를 수행한다.
이미 빌드한 기준 바이너리를 쓰려면 `PBDASH_BASELINE_BIN`과 `POCKETBASE_BIN`의 절대 경로를 지정하고
`go test -tags=e2e -count=1 -v ./e2e`를 실행한다. 일반 E2E에서 기준 바이너리를 생략하면 롤백 검사는 건너뛴다.

## 배포 파일로 실서버 검사

`scripts/test_compat.sh`는 소스의 개발 빌드를 한 번 만들어 재사용한다. 배포 전에 실제 압축 파일을
검증할 때는 아래처럼 현재 머신에서 실행 가능한 두 버전의 압축을 각각 풀어 절대 경로를 지정한다.
`PBDASH_TEST_BIN`은 검사할 후보, `PBDASH_BASELINE_BIN`은 설정 호환성을 확인할 이전 배포본이다.
검사 대상이 없으면 테스트가 소스를 빌드한다. 경로를 잘못 지정하면 실패한다.

```sh
PBDASH_TEST_BIN=/absolute/path/to/candidate/pbdash \
PBDASH_BASELINE_BIN=/absolute/path/to/previous/pbdash \
POCKETBASE_BIN=/absolute/path/to/pocketbase \
go test -count=1 -tags=e2e -v ./e2e
```

## PR 검증

GitHub Actions의 `verify`가 PR에서 Go 포맷, `go vet ./...`, `go build ./...`, 레이스 검사와
`scripts/test_compat.sh -v`를 실행한다. 실서버 검증에는 위의 PocketBase E2E 절차를 사용한다.

## 성능과 중복 호출 검사

```sh
go test -count=1 -run 'TestQueryRequestBudgets|TestCredentialCostIntegration' ./internal/pocketbase ./internal/config
go test -run '^$' -bench . -benchmem -count=5 ./internal/pocketbase ./internal/config ./internal/output
```

같은 머신과 Go 버전에서 변경 전후를 비교한다. [요청 수](../specs/architecture.md)는 테스트로 판정한다.
시간은 같은 입력의 중앙값으로 비교하고 바이트와 할당 횟수도 함께 본다.
인증 벤치마크는 전송 계층을 대체한다. 실제 서버의 네트워크 지연은 측정하지 않는다.
