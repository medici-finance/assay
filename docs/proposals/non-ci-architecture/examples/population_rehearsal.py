"""Run the DC/33 decision fixtures from this checkout with a warm Go cache."""

import json
import re
import os
from pathlib import Path
import subprocess
import sys

ROOT = Path(__file__).resolve().parents[4]
SCENES = [
    ("tools/desk", "./cmd/cellctl", ["TestPopulationMigrationPreview"]),
    ("tools/desk", "./internal/deskkit", ["TestPopulationStopPreview"]),
    ("drainloop", ".", ["TestPopulationRefillPreview", "TestPopulationBrakePreview"]),
]


def run(module, package, names):
    pattern = "^(" + "|".join(names) + ")$"
    result = subprocess.run(
        ["go", "-C", module, "test", "-json", "-count=1", "-run", pattern, package],
        cwd=ROOT,
        env=dict(os.environ, GOWORK="off", GOPROXY="off", GOTOOLCHAIN="local",
                 KUBECONFIG=os.devnull, GOFLAGS=""),
        stdout=subprocess.PIPE, text=True, timeout=180, check=False,
    )
    passed = []
    for line in result.stdout.splitlines():
        event = json.loads(line)
        action, name = event["Action"], event.get("Test", "")
        if action == "output":
            output = event["Output"].strip()
            if result.returncode:
                print(output)
            elif "population_rehearsal_test.go:" in output:
                print(re.sub(r"^population_rehearsal_test[.]go:[0-9]+: ", "", output))
        if action == "skip":
            sys.exit(f"Skipped required case in {module}: {name}")
        if action == "pass" and "/" not in name and name:
            passed.append(name)
    if result.returncode or sorted(passed) != sorted(names):
        sys.exit(f"Failed in {module}/{package}. Required {names}, passed {passed}.")


if __name__ == "__main__":
    print("DC/33 | disposable rehearsal | test fixtures only")
    for scene in SCENES:
        run(*scene)
    print("Four test cases passed. No enrollment, activation or verification credit.")
