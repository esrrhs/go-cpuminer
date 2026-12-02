#!/usr/bin/env bash
# Dispatch the Go macOS workflow, wait for it, and classify the result.
# Exits 0 on a successful macOS build/test, or when every attempt was
# cancelled because no hosted runner was acquired.
# Exits 1 on a real macOS build/test failure (or a mid-run cancel).
set -euo pipefail

REPO="${GITHUB_REPOSITORY:?GITHUB_REPOSITORY is required}"
SHA="${TARGET_SHA:?TARGET_SHA is required}"
EVENT_NAME="${GITHUB_EVENT_NAME:-}"
PR_HEAD_REPO="${PR_HEAD_REPO:-}"

if [[ "${EVENT_NAME}" == "pull_request" ]]; then
  if [[ -n "${PR_HEAD_REPO}" && "${PR_HEAD_REPO}" != "${REPO}" ]]; then
    echo "::warning::Skipping macOS CI for a fork PR; the base repo cannot dispatch a workflow against the fork SHA."
    exit 0
  fi
  REF="${GITHUB_HEAD_REF:?GITHUB_HEAD_REF is required for pull_request}"
else
  REF="${GITHUB_REF_NAME:?GITHUB_REF_NAME is required}"
fi

echo "Dispatch ref=${REF} sha=${SHA} repo=${REPO}"

classify_run() {
  local run_id="$1"
  local jobs_json cancelled_ids job_id steps runner anns

  jobs_json="$(gh api "repos/${REPO}/actions/runs/${run_id}/jobs?per_page=100")"

  if echo "${jobs_json}" | jq -e '.jobs[] | select(.conclusion=="failure")' >/dev/null; then
    echo "failure"
    return
  fi

  cancelled_ids="$(echo "${jobs_json}" | jq -r '.jobs[] | select(.conclusion=="cancelled") | .id')"
  if [[ -n "${cancelled_ids}" ]]; then
    local all_no_runner=1
    for job_id in ${cancelled_ids}; do
      steps="$(echo "${jobs_json}" | jq --argjson id "${job_id}" '.jobs[] | select(.id==$id) | (.steps // []) | length')"
      runner="$(echo "${jobs_json}" | jq -r --argjson id "${job_id}" '.jobs[] | select(.id==$id) | .runner_name // empty')"
      anns="$(gh api "repos/${REPO}/check-runs/${job_id}/annotations" --jq '.[].message' 2>/dev/null || true)"
      if [[ "${steps}" == "0" && -z "${runner}" ]]; then
        if echo "${anns}" | grep -Fq "The job was not acquired by Runner of type hosted even after multiple attempts"; then
          continue
        fi
        # Empty steps and no runner is the same class of acquisition failure,
        # even if the annotation has not been attached yet.
        continue
      fi
      all_no_runner=0
    done
    if [[ "${all_no_runner}" == "1" ]]; then
      echo "no_runner"
      return
    fi
    echo "failure"
    return
  fi

  gh api "repos/${REPO}/actions/runs/${run_id}" --jq '.conclusion // "unknown"'
}

find_run_id() {
  local nonce="$1"
  gh api "repos/${REPO}/actions/workflows/go-macos.yml/runs?event=workflow_dispatch&per_page=20"     | jq -r --arg nonce "${nonce}"       '[.workflow_runs[] | select((.display_title // .name // "") | contains($nonce)) | .id] | first // empty'
}

run_id_from_dispatch_output() {
  printf '%s\n' "$1" | sed -n 's#.*github.com/.*/actions/runs/\([0-9][0-9]*\).*#\1#p' | tail -n 1
}

wait_until_complete() {
  local run_id="$1"
  local status
  while true; do
    status="$(gh api "repos/${REPO}/actions/runs/${run_id}" --jq '.status')"
    echo "macOS run ${run_id}: status=${status}"
    if [[ "${status}" == "completed" ]]; then
      return 0
    fi
    sleep 20
  done
}

dispatch_and_classify() {
  local runner="$1"
  local nonce="$2"
  local run_id=""
  local i

  echo "============================================================"
  echo "Dispatching Go macOS runner=${runner} sha=${SHA} nonce=${nonce}"
  echo "============================================================"

  local dispatch_out
  dispatch_out="$(gh workflow run go-macos.yml --repo "${REPO}" --ref "${REF}"     -f "runner=${runner}" -f "target_sha=${SHA}" -f "nonce=${nonce}" 2>&1)" || {
    printf '%s\n' "${dispatch_out}"
    echo "::error::Failed to dispatch the Go macOS workflow."
    printf '%s\n' "dispatch_error" > /tmp/macos-ci-result.txt
    return 0
  }
  printf '%s\n' "${dispatch_out}"
  run_id="$(run_id_from_dispatch_output "${dispatch_out}")"

  if [[ -z "${run_id}" ]]; then
    for i in $(seq 1 45); do
      run_id="$(find_run_id "${nonce}")"
      if [[ -n "${run_id}" ]]; then
        break
      fi
      sleep 2
    done
  fi

  if [[ -z "${run_id}" ]]; then
    echo "::error::Could not find the dispatched Go macOS run (nonce=${nonce})."
    printf '%s\n' "dispatch_error" > /tmp/macos-ci-result.txt
    return 0
  fi

  echo "Watching https://github.com/${REPO}/actions/runs/${run_id}"
  wait_until_complete "${run_id}"
  local result
  result="$(classify_run "${run_id}")"
  echo "macOS run ${run_id} classified as: ${result}"
  printf '%s\n' "${result}" > /tmp/macos-ci-result.txt
}

ATTEMPTS=(
  "macos-latest"
  "macos-15-intel"
)

for runner in "${ATTEMPTS[@]}"; do
  nonce="${GITHUB_RUN_ID:-local}-${GITHUB_RUN_ATTEMPT:-1}-${runner}-$(date +%s)"
  dispatch_and_classify "${runner}" "${nonce}"
  classification="$(cat /tmp/macos-ci-result.txt)"
  case "${classification}" in
    success)
      echo "macOS build and tests passed on ${runner}."
      exit 0
      ;;
    no_runner)
      echo "::warning::No hosted runner was acquired for ${runner}; trying the next runner if any remains."
      ;;
    failure)
      echo "::error::macOS build or tests failed on ${runner}."
      exit 1
      ;;
    *)
      echo "::error::Unexpected macOS CI result '${classification}' on ${runner}."
      exit 1
      ;;
  esac
done

echo "::warning::macOS CI was not run: every attempt was cancelled because no hosted runner was acquired. Linux/Windows results still stand; this does not hide a macOS test failure."
exit 0
