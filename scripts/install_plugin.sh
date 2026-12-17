#!/bin/sh

set -e

# Helm 4 loads a plugin that declares downloaders as a getter only, so the
# acr:// downloader is installed as a plugin of its own next to this one.
getter_plugin=acr-getter

plugin_dir="${HELM_PLUGIN_DIR:?}"
getter_dir="$(dirname "$plugin_dir")/$getter_plugin"

plugin_version() {
    sed -n 's/^version: *//p' "$plugin_dir/plugin.yaml" | tr -d '"'
}

install_binary() {
    version="$(plugin_version)"
    echo "Downloading and installing helm-acr v${version} ..."

    url=""
    if [ "$(uname)" = "Darwin" ]; then
        url="https://github.com/AliyunContainerService/helm-acr/releases/download/v${version}/helm-acr_${version}_darwin_amd64.tar.gz"
    elif [ "$(uname)" = "Linux" ] ; then
        url="https://github.com/AliyunContainerService/helm-acr/releases/download/v${version}/helm-acr_${version}_linux_amd64.tar.gz"
    else
        url="https://github.com/AliyunContainerService/helm-acr/releases/download/v${version}/helm-acr_${version}_windows_amd64.tar.gz"
    fi

    echo "$url"

    release_dir="$plugin_dir/releases/v${version}"
    archive="$plugin_dir/releases/v${version}.tar.gz"
    mkdir -p "$plugin_dir/bin"
    mkdir -p "$release_dir"

    # Download with curl if possible.
    if [ -x "$(which curl 2>/dev/null)" ]; then
        curl -sSL "${url}" -o "$archive"
    else
        wget -q "${url}" -O "$archive"
    fi
    tar xzf "$archive" -C "$release_dir"
    mv "$release_dir/bin/helm-cm-push" "$plugin_dir/bin/helm-cm-push" || \
        mv "$release_dir/bin/helm-cm-push.exe" "$plugin_dir/bin/helm-cm-push"
}

install_getter_plugin() {
    mkdir -p "$getter_dir"
    cat > "$getter_dir/plugin.yaml" <<EOF
name: "$getter_plugin"
version: "$(plugin_version)"
usage: "acr:// protocol support, installed by the cm-push plugin"
description: "Downloads charts from Alibaba Container Registry over the acr:// protocol"
downloaders:
  - command: "../$(basename "$plugin_dir")/bin/helm-cm-push"
    protocols:
      - "acr"
EOF
}

if [ -n "${HELM_PUSH_PLUGIN_NO_INSTALL_HOOK}" ]; then
    echo "Development mode: not downloading versioned release."
else
    install_binary
fi

install_getter_plugin
