#!/usr/bin/env python3
"""Cross-compile vle and package the skill, executable and license notices."""

import argparse
import os
from pathlib import Path
import re
import stat
import subprocess
import tempfile
import zipfile


TARGETS = {
    ("linux", "386"),
    ("linux", "amd64"),
    ("linux", "arm"),
    ("linux", "arm64"),
    ("darwin", "amd64"),
    ("darwin", "arm64"),
    ("windows", "386"),
    ("windows", "amd64"),
    ("windows", "arm64"),
}


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--version", required=True, help="Release tag, e.g. v0.2.0")
    parser.add_argument("--goos", required=True)
    parser.add_argument("--goarch", required=True)
    parser.add_argument("--output-dir", type=Path, default=Path("dist"))
    args = parser.parse_args()
    if not re.fullmatch(r"v[0-9][0-9A-Za-z._-]*", args.version):
        parser.error("version must be a v-prefixed release tag, e.g. v0.2.0")
    if (args.goos, args.goarch) not in TARGETS:
        parser.error(f"unsupported target: {args.goos}/{args.goarch}")

    root = Path(__file__).resolve().parents[2]
    output = args.output_dir.resolve()
    output.mkdir(parents=True, exist_ok=True)
    archive = output / f"vle-{args.version}-{args.goos}-{args.goarch}.zip"
    executable = "vle.exe" if args.goos == "windows" else "vle"
    env = os.environ.copy()
    env.update(CGO_ENABLED="0", GOOS=args.goos, GOARCH=args.goarch)
    if args.goarch == "arm":
        env["GOARM"] = "7"

    with tempfile.TemporaryDirectory(prefix="vle-skill-") as temp:
        binary = Path(temp) / executable
        subprocess.run(
            [
                "go", "build", "-trimpath",
                f"-ldflags=-s -w -X=github.com/zycdu/vle-cli/internal/cli.Version={args.version[1:]}",
                "-o", str(binary), "./cmd/vle",
            ],
            cwd=root,
            env=env,
            check=True,
        )
        # Explicit Unix mode bits preserve executable permission even when ZIP
        # creation or extraction happens on another platform.
        with zipfile.ZipFile(archive, "w", compression=zipfile.ZIP_DEFLATED) as bundle:
            skill = root / "skill"
            entries = [
                (path, "vle/" + path.relative_to(skill).as_posix(), 0o644)
                for path in sorted(skill.rglob("*"))
                if path.is_file() and not path.name.startswith(".")
            ]
            entries += [
                (root / "LICENSE", "vle/LICENSE", 0o644),
                (root / "THIRD_PARTY_NOTICES.md", "vle/THIRD_PARTY_NOTICES.md", 0o644),
                (binary, f"vle/scripts/{executable}", 0o755),
            ]
            for source, name, mode in entries:
                info = zipfile.ZipInfo(name)
                info.create_system = 3
                info.external_attr = (stat.S_IFREG | mode) << 16
                info.compress_type = zipfile.ZIP_DEFLATED
                bundle.writestr(info, source.read_bytes())
            info = zipfile.ZipInfo("vle/SOURCE.txt")
            info.create_system = 3
            info.external_attr = (stat.S_IFREG | 0o644) << 16
            info.compress_type = zipfile.ZIP_DEFLATED
            bundle.writestr(
                info,
                f"This program is licensed under GPL-3.0-only; see LICENSE.\n"
                f"The corresponding source and build scripts are provided in\n"
                f"vle-{args.version}-source.zip alongside this archive in the same release.\n",
            )
    print(archive)


if __name__ == "__main__":
    main()
