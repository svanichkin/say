#!/usr/bin/env bash
# Launch an isolated terminal Say on Docker Desktop. No host home or agent mounted.
set -euo pipefail
cd "$(dirname "$0")/.."
port=${SAY_SSH_PORT:-2222}
case "$port" in ''|*[!0-9]*) exit 2;; esac
name="say-ssh-$port"
d="$PWD/bin/ssh-$port"
if [[ ${1:-} == connect ]]; then
    exec ssh -t -o IdentitiesOnly=yes -o StrictHostKeyChecking=yes -o "UserKnownHostsFile=$d/known_hosts" -i "$d/key" -p "$port" say@127.0.0.1
fi
if [[ ${1:-} == stop ]]; then docker stop "$name"; exit; fi
if docker container inspect "$name" >/dev/null 2>&1; then echo "Already started. Stop with $0 stop"; exit 1; fi
docker image inspect say-linux:e533fb8c >/dev/null 2>&1 || docker build -t say-linux:e533fb8c packaging/linux
docker build -t say-terminal-ssh:local packaging/ssh
mkdir -p "$d"
chmod 700 "$d"
if [[ ! -e "$d/key" ]]; then ssh-keygen -q -t ed25519 -N '' -f "$d/key"; fi
mkdir -p "$d/build"
docker run --rm --network none -w /src/say -v "$PWD:/src/say:ro" \
    -v "$PWD/../saycore:/src/saycore:ro" -v "$PWD/../sayproto:/src/sayproto:ro" \
    -v "$(go env GOMODCACHE):/root/go/pkg/mod:ro" -v say-linux-cache:/root/.cache \
    -v "$d/build:/out" say-terminal-ssh:local go build -tags nobignum -trimpath -o /out/say ./cmd/say
docker run -d --rm --init --name "$name" -p "127.0.0.1:$port:22" \
    --mount "type=bind,source=$d/key.pub,target=/etc/ssh/say.pub,readonly" \
    --mount "type=bind,source=$d/build/say,target=/usr/local/bin/say,readonly" say-terminal-ssh:local
for i in {1..30}; do
    if docker exec "$name" test -s /etc/ssh/ssh_host_ed25519_key.pub; then break; fi
    sleep 0.3
done
docker exec "$name" cat /etc/ssh/ssh_host_ed25519_key.pub | sed "s/^/[127.0.0.1]:$port /" > "$d/known_hosts"
printf 'ssh -t -o IdentitiesOnly=yes -o UserKnownHostsFile=%q -i %q -p %s say@127.0.0.1\n' "$d/known_hosts" "$d/key" "$port"
