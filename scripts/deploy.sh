#!/bin/sh
# Deploy enmasse-be on the VPS. Usage: scripts/deploy.sh stg|prod|caddy
set -eu

target="${1:-}"
src="$(CDPATH= cd -- "$(dirname "$0")/.." && pwd)"
opt_root="${ENMASSE_ROOT:-/opt/enmasse}"
root="$opt_root/src/enmasse-be"

need_file() {
	if [ ! -f "$1" ]; then
		echo "error: missing $1" >&2
		exit 1
	fi
}

need_pem() {
	need_file "$1"
	# Distroless runs as UID 65532.
	if [ ! -r "$1" ]; then
		echo "error: wrap key $1 is not readable" >&2
		exit 1
	fi
}

sync_src() {
	mkdir -p "$root"
	# Keep a stable tree so Caddy can bind-mount the Caddyfile after the job ends.
	tar -C "$src" \
		--exclude .git \
		--exclude .env \
		--exclude secrets \
		-cf - . | tar -C "$root" -xf -
}

docker network inspect enmasse >/dev/null 2>&1 || docker network create enmasse

reload_caddy() {
	need_file "$opt_root/caddy.env"
	set -a
	# shellcheck disable=SC1091
	. "$opt_root/caddy.env"
	set +a
	docker compose -p enmasse-caddy -f "$root/docker-compose.caddy.yml" up -d
	docker compose -p enmasse-caddy -f "$root/docker-compose.caddy.yml" exec -T caddy \
		caddy reload --config /etc/caddy/Caddyfile
}

wait_health() {
	url="$1"
	i=0
	while [ "$i" -lt 30 ]; do
		if curl -fsS "$url" >/dev/null; then
			return 0
		fi
		i=$((i + 1))
		sleep 2
	done
	echo "error: health check failed: $url" >&2
	return 1
}

sync_src

case "$target" in
caddy)
	reload_caddy
	;;
stg)
	need_file "$opt_root/stg/enmasse-be.env"
	need_pem "$opt_root/stg/password-wrap.pem"
	need_file "$opt_root/stg/postgres.env"
	set -a
	# shellcheck disable=SC1091
	. "$opt_root/stg/postgres.env"
	set +a
	export ENMASSE_ENV_FILE="$opt_root/stg/enmasse-be.env"
	export PASSWORD_WRAP_PEM="$opt_root/stg/password-wrap.pem"
	docker compose -p enmasse-stg -f "$root/docker-compose.stg.yml" up -d --build --force-recreate
	wait_health "http://127.0.0.1:8082/health"
	reload_caddy
	;;
prod)
	need_file "$opt_root/prod/enmasse-be.env"
	need_pem "$opt_root/prod/password-wrap.pem"
	export ENMASSE_ENV_FILE="$opt_root/prod/enmasse-be.env"
	export PASSWORD_WRAP_PEM="$opt_root/prod/password-wrap.pem"
	docker compose -p enmasse-prod -f "$root/docker-compose.prod.yml" up -d --build --force-recreate
	wait_health "http://127.0.0.1:8081/health"
	reload_caddy
	;;
*)
	echo "usage: $0 stg|prod|caddy" >&2
	exit 1
	;;
esac
