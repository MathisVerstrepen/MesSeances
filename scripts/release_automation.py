#!/usr/bin/env python3
"""Validate and publish stable MesSeances releases through GitHub's REST API."""

from __future__ import annotations

import argparse
import base64
import binascii
import json
import os
import re
import sys
import urllib.error
import urllib.parse
import urllib.request
from dataclasses import dataclass
from typing import Any, Callable, Mapping


VERSION_RE = re.compile(r"^(0|[1-9]\d*)\.(0|[1-9]\d*)\.(0|[1-9]\d*)$")
TITLE_RE = re.compile(
    r"^Release ((?:0|[1-9]\d*)\.(?:0|[1-9]\d*)\.(?:0|[1-9]\d*))$"
)
SHA_RE = re.compile(r"^[0-9a-fA-F]{40}$")
API_ROOT = "https://api.github.com"
BODY_SECTIONS = ("Changed", "Added", "Improved", "Fixed")
CHANGELOG_ROOT = "docs/changelogs"
MAX_CHANGELOG_BYTES = 1_000_000


class ReleaseError(RuntimeError):
    """Safe, operator-facing release automation failure."""


class GitHubError(ReleaseError):
    def __init__(self, method: str, path: str, status: int) -> None:
        super().__init__(f"GitHub {method} {path} failed with status {status}")
        self.status = status


@dataclass(frozen=True, order=True)
class Version:
    major: int
    minor: int
    patch: int

    @classmethod
    def parse(cls, value: str) -> "Version":
        match = VERSION_RE.fullmatch(value)
        if not match:
            raise ReleaseError(f"invalid strict stable version: {value!r}")
        return cls(*(int(part) for part in match.groups()))

    def __str__(self) -> str:
        return f"{self.major}.{self.minor}.{self.patch}"


@dataclass(frozen=True)
class ReleaseMetadata:
    version: Version


@dataclass(frozen=True)
class Response:
    status: int
    headers: Mapping[str, str]
    body: bytes


Transport = Callable[[str, str, Mapping[str, str], bytes | None, float], Response]


def urllib_transport(
    method: str, url: str, headers: Mapping[str, str], body: bytes | None, timeout: float
) -> Response:
    request = urllib.request.Request(url, data=body, headers=dict(headers), method=method)
    try:
        with urllib.request.urlopen(request, timeout=timeout) as response:
            return Response(response.status, dict(response.headers), response.read())
    except urllib.error.HTTPError as exc:
        return Response(exc.code, dict(exc.headers), exc.read())
    except (urllib.error.URLError, TimeoutError) as exc:
        raise ReleaseError("GitHub request failed before receiving a response") from exc


