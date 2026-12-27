"""Check the contract and exercise the shell deployment logic on scripted fakes only."""
from copy import deepcopy
import hashlib
import json
import os
from pathlib import Path
import re
import subprocess
import sys
import tempfile

root = Path(__file__).resolve().parents[2]
source = (root / "backend/cmd/financialgate/main.go").read_text()
metrics = re.findall(r'name:\s*"([a-z_]+)"', source)
names = re.findall(r'"(\d+_\w+\.sql)"', source)
assert len(set(metrics)) == 13 and len(set(names)) == 23
checksums = {n: hashlib.sha256((root / "backend/migrations" / n).read_bytes().strip()).hexdigest() for n in names}
shell = (root / "deploy/production-preflight.sh").read_text()
gate = shell.split("if ! jq -se '", 1)[1].split("' \"$report_path\"", 1)[0]
report = dict(migrations_after_first=269, migrations_after_second=269, required_migrations=names,
              verified_migration_checksums=checksums, reconciliation=dict.fromkeys(metrics, 0))
cases = 0


def check(data, accept=False):
    global cases
    raw = data if isinstance(data, str) else json.dumps(data)
    r = subprocess.run(["jq", "-se", gate], input=raw, capture_output=True, text=True)
    assert (r.returncode == 0) == accept, (cases, r.returncode, r.stderr[:160])
    cases += 1


if len(sys.argv) == 2:
    check(Path(sys.argv[1]).read_text(), True)
    print("PASS financialgate output matches the independent release contract")
    sys.exit(0)

check(report, True)
for metric in metrics:
    copy = deepcopy(report)
    del copy["reconciliation"][metric]
    check(copy)
for n in names:
    copy = deepcopy(report)
    copy["verified_migration_checksums"][n] = "0" * 64
    check(copy)
    copy = deepcopy(report)
    copy["required_migrations"].remove(n)
    check(copy)
for value in [None, False, "0", 1, -1, [], {}]:
    check(dict(report, reconciliation={**report["reconciliation"], metrics[0]: value}))
for value in [0, 1, 23.5, "269", None]:
    check(dict(report, migrations_after_first=value, migrations_after_second=value))
check(dict(report, reconciliation={**report["reconciliation"], "extra": 0}))
check(dict(report, migrations_after_second=270))
check(dict(report, verified_migration_checksums={}))
for value in ["", "null", "{", "[{}]", json.dumps(report) * 2]:
    check(value)
print(f"PASS {cases} financial report checks including all missing metrics and mismatched digests")

target = "sha256:" + "a" * 64
standby = "sha256:" + "b" * 64
origin = "example.invalid/test"
program = root / "deploy/production-deploy.sh"


def deploy(args, current, failure="", expected=None):
    with tempfile.TemporaryDirectory() as folder:
        tmp = Path(folder)
        config = tmp / ".env"
        config.write_text("SIMULATED=1\n")
        config.chmod(0o600)
        (tmp / "current").write_text(origin + "@" + current)
        (tmp / "stat").write_text('#!/bin/bash\nif [[ $2 == %a ]]; then echo 600; else id -u; fi\n')
        (tmp / "docker").write_text("""#!/bin/bash
set -eu
case "$1" in
  inspect)
    if [[ "$*" == *Config.Image* ]]; then cat current
    elif [[ "$FAILURE" == both || ( "$FAILURE" == new && "$SUB2API_IMAGE" == "$TARGET" ) ]]; then echo unhealthy
    else echo healthy; fi ;;
  pull)
    echo pull >> effects
    if [[ "$FAILURE" == drift ]]; then echo unknown > current; fi ;;
  compose)
    echo "$SUB2API_IMAGE" >> effects
    printf %s "$SUB2API_IMAGE" > current ;;
  *) exit 71 ;;
esac
""")
        for name in ["stat", "docker"]:
            (tmp / name).chmod(0o700)
        env = dict(DEPLOY_DIR=folder, PATH=folder + ":/usr/bin:/bin", TARGET=origin + "@" + target,
                   FAILURE=failure, IMAGE_REPOSITORY=origin, HEALTH_TIMEOUT="3")
        r = subprocess.run(["/bin/bash", str(program), *args], env=env, capture_output=True)
        effects = (tmp / "effects").read_text().splitlines() if (tmp / "effects").exists() else []
        assert (r.returncode == 0) == (expected == target), (failure, r.returncode)
        if expected:
            assert config.read_text().endswith("SUB2API_IMAGE=" + origin + "@" + expected + "\n")
        else:
            assert config.read_text() == "SIMULATED=1\n"
        return effects


for args in [[], [target], ["tag", standby], [target, "tag"], [target, target]]:
    assert deploy(args, standby) == []
pair = [target, standby]
assert deploy(pair, "sha256:" + "c" * 64) == []
assert deploy(pair, standby, "drift") == ["pull"]
first = ["pull", origin + "@" + target]
assert deploy(pair, standby, expected=target) == first
assert deploy(pair, standby, "new", standby) == first + [origin + "@" + standby]
assert deploy(pair, standby, "both") == first + [origin + "@" + standby]
print("PASS 10 mocked deployment checks including digest drift and failure of both images")
