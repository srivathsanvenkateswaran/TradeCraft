#!/usr/bin/env bash
# Makes the draft GitHub release for a tag, or nothing. Needs gh and jq, and these variables:
#
#   GH_REPO     owner/name
#   TAG         the tag, vX.Y.Z or vX.Y.Z-rc.N
#   COMMIT      the commit the files were built from
#   VERSION     the tag without its v
#   PRERELEASE  true for a release candidate
#   OUT         the folder with every file of the release (default: out)
#   RETRIES     tries for each listing and delete (default 4)
#   RETRY_SLEEP seconds between tries (default 3)
#   DRAFT_AUTHOR  who GitHub names as the author of a draft this run makes (default github-actions[bot])
#
# gh with --draft neither refuses a tag that already has a release nor removes what a failed upload left, so
# this script does both. It refuses when any release for the tag exists, a draft or not; refuses when the tag
# no longer names COMMIT, before and again after the create; and after a failed create, a moved tag or a draft
# whose files are not exactly the folder's, it deletes the draft it made, by id. It deletes only a draft that
# DRAFT_AUTHOR made, and never a release that existed before it started. A listing or a delete that fails is
# tried again, and when it keeps failing the script says it could not confirm that the draft is gone. A job
# that is cancelled or times out is not caught here and can leave a draft.
set -euo pipefail

: "${GH_REPO:?}" "${TAG:?}" "${COMMIT:?}" "${VERSION:?}" "${PRERELEASE:?}"
out=${OUT:-out}

RETRIES=${RETRIES:-4}
RETRY_SLEEP=${RETRY_SLEEP:-3}
DRAFT_AUTHOR=${DRAFT_AUTHOR:-github-actions[bot]}

# Every release of the repository as JSON, drafts included (the token has write access).
releases() { gh api "repos/$GH_REPO/releases?per_page=100" --paginate; }
# The ids of this tag's releases that match a filter; fails when the listing does. The filters are "any" and
# "mine": a draft by DRAFT_AUTHOR that is not in $before.
tag_ids() {
  releases | jq -r --arg tag "$TAG" --arg which "$1" --arg author "$DRAFT_AUTHOR" --arg before " $before " '
    .[] | select(.tag_name == $tag
      and ($which == "any" or (.draft and .author.login == $author and (" \(.id) " as $key | $before | contains($key) | not))))
    | .id'
}
# tag_ids again until it works, up to RETRIES times. With $2 = nonempty it also waits for a result.
retry_ids() {
  local try out
  for try in $(seq 1 "$RETRIES"); do
    if out=$(tag_ids "$1"); then
      if [ -n "$out" ] || [ -z "${2:-}" ]; then
        echo "$out"
        return 0
      fi
    fi
    if [ "$try" -lt "$RETRIES" ]; then sleep "$RETRY_SLEEP"; fi
  done
  return 1
}
fail() { echo "draft.sh: $*" >&2; exit 1; }

# Always empty here, because a release for the tag stops the script just below. discard() still asks for it,
# so that a release that existed before the create can never be deleted.
before=""
existing=$(tag_ids any) || fail "could not list the releases of $GH_REPO; nothing was created."
if [ -n "$existing" ]; then
  fail "release $(echo "$existing" | tr '\n' ' ')already exists for $TAG, as a draft or published. Look at it on GitHub; if it is a leftover, delete it by hand, and then rerun."
fi

# The commit the tag names now, peeled through annotated tags. Fails when the tag can't be read.
object() { jq -r '.object | "\(.type) \(.sha)"'; }
tag_commit() {
  local type sha
  read -r type sha < <(gh api "repos/$GH_REPO/git/ref/tags/$TAG" | object) || return 1
  while [ "$type" = tag ]; do
    read -r type sha < <(gh api "repos/$GH_REPO/git/tags/$sha" | object) || return 1
  done
  [ "$type" = commit ] || return 1
  echo "$sha"
}
if ! sha=$(tag_commit) || [ "$sha" != "$COMMIT" ]; then
  fail "$TAG names ${sha:-nothing readable} now, and the files were built from commit $COMMIT. The tag moved during the run, or could not be read; nothing was created."
fi

# Deletes this run's drafts for the tag. Returns 1 when it could not confirm that none is left.
discard() {
  local ids id try gone=0
  if ! ids=$(retry_ids mine); then
    echo "draft.sh: could not list the releases to look for a leftover draft of $TAG." >&2
    return 1
  fi
  for id in $ids; do
    deleted=
    for try in $(seq 1 "$RETRIES"); do
      if gh api -X DELETE "repos/$GH_REPO/releases/$id" >/dev/null; then deleted=1; break; fi
      if [ "$try" -lt "$RETRIES" ]; then sleep "$RETRY_SLEEP"; fi
    done
    if [ -n "$deleted" ]; then echo "deleted draft $id of $TAG" >&2; else echo "draft.sh: could not delete draft $id of $TAG." >&2; gone=1; fi
  done
  return $gone
}
# Discards, then stops with a message that says only what is known.
abort() {
  local why=$1
  if discard; then
    fail "$why No draft of this run is left."
  fi
  fail "$why Could not confirm that the draft for $TAG is gone; delete it on the releases page before rerunning."
}

flags=()
if [ "$PRERELEASE" = true ]; then flags+=(--prerelease); fi
files=("$out"/*)
if ! gh release create "$TAG" --draft --verify-tag --generate-notes ${flags[@]+"${flags[@]}"} --title "TradeCraft $VERSION" "${files[@]}"; then
  abort "Creating the draft for $TAG failed. Rerun the job."
fi

# The tag must still name the commit, now that the draft exists.
if ! sha=$(tag_commit) || [ "$sha" != "$COMMIT" ]; then
  abort "$TAG names ${sha:-nothing readable} after the create, and the files were built from commit $COMMIT."
fi

# The draft takes a moment to show in the listing. One draft of this run, and nothing else, is expected.
if ! ids=$(retry_ids mine wait); then
  fail "could not find the draft for $TAG in the releases listing after $RETRIES tries, so it is unchecked. Look at the releases page: delete the draft there if it is incomplete, then rerun."
fi
if [ "$(echo "$ids" | grep -c .)" != 1 ]; then
  abort "Expected one draft for $TAG and found: $(echo "$ids" | tr '\n' ' ')."
fi
have=$(gh api "repos/$GH_REPO/releases/$ids" | jq -r '.assets[] | select(.state == "uploaded") | .name' | LC_ALL=C sort) || abort "Could not read the draft's assets."
want=$(cd "$out" && printf "%s\n" * | LC_ALL=C sort)
if [ "$have" != "$want" ]; then
  abort "The draft's assets are not the release's files. Draft: $(echo "$have" | tr '\n' ' ')| files: $(echo "$want" | tr '\n' ' ')."
fi
echo "draft $ids of $TAG holds $(echo "$want" | wc -l | tr -d ' ') files"
