"""SPDX-License-Identifier: Apache-2.0
Offline inventory of the locked verification tools. No installed browser or Go checking tool is run.
"""
import argparse
import json
import os
from pathlib import Path
import re
import subprocess
import sys

from audit import LOCKED, require, verify_input
from inventory import digest, prop, save_report
from package_inventory import BASE_ENV

MODULE_NOTICES = "f0fbde8bca32f60aa21394495ccc7087b1ddc1017918cde13b85f1bffaecc9d8"
NODE_NOTICES = "671128b64be91af2661b957fd6414062063b4e459083b312667d66191a835433"
NODE_FILES = "84aab3d81e27979576a7d747ab4cb762e94cc74d1ef014266b3123a02c411af2"


def fingerprint(entries):
    return digest("".join(k + " " + v + "\n" for k, v in sorted(entries.items())).encode())


def offline(*args):
    env = {**os.environ, **BASE_ENV, "GOFLAGS": ""}
    return subprocess.check_output(["go", "-C", "tools/checks", *args], env=env, text=True)


def modules():
    # Collect the build dependencies of both commands, excluding test-only
    # and unused module graph edges. Never copy module cache paths.
    offline("mod", "verify")
    manifest = json.loads(offline("mod", "edit", "-json"))
    expected = {(v["Path"], v["Version"]) for v in manifest["Require"]}
    locks = set(Path("tools/checks/go.sum").read_text().splitlines())
    entries, notices = {}, {}
    template = "{{with .Module}}{{.Path}} {{.Version}} {{.Sum}} {{.Dir}}{{end}}"
    for tool in manifest["Tool"]:
        target = tool["Path"]
        lines = offline("list", "-mod=readonly", "-deps", "-f", template, target)
        for line in sorted(set(lines.splitlines()) - {""}):
            module, version, total, path = line.split(" ", 3)
            require(f"{module} {version} {total}" in locks and (module, version) in expected,
                    "unexpected Go tool module")
            item = entries.setdefault(module, {
                "type": "library", "name": module, "version": version,
                "bom-ref": "module/" + module, "purl": f"pkg:golang/{module}@{version}",
                "properties": [prop("module-sum", total)],
            })
            item["properties"].append(prop("used-by", target))
            for f in sorted(Path(path).iterdir()):
                if f.is_file() and f.name.lower().startswith(("license", "copying", "notice", "copyright")):
                    require(not f.is_symlink(), "linked notice")
                    key = module + "/" + f.name
                    if key not in notices:
                        notices[key] = digest(f.read_bytes())
                        item["properties"].append(prop(f.name + "-sha256", notices[key]))
    require(expected == {(k, v["version"]) for k, v in entries.items()} and
            fingerprint(notices) == MODULE_NOTICES, "verification module or notice drift")
    for name, entry in entries.items():
        if name == "go.yaml.in/yaml/v4":
            entry["licenses"] = [{"expression": "Apache-2.0 AND MIT"}]
        else:
            license_id = "BSD-3-Clause" if name.startswith("golang.org/x/") else "MIT"
            entry["licenses"] = [{"license": {"id": license_id}}]
    return [entries[k] for k in sorted(entries)]


def declarations(raw):
    text = raw.decode()
    heading, sep, _ = text.partition("\n%% ")
    refs = re.findall(r"(?m)^- (\S+)", heading)
    sections = re.findall(r"(?m)^%% (\S+) NOTICES AND INFORMATION BEGIN HERE$", text)
    require(sep and refs and len(refs) == len(set(refs)) and sorted(refs) == sorted(sections),
            "incomplete bundle notices")
    require(all(re.fullmatch(r"@?[A-Za-z0-9_+./-]+@\d+\.\d+\.\d+(?:[-.][A-Za-z0-9.-]+)?", s)
                for s in refs), "unexpected embedded package identifier")
    return refs


def check_bundles(notices, files):
    require(fingerprint(notices) == NODE_NOTICES and fingerprint(files) == NODE_FILES,
            "browser package or attribution drift")


