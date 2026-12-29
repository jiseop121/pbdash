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

실행 커버리지: `version`, `help`, `db add/list/remove`, `superuser add/list/remove`, `api collections/collection/records/record`, `--format csv|markdown --out`, script 모드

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

## PR 검증

GitHub Actions의 `verify`가 PR에서 Go 포맷, `go vet ./...`, `go build ./...`, 레이스 검사와
`scripts/test_compat.sh -v`를 실행한다. 실서버 검증에는 위의 PocketBase E2E 절차를 사용한다.
