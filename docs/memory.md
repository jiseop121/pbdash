# 프로젝트 작업 안내

[pbdash](specs/overview.md)는 여러 PocketBase 서버를 로컬 별칭으로 관리하는 읽기 전용 CLI다.
서버에 대한 인증과 조회 외의 작업은 제품 범위에 포함되지 않는다.

- [사용법](specs/cli-core-implementation-spec.md)과 [자동화](specs/automation.md)에서 공개 동작을 확인한다.
- [설정](specs/configuration.md)과 [내부 설계](specs/architecture.md)에서 파일, 세션, 오류 처리 경계를 확인한다.
- [개발 가이드](development/development-guide.md)와 [의존성](development/dependencies/README.md)에서 검증 절차를 확인한다.
- [릴리스 절차](development/release-guide.md)와 [릴리스 노트 양식](development/release-note-template.md)을 사용한다.

작업 브랜치에서 변경하고 PR을 통해 반영한다. 버전은 `v0.x.y` 범위에서 관리한다.
앱의 개발 버전 `dev`는 빌드할 때 GoReleaser가 실제 버전으로 바꾼다.
과거 작업 기록인 `docs/tasks`의 파일명과 경로는 작성 당시 기준이다.