def browser():
    packages = json.loads(Path("package-lock.json").read_bytes())["packages"]
    files, notices, embedded, result = {}, {}, {}, []
    for name in ("playwright", "playwright-core"):
        root = Path("node_modules", name)
        lock = packages[root.as_posix()]
        require(not root.is_symlink() and root.is_dir(), "unavailable browser package")
        meta = json.loads((root / "package.json").read_bytes())
        require(meta["name"] == name and meta["version"] == lock["version"] and
                meta["license"] == lock["license"] == "Apache-2.0", "browser metadata drift")
        properties = [prop("integrity", lock["integrity"])]
        for path in sorted(root.rglob("*")):
            require(not path.is_symlink(), "linked package member")
            if path.is_dir():
                continue
            require(path.is_file() and path.stat().st_size <= 16 << 20, "unexpected browser input")
            rel = name + "/" + path.relative_to(root).as_posix()
            body = path.read_bytes()
            files[rel] = digest(body)
            if path.name in ("LICENSE", "NOTICE", "ThirdPartyNotices.txt") or rel.endswith(".LICENSE"):
                notices[rel] = files[rel]
                properties.append(prop(rel + "-sha256", files[rel]))
                if rel.endswith(".js.LICENSE"):
                    for ref in declarations(body):
                        embedded.setdefault(ref, []).append(rel)
        result.append({"type": "library", "name": name, "version": lock["version"], "bom-ref": name,
                       "purl": f"pkg:npm/{name}@" + lock["version"], "properties": properties,
                       "licenses": [{"license": {"id": lock["license"]}}]})
    check_bundles(notices, files)
    # Each input changes independently, including the notice-only index.
    missing = notices.copy()
    missing.pop("playwright-core/lib/webp_codec.LICENSE")
    changed = files.copy()
    key = "playwright-core/lib/utilsBundle.js"
    require(key in changed, "missing bundle control")
    changed[key] = digest(b"replacement")
    header = b"- demo@1.2.3\n\n%% "
    block = b"demo@1.2.3 NOTICES AND INFORMATION BEGIN HERE\n"
    require(declarations(header + block) == ["demo@1.2.3"], "bundle parser")
    for test, args in ((check_bundles, (missing, files)), (check_bundles, (notices, changed)),
                       (declarations, (header,)), (declarations, (header + block + b"%% " + block,))):
        try:
            test(*args)
        except ValueError:
            continue
        raise ValueError("changed bundle or missing attribution accepted")
    print("Rejected four changes to code and attribution.")
    for ref, paths in sorted(embedded.items()):
        name, version = ref.rsplit("@", 1)
        result.append({"type": "library", "name": name, "version": version, "bom-ref": "bundle/" + ref,
                       "properties": [prop("notice", path) for path in paths]})
    for name in ("libwebp", "Emscripten"):
        result.append({"type": "library", "name": name, "bom-ref": "codec/" + name,
                       "properties": [prop("notice", "playwright-core/lib/webp_codec.LICENSE")]})
    return result


def inventory():
    for key in ("tools/checks/go.mod", "tools/checks/go.sum", "package-lock.json"):
        verify_input(key, LOCKED[key])
    tools, web = modules(), browser()
    print(f"Reviewed {len(tools)} Go modules, two browser packages, {len(web)-4} bundled versions and two codec inputs.")
    return {
        "bomFormat": "CycloneDX", "specVersion": "1.6", "version": 1,
        "metadata": {"component": {
            "type": "application", "name": "LiteScholar development checks", "bom-ref": "checks",
            "properties": [prop("go-notice-sha256", MODULE_NOTICES), prop("npm-notice-sha256", NODE_NOTICES),
                           prop("npm-tree-sha256", NODE_FILES)],
        }},
        "components": tools + web,
        "compositions": [{"aggregate": "incomplete", "assemblies": ["checks"]}],
    }


if __name__ == "__main__":
    parser = argparse.ArgumentParser()
    parser.add_argument("--sbom")
    args = parser.parse_args()
    os.umask(0o077)
    try:
        total = save_report(inventory(), args.sbom)
        print("Development inventory SHA-256", total)
    except Exception as error:
        trace = error.__traceback__
        while trace.tb_next and trace.tb_next.tb_frame.f_globals is globals():
            trace = trace.tb_next
        sys.exit(f"Development inventory stopped at line {trace.tb_lineno}. Check the locked inputs.")