class GitHubClient:
    def __init__(
        self,
        repository: str,
        token: str,
        transport: Transport = urllib_transport,
        timeout: float = 20,
    ) -> None:
        if not re.fullmatch(r"[A-Za-z0-9_.-]+/[A-Za-z0-9_.-]+", repository):
            raise ReleaseError("repository must use owner/name format")
        if not token:
            raise ReleaseError("RELEASE_TOKEN is required")
        self.repository = repository
        self.api_url = f"{API_ROOT}/repos/{repository}"
        self.transport = transport
        self.timeout = timeout
        self.headers = {
            "Accept": "application/vnd.github+json",
            "Authorization": f"Bearer {token}",
            "X-GitHub-Api-Version": "2022-11-28",
            "User-Agent": "messeances-release-automation",
        }

    def request(
        self, method: str, path: str, payload: Mapping[str, Any] | None = None
    ) -> tuple[Any, Mapping[str, str]]:
        if path.startswith("https://"):
            url = path
        elif path.startswith("/"):
            url = self.api_url + path
        else:
            raise ReleaseError("GitHub API path must be absolute")
        if not url.startswith(self.api_url + "/"):
            raise ReleaseError("GitHub API URL escaped repository scope")

        body = None
        headers = dict(self.headers)
        if payload is not None:
            body = json.dumps(payload).encode("utf-8")
            headers["Content-Type"] = "application/json"
        response = self.transport(method, url, headers, body, self.timeout)
        if not 200 <= response.status < 300:
            raise GitHubError(method, urllib.parse.urlsplit(url).path, response.status)
        if not response.body:
            return None, response.headers
        try:
            return json.loads(response.body), response.headers
        except (UnicodeDecodeError, json.JSONDecodeError) as exc:
            raise ReleaseError(f"GitHub {method} response was not valid JSON") from exc

    def get_optional(self, path: str) -> Any | None:
        try:
            value = self.request("GET", path)[0]
            if value is None:
                raise ReleaseError("GitHub optional object response is invalid")
            return value
        except GitHubError as exc:
            if exc.status == 404:
                return None
            raise

    def paginate(self, path: str) -> list[Any]:
        items: list[Any] = []
        next_path: str | None = path
        seen: set[str] = set()
        while next_path:
            if next_path in seen:
                raise ReleaseError("GitHub pagination loop detected")
            seen.add(next_path)
            page, headers = self.request("GET", next_path)
            if not isinstance(page, list):
                raise ReleaseError("GitHub paginated response was not a list")
            items.extend(page)
            next_url = _next_link(headers.get("Link") or headers.get("link"))
            next_path = None if next_url is None else self._next_page_path(path, next_url)
        return items

    def _next_page_path(self, path: str, next_url: str) -> str:
        """Return the repository-scoped path of the page a Link header names.

        GitHub may write next links under /repositories/<numeric id>/ rather
        than /repos/<owner>/<name>/ (it does for this repository's tags once
        they exceed one page). The link must name the requested listing with
        the same query; only its page number is kept, and the request is
        rebuilt under this client's /repos/ path, so the token never goes to
        a URL chosen by the response.
        """
        link = urllib.parse.urlsplit(next_url)
        if (
            link.scheme != "https"
            or link.netloc != urllib.parse.urlsplit(API_ROOT).netloc
            or link.fragment
        ):
            raise ReleaseError("GitHub API URL escaped repository scope")
        repository_prefix = f"/repos/{self.repository}/".casefold()
        if link.path.casefold().startswith(repository_prefix):
            endpoint = link.path[len(repository_prefix) - 1:]
        else:
            match = re.fullmatch(r"/repositories/[1-9][0-9]*(/.*)", link.path)
            if match is None:
                raise ReleaseError("GitHub API URL escaped repository scope")
            endpoint = match.group(1)

        requested = urllib.parse.urlsplit(path)
        query = urllib.parse.parse_qsl(requested.query, keep_blank_values=True)
        if any(name == "page" for name, _ in query):
            raise ReleaseError("GitHub paginated request must start without a page number")
        link_query = urllib.parse.parse_qsl(link.query, keep_blank_values=True)
        pages = [value for name, value in link_query if name == "page"]
        if (
            endpoint != requested.path
            or sorted(item for item in link_query if item[0] != "page") != sorted(query)
            or len(pages) != 1
            or not re.fullmatch(r"[1-9][0-9]*", pages[0])
        ):
            raise ReleaseError("GitHub pagination link does not match the requested listing")
        return f"{requested.path}?{urllib.parse.urlencode(query + [('page', pages[0])])}"


def _next_link(header: str | None) -> str | None:
    if not header:
        return None
    for part in header.split(","):
        match = re.fullmatch(r'\s*<([^>]+)>;\s*rel="([^"]+)"\s*', part)
        if not match:
            raise ReleaseError("malformed GitHub Link pagination header")
        if match.group(2) == "next":
            return match.group(1)
    return None


def parse_release_title(title: Any) -> ReleaseMetadata:
    if not isinstance(title, str):
        raise ReleaseError("release PR title is missing")
    match = TITLE_RE.fullmatch(title)
    if not match:
        raise ReleaseError("release PR title must be exactly 'Release X.Y.Z'")
    return ReleaseMetadata(Version.parse(match.group(1)))


