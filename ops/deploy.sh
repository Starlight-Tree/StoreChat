#!/usr/bin/env bash
# 本番への配備。GitHub Actions（.github/workflows/deploy.yml）が、承認のあとに実行する（docs/adr/0016-deploy-from-ci.md）。
# 順: 作ってあるイメージを送る → DB の表を直す Job を新しくして動かす → 画面・API・ジョブを入れ替える → 開けることを確かめる。
# イメージは作らない。承認の前に作った storechat-api・storechat-web・storechat-forecast（タグはコミット）を、読み込んでおくこと（docs/adr/0023-build-images-before-approval.md）。
# 要る環境変数: PROJECT_ID、REGION、TF_VAR_alloydb_instance_uri
set -euo pipefail
cd "$(dirname "$0")/.."
: "${PROJECT_ID:?PROJECT_ID が空}" "${REGION:?REGION が空}" "${TF_VAR_alloydb_instance_uri:?TF_VAR_alloydb_instance_uri が空}"

tag="$(git rev-parse --short=7 HEAD)"
export TF_VAR_project_id="$PROJECT_ID" TF_VAR_region="$REGION" TF_VAR_image_tag="$tag"
registry="$REGION-docker.pkg.dev/$PROJECT_ID/storechat"
tf() { terraform -chdir=ops/terraform-app "$@"; }

# このリポジトリは公開で、ログは誰でも読める。plan の中身は出さず、何を変えるかの一覧とエラーだけを出す
readable='if .type == "diagnostic" then "\(.diagnostic.severity): \(.diagnostic.summary)\n\(.diagnostic.detail)" else ."@message" end'

# apply <見出し> [plan に足す引数...]
apply() {
  echo "== $1"
  shift
  tf plan -input=false -json -out=tfplan "$@" | jq -r "select(.type == \"diagnostic\") | $readable"
  tf show -json tfplan >plan.json
  jq -r '.resource_changes[]? | select(.change.actions != ["no-op"]) | "\(.change.actions | join(",")) \(.address)"' plan.json
  if jq -e 'any(.resource_changes[]?; .change.actions | index("delete"))' plan.json >/dev/null; then
    echo "削除か作り直しがあるので、止める" >&2
    exit 1
  fi
  tf apply -input=false -json tfplan | jq -r "$readable"
}

echo "== 作ってあるイメージを送る（$tag）"
gcloud auth configure-docker "$REGION-docker.pkg.dev" --quiet
for name in api web forecast; do
  docker tag "storechat-$name:$tag" "$registry/$name:$tag"
  docker push --quiet "$registry/$name:$tag"
done

tf init -input=false -lockfile=readonly -backend-config="bucket=$PROJECT_ID-storechat-app-tfstate" >/dev/null

# 先に DB を直す。新しい画面と API が、まだ無い表を読まないように
apply "DB の表を直す Job を新しくする" -target=google_cloud_run_v2_job.migrate
echo "== DB の表を直す"
gcloud run jobs execute storechat-migrate --region="$REGION" --project="$PROJECT_ID" --wait
apply "画面・API・ジョブを入れ替える"

echo "== 開けることを確かめる"
api="$(tf output -raw api_url)"
web="$(tf output -raw web_url)"
curl -fsS --retry 5 --retry-all-errors -o /dev/null "$api/health"
curl -fsS --retry 5 --retry-all-errors -o /dev/null "$web/login"
echo "配備しました（$tag）"
