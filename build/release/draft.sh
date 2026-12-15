#!/usr/bin/env bash
# Makes the draft GitHub release for a tag, or nothing. Needs gh and jq, and these variables:
#
#   GH_REPO     owner/name
#   TAG         the tag, vX.Y.Z or vX.Y.Z-rc.N
#   COMMIT      the commit the files were built from
#   VERSION     the tag without its v
#   PRERELEASE  true for a release candidate
#   OUT         the folder with every file of the release (default: out)
#
# gh with --draft neither refuses a tag that already has a release nor removes what a failed upload left, so
# this script does both. It refuses when any release for the tag exists, a draft or not; refuses when the tag
# no longer names COMMIT; and after a failed create, or a draft whose files are not exactly the folder's, it
# deletes the one draft it made, by id. It never deletes a release that existed before it started.
set -euo pipefail

: "${GH_REPO:?}" "${TAG:?}" "${COMMIT:?}" "${VERSION:?}" "${PRERELEASE:?}"
out=${OUT:-out}

# Every release of the repository as JSON, drafts included (the token has write access).
releases() { gh api "repos/$GH_REPO/releases?per_page=100" --paginate; }
# The ids of this tag's releases, "draft" or "any".
tag_ids() {
  releases | jq -r --arg tag "$TAG" --arg which "$1" '.[] | select(.tag_name == $tag and ($which == "any" or .draft)) | .id'
}
fail() { echo "draft.sh: $*" >&2; exit 1; }

existing=$(tag_ids any)
if [ -n "$existing" ]; then
  fail "release $(echo "$existing" | tr '\n' ' ')already exists for $TAG, as a draft or published. Look at it on GitHub; if it is a leftover, delete it by hand, and then rerun."
fi

# The tag as it is now, peeled through annotated tags to a commit.
object() { jq -r '.object | "\(.type) \(.sha)"'; }
read -r type sha < <(gh api "repos/$GH_REPO/git/ref/tags/$TAG" | object)
while [ "$type" = tag ]; do
  read -r type sha < <(gh api "repos/$GH_REPO/git/tags/$sha" | object)
done
if [ "$type" != commit ] || [ "$sha" != "$COMMIT" ]; then
  fail "$TAG names $type $sha now, and the files were built from commit $COMMIT. The tag moved during the run; nothing was created."
fi

# Deletes the drafts for this tag. None existed when the script started, so any now was made by this run.
discard() {
  local id
  for id in $(tag_ids draft); do
    echo "deleting draft $id of $TAG" >&2
    gh api -X DELETE "repos/$GH_REPO/releases/$id" >/dev/null
  done
}

flags=()
if [ "$PRERELEASE" = true ]; then flags+=(--prerelease); fi
files=("$out"/*)
if ! gh release create "$TAG" --draft --verify-tag --generate-notes ${flags[@]+"${flags[@]}"} --title "TradeCraft $VERSION" "${files[@]}"; then
  discard
  fail "creating the draft for $TAG failed, and the draft it left was deleted. Rerun the job."
fi

# The draft must hold exactly the files of the folder.
ids=$(tag_ids draft)
if [ "$(echo "$ids" | grep -c .)" != 1 ]; then
  discard
  fail "expected one draft for $TAG and found: ${ids:-none}"
fi
have=$(gh api "repos/$GH_REPO/releases/$ids" | jq -r '.assets[] | select(.state == "uploaded") | .name' | LC_ALL=C sort)
want=$(cd "$out" && printf "%s\n" * | LC_ALL=C sort)
if [ "$have" != "$want" ]; then
  discard
  fail "the draft's assets are not the release's files. Draft: $(echo "$have" | tr '\n' ' ')| files: $(echo "$want" | tr '\n' ' '). The draft was deleted."
fi
echo "draft $ids of $TAG holds $(echo "$want" | wc -l | tr -d ' ') files"