def validate_release_body(body: Any) -> str:
    if not isinstance(body, str) or not body:
        raise ReleaseError("release PR body is missing")
    if "\r" in body:
        raise ReleaseError("release PR body must use LF line endings")
    if not body.endswith("\n") or body.endswith("\n\n"):
        raise ReleaseError("release PR body must end with exactly one newline")

    lines = body.splitlines()
    while lines and lines[-1] == "":
        lines.pop()
    index = 0
    for section in BODY_SECTIONS:
        heading = f"## {section}"
        if index >= len(lines) or lines[index] != heading:
            raise ReleaseError(
                "release PR body must contain only '## Changed', '## Added', "
                "'## Improved', and '## Fixed' in that order"
            )
        index += 1
        entries: list[str] = []
        while index < len(lines) and not lines[index].startswith("## "):
            line = lines[index]
            if line:
                if not line.startswith("- ") or not line[2:].strip():
                    raise ReleaseError(f"section {heading!r} must contain Markdown '- ' bullets")
                entries.append(line[2:].strip())
            index += 1
        if not entries:
            raise ReleaseError(f"section {heading!r} must contain at least one bullet")
        if "None" in entries and len(entries) != 1:
            raise ReleaseError(f"section {heading!r} cannot combine '- None' with other bullets")
    if index != len(lines):
        raise ReleaseError("release PR body contains content outside required sections")
    return body


def _pull_head_sha(pull: Any) -> str:
    try:
        sha = pull["head"]["sha"]
    except (KeyError, TypeError) as exc:
        raise ReleaseError("release PR head commit SHA is invalid") from exc
    if not isinstance(sha, str) or not SHA_RE.fullmatch(sha):
        raise ReleaseError("release PR head commit SHA is invalid")
    return sha


def _changelog_path(version: Version) -> str:
    return f"{CHANGELOG_ROOT}/{version}.md"


def _validate_contents_url(client: GitHubClient, value: Any, path: str, ref: str) -> None:
    if not isinstance(value, str):
        raise ReleaseError("GitHub changelog response is invalid")
    parsed = urllib.parse.urlsplit(value)
    expected_path = f"/repos/{client.repository}/contents/{path}"
    try:
        query = urllib.parse.parse_qsl(parsed.query, keep_blank_values=True, strict_parsing=True)
    except ValueError as exc:
        raise ReleaseError("GitHub changelog response is invalid") from exc
    if (
        parsed.scheme != "https"
        or parsed.netloc != "api.github.com"
        or urllib.parse.unquote(parsed.path) != expected_path
        or query != [("ref", ref)]
        or parsed.fragment
    ):
        raise ReleaseError("GitHub changelog response did not prove the expected path and ref")


def _decode_changelog_content(value: Any) -> bytes:
    if not isinstance(value, str) or not re.fullmatch(r"[A-Za-z0-9+/=\r\n]*", value):
        raise ReleaseError("GitHub changelog content encoding is invalid")
    compact = value.replace("\r", "").replace("\n", "")
    try:
        decoded = base64.b64decode(compact, validate=True)
    except (ValueError, binascii.Error) as exc:
        raise ReleaseError("GitHub changelog content encoding is invalid") from exc
    if base64.b64encode(decoded).decode("ascii") != compact:
        raise ReleaseError("GitHub changelog content encoding is invalid")
    return decoded


def _validate_changelog_tree(
    client: GitHubClient, path: str, ref: str, blob_sha: str, size: int
) -> None:
    tree, _ = client.request("GET", f"/git/trees/{_q(ref)}?recursive=1")
    if (
        not isinstance(tree, dict)
        or tree.get("truncated") is not False
        or not isinstance(tree.get("tree"), list)
        or any(
            not isinstance(entry, dict) or not isinstance(entry.get("path"), str)
            for entry in tree.get("tree", [])
        )
    ):
        raise ReleaseError("GitHub repository tree response is invalid or truncated")
    matches = [
        entry
        for entry in tree["tree"]
        if isinstance(entry, dict) and entry.get("path") == path
    ]
    if len(matches) != 1:
        raise ReleaseError("GitHub repository tree did not prove one changelog file")
    entry = matches[0]
    entry_sha = entry.get("sha")
    entry_size = entry.get("size")
    if (
        entry.get("type") != "blob"
        or entry.get("mode") not in {"100644", "100755"}
        or not isinstance(entry_sha, str)
        or not SHA_RE.fullmatch(entry_sha)
        or entry_sha.lower() != blob_sha.lower()
        or isinstance(entry_size, bool)
        or not isinstance(entry_size, int)
        or entry_size != size
    ):
        raise ReleaseError("release changelog must be an ordinary repository file")


