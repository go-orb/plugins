#!/usr/bin/env bash
set -e; set -o pipefail

SCRIPT_DIR=$( cd -- "$( dirname -- "${BASH_SOURCE[0]}" )" &> /dev/null && pwd )

# https://gist.github.com/lukechilds/a83e1d7127b78fef38c2914c4ececc3c
function get_latest_gh_release() {
  local auth_args=()
  if [[ -n "${GITHUB_TOKEN:-}" ]]; then
    auth_args=(-H "Authorization: Bearer ${GITHUB_TOKEN}")
  fi

  curl --silent "${auth_args[@]}" "https://api.github.com/repos/$1/releases/latest" |
    grep '"tag_name":' |
    sed -E 's/.*"([^"]+)".*/\1/' || true
}

GOOS=$(go env GOOS)
GOARCH=$(go env GOARCH)

WORKDIR="$(realpath "${SCRIPT_DIR}/..")/test/bin/${GOOS}_${GOARCH}"

mkdir -p "${WORKDIR}"
pushd "${WORKDIR}"

if [[ ! -x nats-server ]] || ! ./nats-server -v >/dev/null 2>&1; then
    VERSION=$(get_latest_gh_release nats-io/nats-server)
    VERSION="${VERSION:-v2.11.1}"
    ZIPFILE="nats-server-${VERSION}-${GOOS}-${GOARCH}"

    echo "Downloading NATS ${VERSION}: https://github.com/nats-io/nats-server/releases/download/${VERSION}/${ZIPFILE}.tar.gz"
    rm -f nats-server nats.tar.gz

    curl -sfL "https://github.com/nats-io/nats-server/releases/download/${VERSION}/${ZIPFILE}.tar.gz" -o nats.tar.gz
    tar -xzf nats.tar.gz

    mv "${ZIPFILE}/nats-server" .
    chmod +x nats-server

    rm -rf "./${ZIPFILE}"
    rm -f nats.tar.gz
fi

popd

exit 0