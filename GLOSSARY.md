# toolchain-cicd

CI/CD tooling for the codeready-toolchain organization, centered on automating the adoption of new Go releases across its repositories.

## Language

**Go release**:
A stable, officially published version of the Go distribution, identified by a major.minor.patch number (e.g. 1.27.6).
_Avoid_: Go SDK, Go version

**Go minor line**:
The set of Go releases sharing the same major and minor numbers (e.g. all 1.27.x releases).
_Avoid_: minor version, Go series

**Builder image**:
The official `golang` container base image referenced by Containerfiles and Dockerfiles to compile artifacts — by its Docker Hub short name (`golang`, `docker.io/golang`) or under the `library/golang` path of a registry mirroring it (e.g. `mirror.gcr.io/library/golang`).
_Avoid_: golang image, Go image

**go-update-action**:
The reusable GitHub Action in this repository that automates the adoption of new Go releases in caller repositories by opening pull requests.
_Avoid_: go-updater-action