def _validate_changelog(
    client: GitHubClient, version: Version, ref: str, body: str
) -> None:
    path = _changelog_path(version)
    request_path = f"/contents/{path}?ref={_q(ref)}"
    item = client.get_optional(request_path)
    if item is None:
        raise ReleaseError("required release changelog is missing")
    if not isinstance(item, dict):
        raise ReleaseError("GitHub changelog response is invalid")
    if item.get("type") != "file" or "target" in item or "submodule_git_url" in item:
        raise ReleaseError("release changelog must be an ordinary repository file")
    if item.get("path") != path or item.get("name") != f"{version}.md":
        raise ReleaseError("GitHub changelog response did not match the expected path")
    if item.get("encoding") != "base64":
        raise ReleaseError("GitHub changelog content encoding is invalid")
    size = item.get("size")
    if isinstance(size, bool) or not isinstance(size, int) or size < 0:
        raise ReleaseError("GitHub changelog response is invalid")
    if size > MAX_CHANGELOG_BYTES:
        raise ReleaseError("release changelog exceeds the supported size")
    blob_sha = item.get("sha")
    if not isinstance(blob_sha, str) or not SHA_RE.fullmatch(blob_sha):
        raise ReleaseError("GitHub changelog response is invalid")
    _validate_contents_url(client, item.get("url"), path, ref)
    content = _decode_changelog_content(item.get("content"))
    if len(content) != size:
        raise ReleaseError("GitHub changelog content was incomplete")
    try:
        text = content.decode("utf-8", errors="strict")
    except UnicodeDecodeError as exc:
        raise ReleaseError("release changelog is not valid UTF-8") from exc
    if "\r" in text:
        raise ReleaseError("release changelog must use LF line endings")
    if not text.endswith("\n") or text.endswith("\n\n"):
        raise ReleaseError("release changelog must end with exactly one newline")
    if text != body:
        raise ReleaseError("release changelog does not exactly match release PR body")
    _validate_changelog_tree(client, path, ref, blob_sha, size)


def _strict_versions(tags: list[Any], excluded: Version | None = None) -> list[Version]:
    versions: list[Version] = []
    for tag in tags:
        if not isinstance(tag, dict) or not isinstance(tag.get("name"), str):
            raise ReleaseError("GitHub tag response contained an invalid item")
        if VERSION_RE.fullmatch(tag["name"]):
            version = Version.parse(tag["name"])
            if version != excluded:
                versions.append(version)
    return versions


def validate_version_progression(
    tags: list[Any], candidate: Version, *, allow_existing: bool
) -> None:
    names = [tag.get("name") for tag in tags if isinstance(tag, dict)]
    if str(candidate) in names and not allow_existing:
        raise ReleaseError(f"release {candidate} already has a tag")
    prior_versions = _strict_versions(tags, excluded=candidate if allow_existing else None)
    if prior_versions and candidate <= max(prior_versions):
        raise ReleaseError(
            f"release {candidate} is not newer than latest prior strict stable tag "
            f"{max(prior_versions)}"
        )


def _repository_pull(pull: Any, repository: str, base: str, head: str) -> bool:
    try:
        return (
            isinstance(pull, dict)
            and pull["base"]["ref"] == base
            and pull["head"]["ref"] == head
            and pull["base"]["repo"]["full_name"].lower() == repository.lower()
            and pull["head"]["repo"]["full_name"].lower() == repository.lower()
        )
    except (KeyError, TypeError, AttributeError):
        raise ReleaseError("GitHub pull request response is invalid")


def _validate_pull_identity(
    pull: Any, repository: str, base: str = "main", head: str = "dev"
) -> None:
    if not _repository_pull(pull, repository, base, head):
        raise ReleaseError(
            f"release PR must be same-repository {head!r} into {base!r}"
        )


def validate_pull_request(
    client: GitHubClient,
    pull_request_number: int,
) -> str:
    pull, _ = client.request("GET", f"/pulls/{pull_request_number}")
    _validate_pull_identity(pull, client.repository)
    if pull.get("state") != "open" or pull.get("merged") is not False:
        raise ReleaseError("release PR validation requires an open, unmerged PR")
    metadata = parse_release_title(pull.get("title"))
    body = validate_release_body(pull.get("body"))
    _validate_changelog(client, metadata.version, _pull_head_sha(pull), body)
    tags = client.paginate("/tags?per_page=100")
    validate_version_progression(tags, metadata.version, allow_existing=False)
    return str(metadata.version)


