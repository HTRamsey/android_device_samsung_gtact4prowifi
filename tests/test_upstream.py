# SPDX-License-Identifier: Apache-2.0
from pathlib import Path
import tempfile
import unittest

from tools.check_upstream import git, replay, snapshot


class UpstreamTest(unittest.TestCase):
    def setUp(self):
        tmp = tempfile.TemporaryDirectory()
        self.addCleanup(tmp.cleanup)
        root = Path(tmp.name)
        self.local = root / 'local'
        self.local.mkdir()
        git(self.local, 'init', '-q')
        self.file = self.local / 'config'
        self.file.write_text('original\n')
        git(self.local, 'add', 'config')
        git(self.local, '-c', 'user.name=Test', '-c', 'user.email=test@example.org',
            'commit', '-qm', 'initial')
        self.base = git(self.local, 'rev-parse', 'HEAD')
        self.patches = []
        for name in ('first', 'second'):
            self.file.write_text(name + '\n')
            patch = root / (name + '.patch')
            patch.write_text(git(self.local, 'diff') + '\n')
            self.patches.append(patch)
            git(self.local, 'add', 'config')
        self.repo = root / 'check.git'
        self.repo.mkdir()
        snapshot(self.repo, self.local, '', self.base, offline=True)

    def test_ordered_replay_keeps_checkout_and_index_intact(self):
        before = git(self.local, 'write-tree')
        self.assertEqual(list(replay(self.repo, self.base, self.patches)),
                         [('first.patch', 'applies'), ('second.patch', 'applies')])
        self.assertEqual(git(self.local, 'write-tree'), before)
        self.assertEqual(self.file.read_text(), 'second\n')
        self.assertEqual(git(self.local, 'rev-parse', 'HEAD'), self.base)

    def test_already_present_patch(self):
        list(replay(self.repo, self.base, self.patches[:1]))
        tip = git(self.repo, 'write-tree')
        self.assertEqual(list(replay(self.repo, tip, self.patches)),
                         [('first.patch', 'already present'), ('second.patch', 'applies')])

    def test_conflict_stops_dependent_patches(self):
        self.assertEqual(list(replay(self.repo, self.base, self.patches[::-1])),
                         [('second.patch', 'conflict')])
