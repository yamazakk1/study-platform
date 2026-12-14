#!/bin/bash
set -euo pipefail

stand=$1
case "$stand" in
  stage) export DOCKER_CONTEXT=lab5-stage ;;
  prod) export DOCKER_CONTEXT=default ;;
  *) exit 2 ;;
esac
cd "$HOME/study-platform-$stand"

compose() {
  docker compose --ansi never "$@"
}

schema() {
  compose exec -T db pg_dump -U study -d study_platform --schema-only --no-owner --no-privileges |
    sed '/^\\restrict /d; /^\\unrestrict /d; /^-- Dumped from database version /d; /^-- Dumped by pg_dump version /d'
}

read -r action tag enabled extra <<< "${SSH_ORIGINAL_COMMAND:-}"
if [[ "$action" == schema && -z "$tag" ]]; then
  schema
  exit
fi
if [[ ! "$tag" =~ ^(build|prod)-[1-9][0-9]*$ || ! "$enabled" =~ ^(true|false)$ || -n "$extra" ]]; then
  echo 'Expected schema or load/migrate/backup/deploy <image-tag> true|false' >&2
  exit 2
fi
if [[ "$stand" == stage && "$action" == deploy ]]; then
  exec ./deploy.sh
fi
if [[ "$enabled" == false ]]; then
  exit 0
fi

exec 9>.deploy.lock
flock -x 9
umask 077
work=$(mktemp -d .release.XXXXXX)
trap 'rm -rf -- "$work"' EXIT

case "$action" in
  load)
    docker image load
    docker image inspect "yamazakki/students-app:$tag" --format '{{.Id}}'
    exit
    ;;
  backup)
    [[ "$stand" == prod ]]
    mkdir -p backups
    compose exec -T db pg_dump -U study -d study_platform --format=custom > "$work/database.dump"
    compose exec -T db pg_restore --list < "$work/database.dump"
    mv "$work/database.dump" "backups/$tag.dump"
    ls -lh "backups/$tag.dump"
    exit
    ;;
  migrate|deploy) ;;
  *) exit 2 ;;
esac

candidate="$work/compose.yaml"
sed -E "s#(image: yamazakki/students-app:)(build|prod)-[0-9]+#\1$tag#" compose.yaml > "$candidate"
grep -Fq "image: yamazakki/students-app:$tag" "$candidate"
project_root=$PWD
if [[ "$action" == deploy ]]; then
  compose --project-directory "$project_root" -f "$candidate" up -d --wait --wait-timeout 60
  mv "$candidate" compose.yaml
  compose ps
  exit
fi

if [[ "$stand" == prod ]]; then
  [[ -s "backups/$tag.dump" ]] || { echo "Missing backup for $tag" >&2; exit 1; }
fi

sed '/^\\restrict /d; /^\\unrestrict /d; /^-- Dumped from database version /d; /^-- Dumped by pg_dump version /d' > "$work/source.sql"
grep -q '^CREATE TABLE public.subjects (' "$work/source.sql"
schema > "$work/current.sql"
echo "Schema difference before Goose ($stand)"
diff -u --label "$stand" --label source "$work/current.sql" "$work/source.sql" || [[ $? == 1 ]]

for attempt in 1 2 3; do
  if compose --project-directory "$project_root" -f "$candidate" pull --policy missing app; then break; fi
  [[ "$attempt" != 3 ]] || exit 1
  sleep 2
done
compose --project-directory "$project_root" -f "$candidate" run --rm --no-deps \
  --volume "$HOME/study-platform-tools/goose:/usr/local/bin/goose:ro" \
  app sh -c 'goose -dir /app/migrations postgres "$DATABASE_URL" up'

schema > "$work/current.sql"
diff -u "$work/source.sql" "$work/current.sql"
echo "Schemas match after Goose ($stand)"
