"""Check the CI install policy against local packages with lifecycle hooks."""
import json
import os
from pathlib import Path
import shutil
import subprocess
import tempfile
import unittest


class DependencyScriptsTest(unittest.TestCase):
    def setUp(self):
        self.bun = shutil.which("bun")
        if self.bun is None:
            if os.environ.get("CI"):
                self.fail("CI must provide the pinned Bun executable")
            self.skipTest("Bun is required for lifecycle-script verification")
        self.temp = tempfile.TemporaryDirectory()
        self.addCleanup(self.temp.cleanup)
        self.root = Path(self.temp.name)
        dependency = self.root / "dependency"
        dependency.mkdir()
        hook = "node -e \"require('fs').writeFileSync('executed','yes')\""
        manifest = {"name": "lifecycle-fixture", "version": "1.0.0", "private": True,
                    "dependencies": {"local-dependency": "file:./dependency"},
                    "trustedDependencies": ["local-dependency"],
                    "scripts": {"preinstall": hook, "install": hook, "postinstall": hook}}
        (self.root / "package.json").write_text(json.dumps(manifest))
        (dependency / "package.json").write_text(json.dumps({
            "name": "local-dependency", "version": "1.0.0",
            "scripts": {"preinstall": hook, "install": hook, "postinstall": hook},
        }))

    def install(self, *args):
        return subprocess.run([self.bun, "install", "--ignore-scripts", *args],
                              cwd=self.root, capture_output=True, text=True, timeout=30)

    def test_frozen_install_blocks_root_and_explicitly_trusted_dependency_hooks(self):
        lock = self.install("--lockfile-only")
        self.assertEqual(lock.returncode, 0, lock.stderr)
        self.assertTrue((self.root / "bun.lock").is_file())
        result = self.install("--frozen-lockfile")
        self.assertEqual(result.returncode, 0, result.stderr)
        self.assertTrue((self.root / "node_modules/local-dependency/package.json").is_file())
        self.assertEqual(list(self.root.rglob("executed")), [])
        control = subprocess.run([self.bun, "run", "postinstall"], cwd=self.root,
                                 capture_output=True, text=True, timeout=10)
        self.assertEqual(control.returncode, 0, control.stderr)
        self.assertEqual((self.root / "executed").read_text(), "yes")

    def test_frozen_install_rejects_manifest_change(self):
        result = self.install("--lockfile-only")
        self.assertEqual(result.returncode, 0, result.stderr)
        p = self.root / "package.json"
        manifest = json.loads(p.read_text())
        manifest["dependencies"]["another-local"] = "file:./dependency"
        p.write_text(json.dumps(manifest))
        result = self.install("--frozen-lockfile")
        self.assertNotEqual(result.returncode, 0)
        self.assertEqual(list(self.root.rglob("executed")), [])
