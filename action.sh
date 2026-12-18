#!/usr/bin/env bash
set -euo pipefail

# The manifest travels with the Action, including when pinned to a commit.
version=$(jq -er '.["."]' "$GITHUB_ACTION_PATH/.release-please-manifest.json")
[[ $version =~ ^[0-9]+\.[0-9]+\.[0-9]+$ ]]
args=(run --rm --user "$(id -u):$(id -g)" -e HOME=/tmp
      -v "$GITHUB_WORKSPACE:$GITHUB_WORKSPACE" -w "$GITHUB_WORKSPACE"
      -v "$GITHUB_EVENT_PATH:$GITHUB_EVENT_PATH:ro")
names=(GITHUB_TOKEN GITHUB_EVENT_NAME GITHUB_EVENT_PATH GITHUB_REPOSITORY GITHUB_RUN_ID)
cloud=(AWS_ACCESS_KEY_ID AWS_SECRET_ACCESS_KEY AWS_SESSION_TOKEN AWS_REGION
       AWS_ROLE_ARN GCP_WIF_PROVIDER GCP_SERVICE_ACCOUNT AZURE_CLIENT_ID AZURE_TENANT_ID
       ACTIONS_ID_TOKEN_REQUEST_URL ACTIONS_ID_TOKEN_REQUEST_TOKEN)
cli=(github "$FC_COMMAND")
case "$FC_COMMAND" in
  verify)
    name="fc-verify-$GITHUB_RUN_ID-$$"
    args+=(--name "$name" -e "FC_SELF_CONTAINER=$name"
           --group-add "$(stat -c %g /var/run/docker.sock)" -v /var/run/docker.sock:/var/run/docker.sock)
    names+=("${cloud[@]}" ANTHROPIC_API_KEY ANTHROPIC_BASE_URL OPENAI_API_KEY OPENAI_BASE_URL
            OPENAI_ORG_ID OPENAI_PROJECT_ID OPENROUTER_API_KEY ZAI_API_KEY ZAI_API_BASE
            GOOGLE_CLOUD_PROJECT GOOGLE_CLOUD_LOCATION GOOGLE_CLOUD_REGION VERTEXAI_PROJECT VERTEXAI_LOCATION
            AZURE_API_KEY AZURE_API_BASE AZURE_API_VERSION AZURE_OPENAI_API_KEY AZURE_OPENAI_ENDPOINT
            AZURE_CLIENT_SECRET)
    cli+=(--base-path "$FC_BASE_PATH" --head-path "$FC_HEAD_PATH" --output "$FC_OUTPUT")
    ;;
  post)
    names+=("${cloud[@]}" FC_POST_IDENTITY R2_ACCESS_KEY_ID R2_SECRET_ACCESS_KEY AZURE_STORAGE_ACCOUNT)
    cli+=(--input "$FC_INPUT" --run-id "$FC_RUN_ID" --head-sha "$FC_HEAD_SHA")
    ;;
  comment) ;;
  *) echo 'Expected verify, post or comment' >&2; exit 2 ;;
esac
for key in "${names[@]}"; do args+=(-e "$key"); done
exec docker "${args[@]}" "ghcr.io/mattjcoles/feature-complete:$version" "${cli[@]}"
