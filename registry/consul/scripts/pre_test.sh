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

if [[ ! -x consul ]] || ! ./consul version >/dev/null 2>&1; then
	VERSION="$(get_latest_gh_release hashicorp/consul)"
	VERSION="${VERSION#v}"
	VERSION="${VERSION:-1.20.5}"

	echo "Downloading consul ${VERSION}"
	rm -f consul consul.zip

	echo "https://releases.hashicorp.com/consul/${VERSION}/consul_${VERSION}_${GOOS}_${GOARCH}.zip"
	curl -sfL "https://releases.hashicorp.com/consul/${VERSION}/consul_${VERSION}_${GOOS}_${GOARCH}.zip" -o consul.zip
	unzip -o consul.zip 1>/dev/null
	chmod +x consul
	rm -f consul.zip
fi

if [[ ! -x consul ]] || ! ./consul version >/dev/null 2>&1; then
	exit 1
fi

popd

exit 0
