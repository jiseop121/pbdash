# Development Setup

`pbdash` 개발/검증 시 필요한 실행 절차.

## 로컬 테스트

```bash
make test
# 또는
go test ./...
```

## 로컬 E2E (실제 PocketBase)

임시 디렉터리와 포트에서 PocketBase를 실행한다. 테스트 준비 코드만 관리자와 일반 컬렉션 `posts` 및 고정 레코드를 만든다.
pbdash가 보내는 요청은 인증 POST와 조회 GET으로 한정한다. 0.22.27은 `admin` 명령을 사용한다.

다음 명령으로 신·구 인증 경계와 기본 버전, 검증 시점의 안정판을 각각 실행한다.

```bash
for v in 0.22.27 0.23.0 0.36.6 0.40.6; do
  make e2e POCKETBASE_VERSION="$v" || break
done
```

기존 명령과 스크립트, `setup` 재실행, 네 가지 조회, 정렬·필터·페이지·필드 제한, 빈 목록, CSV·Markdown, JSONL 오류 중단, 인증 실패를 검증한다.

사전 조건:
- `make e2e` 기본값으로 PocketBase CLI 없으면 `.tmp/tools/pocketbase/<version>/pocketbase`에 자동 다운로드
- 자동 다운로드 zip은 PocketBase release `checksums.txt`와 SHA-256 대조 후 사용
- 다른 바이너리를 쓰려면 `POCKETBASE_BIN` 환경변수로 지정

```bash
make e2e
POCKETBASE_BIN=/absolute/path/to/pocketbase make e2e
make pocketbase-bin   # 바이너리만 먼저 받을 때
```

## 수동 PocketBase 실행 (디버깅)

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
도움말은 새 명령 추가를 허용하므로 제목만 비교한다. 기준 커밋까지의 Git 이력이 필요하다.

`POCKETBASE_BIN=/absolute/path/to/pocketbase scripts/test_compat.sh -v`로 실서버 E2E와 롤백까지 검사한다.
신규 CLI로 등록한 홈에서 프로세스가 종료된 뒤 구버전으로 별칭과 계정을 읽고 실제 인증과 레코드 단건 조회를 수행한다.
이미 빌드한 기준 바이너리를 쓰려면 `PBDASH_BASELINE_BIN`과 `POCKETBASE_BIN`의 절대 경로를 지정하고
`go test -tags=e2e -count=1 -v ./e2e`를 실행한다. 일반 E2E에서 기준 바이너리를 생략하면 롤백 검사는 건너뛴다.

## PR 검증

GitHub Actions의 `verify`가 PR에서 Go 포맷, `go vet ./...`, `go build ./...`, 레이스 검사와
`scripts/test_compat.sh -v`를 실행한다. 실서버 검증에는 위의 PocketBase E2E 절차를 사용한다.