def _validate_merge_commit(client: GitHubClient, merge_sha: str) -> None:
    commit, _ = client.request("GET", f"/commits/{merge_sha}")
    if (
        not isinstance(commit, dict)
        or not isinstance(commit.get("sha"), str)
        or commit["sha"].lower() != merge_sha.lower()
    ):
        raise ReleaseError("GitHub merge commit response is invalid")


def _q(value: str) -> str:
    return urllib.parse.quote(value, safe="")


def _read_tag_target(client: GitHubClient, version: str) -> str | None:
    ref = client.get_optional(f"/git/ref/tags/{_q(version)}")
    if ref is None:
        return None
    try:
        obj = ref["object"]
        if (
            ref["ref"] != f"refs/tags/{version}"
            or obj["type"] != "commit"
            or not isinstance(obj["sha"], str)
            or not SHA_RE.fullmatch(obj["sha"])
        ):
            raise ReleaseError("tag must be the exact lightweight commit ref")
        return obj["sha"].lower()
    except (KeyError, TypeError) as exc:
        raise ReleaseError("GitHub tag response is invalid") from exc


def _canonical_release(version: str, body: str) -> dict[str, Any]:
    return {
        "tag_name": version,
        "name": version,
        "body": body,
        "draft": False,
        "prerelease": False,
        "generate_release_notes": False,
        "make_latest": "true",
    }


def _positive_id(value: Any) -> bool:
    return type(value) is int and value > 0


def _validate_release(
    client: GitHubClient, record: Any, version: str, body: str
) -> None:
    if (
        not isinstance(record, dict)
        or not _positive_id(record.get("id"))
        or record.get("tag_name") != version
        or record.get("name") != version
        or record.get("body") != body
        or record.get("draft") is not False
        or record.get("prerelease") is not False
    ):
        raise ReleaseError("GitHub Release does not match the immutable release record")
    latest = client.get_optional("/releases/latest")
    if (
        not isinstance(latest, dict)
        or not _positive_id(latest.get("id"))
        or latest["id"] != record["id"]
    ):
        raise ReleaseError("GitHub latest Release does not match the immutable release record")


def _bound_publication(
    client: GitHubClient, number: int, base_sha: str, head_sha: str, merge_sha: str,
    expected_metadata: tuple[ReleaseMetadata, str] | None = None,
) -> tuple[ReleaseMetadata, str]:
    pull, _ = client.request("GET", f"/pulls/{number}")
    _validate_pull_identity(pull, client.repository)
    try:
        matches = (
            _positive_id(pull.get("number")) and pull["number"] == number
            and pull.get("merged") is True and pull.get("state") == "closed"
            and pull["head"]["repo"].get("fork") is False
            and pull["base"].get("sha") == base_sha
            and pull["head"].get("sha") == head_sha
            and pull.get("merge_commit_sha") == merge_sha
        )
    except (KeyError, TypeError, AttributeError) as exc:
        raise ReleaseError("GitHub bound release PR response is invalid") from exc
    if not matches:
        raise ReleaseError("release PR does not match the expected merged dev-to-main identity and SHAs")
    metadata = parse_release_title(pull.get("title")), validate_release_body(pull.get("body"))
    if expected_metadata is not None and metadata != expected_metadata:
        raise ReleaseError("release PR metadata changed before publication write")
    main, _ = client.request("GET", "/branches/main")
    if (
        not isinstance(main, dict)
        or main.get("name") != "main"
        or main.get("protected") is not True
        or not isinstance(main.get("commit"), dict)
        or main["commit"].get("sha") != merge_sha
    ):
        raise ReleaseError("release merge SHA is not current protected main")
    return metadata


def _create_once(
    client: GitHubClient, path: str, payload: Mapping[str, Any],
    effects: list[str], label: str,
) -> None:
    effects.append(f"{label} create attempted (outcome uncertain)")
    try:
        client.request("POST", path, payload)
    except GitHubError as exc:
        if exc.status != 422:
            raise
        effects[-1] = f"{label} create returned 422 (collision requires read-back)"
    else:
        effects[-1] = f"{label} create succeeded (requires read-back)"


def publish(
    client: GitHubClient, pull_request_number: int, *,
    base_sha: str, head_sha: str, merge_sha: str,
) -> str:
    if not _positive_id(pull_request_number):
        raise ReleaseError("release PR number must be a positive integer")
    for sha in (base_sha, head_sha, merge_sha):
        if not isinstance(sha, str) or not SHA_RE.fullmatch(sha):
            raise ReleaseError("expected base, head, and merge SHAs must be full commit SHAs")
    metadata, body = _bound_publication(
        client, pull_request_number, base_sha, head_sha, merge_sha
    )
    _validate_merge_commit(client, merge_sha)
    _validate_changelog(client, metadata.version, merge_sha, body)
    tags = client.paginate("/tags?per_page=100")
    validate_version_progression(tags, metadata.version, allow_existing=True)
    version = str(metadata.version)
    target = _read_tag_target(client, version)
    if target is not None and target != merge_sha.lower():
        raise ReleaseError("tag does not target release PR merge commit")
    record_path = f"/releases/tags/{_q(version)}"
    record = client.get_optional(record_path)
    if record is not None:
        if target is None:
            raise ReleaseError("existing Release without its tag is inconsistent")
        _validate_release(client, record, version, body)
        return version

    # Both records have been preflighted before any write. Fresh reads at each
    # boundary detect observed drift, but cannot lock GitHub against concurrent edits.
    effects: list[str] = []
    try:
        _bound_publication(
            client, pull_request_number, base_sha, head_sha, merge_sha, (metadata, body)
        )
        if target is None:
            _create_once(client, "/git/refs", {"ref": f"refs/tags/{version}", "sha": merge_sha},
                         effects, "tag")
            if _read_tag_target(client, version) != merge_sha.lower():
                raise ReleaseError("created tag does not target release PR merge commit")
            _bound_publication(
                client, pull_request_number, base_sha, head_sha, merge_sha, (metadata, body)
            )
        _create_once(client, "/releases", _canonical_release(version, body), effects, "Release")
        _validate_release(client, client.get_optional(record_path), version, body)
    except ReleaseError as exc:
        if effects:
            raise ReleaseError(f"{exc}; {'; '.join(effects)}; stopped without rollback or retry") from exc
        raise
    return version


def verify_promotion(client: GitHubClient, version: str) -> str:
    candidate = Version.parse(version)
    tags = client.paginate("/tags?per_page=100")
    versions = _strict_versions(tags)
    if not versions:
        raise ReleaseError("no strict stable tag exists for image promotion")
    newest = max(versions)
    if candidate != newest:
        raise ReleaseError(
            f"promotion candidate {candidate} is stale; newest strict stable tag is {newest}"
        )
    return str(candidate)


def _positive_integer(value: str) -> int:
    parsed = int(value)
    if parsed <= 0:
        raise argparse.ArgumentTypeError("must be positive")
    return parsed


def main(argv: list[str] | None = None) -> int:
    parser = argparse.ArgumentParser(description=__doc__)
    subparsers = parser.add_subparsers(dest="command", required=True)

    validate_parser = subparsers.add_parser("validate-pr")
    validate_parser.add_argument("--repository", required=True)
    validate_parser.add_argument(
        "--pull-request-number", required=True, type=_positive_integer
    )

    publish_parser = subparsers.add_parser("publish")
    publish_parser.add_argument("--repository", required=True)
    publish_parser.add_argument(
        "--pull-request-number", required=True, type=_positive_integer
    )
    publish_parser.add_argument("--base-sha", required=True)
    publish_parser.add_argument("--head-sha", required=True)
    publish_parser.add_argument("--merge-sha", required=True)

    verify_parser = subparsers.add_parser("verify-promotion")
    verify_parser.add_argument("--repository", required=True)
    verify_parser.add_argument("--version", required=True)

    args = parser.parse_args(argv)
    try:
        client = GitHubClient(args.repository, os.environ.get("RELEASE_TOKEN", ""))
        if args.command == "validate-pr":
            version = validate_pull_request(client, args.pull_request_number)
        elif args.command == "publish":
            version = publish(client, args.pull_request_number, base_sha=args.base_sha,
                              head_sha=args.head_sha, merge_sha=args.merge_sha)
        else:
            version = verify_promotion(client, args.version)
        print(version)
        return 0
    except ReleaseError as exc:
        print(f"release automation failed: {exc}", file=sys.stderr)
        return 1


if __name__ == "__main__":
    raise SystemExit(main())
